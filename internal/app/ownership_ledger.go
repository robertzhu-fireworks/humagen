package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Completed runs keep their original text, results, IDs and historical log.
// Only the structured identity on their accepted request changes.
func transferOrchestrationRuns(ctx context.Context, tx pgx.Tx, move ownershipMove) (int, error) {
	if _, err := tx.Exec(ctx, "LOCK TABLE orchestration_runs IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return 0, errors.New("stop all durable run writers and rename the legacy tables first")
	}
	total := 0
	cursor := ""
	for {
		rows, err := tx.Query(ctx, `SELECT run_id, status, envelope->>'Input' FROM orchestration_runs
			WHERE run_id>$1 AND envelope->>'Input' IS NOT NULL
			  AND position(convert_to($2,'UTF8') IN decode(envelope->>'Input','base64'))>0
			ORDER BY run_id LIMIT 128`, cursor, move.Legacy)
		if err != nil {
			return 0, err
		}
		type runRecord struct{ id, status, input string }
		batch, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (runRecord, error) {
			var row runRecord
			err := r.Scan(&row.id, &row.status, &row.input)
			return row, err
		})
		if err != nil {
			return 0, err
		}
		if len(batch) == 0 {
			return total, nil
		}
		updates := &pgx.Batch{}
		for _, r := range batch {
			cursor = r.id
			input, err := ownershipRunInput(r.input, move)
			if err != nil {
				return 0, err
			}
			if input == "" {
				continue
			}
			switch r.status {
			case "succeeded", "failed", "canceled", "cancelled":
			default:
				return 0, errors.New("a run for the legacy owner can still execute")
			}
			updates.Queue(`UPDATE orchestration_runs
				SET envelope=jsonb_set(envelope,'{Input}',to_jsonb($1::text))
				WHERE run_id=$2 AND envelope->>'Input'=$3`, input, r.id, r.input)
		}
		if updates.Len() == 0 {
			continue
		}
		results := tx.SendBatch(ctx, updates)
		for range updates.Len() {
			tag, err := results.Exec()
			if err != nil || tag.RowsAffected() != 1 {
				_ = results.Close()
				return 0, errors.New("the durable run changed during ownership transfer")
			}
			total++
		}
		if err := results.Close(); err != nil {
			return 0, err
		}
	}
}

func ownershipRunInput(input string, move ownershipMove) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(input)
	if err != nil {
		return "", errors.New("invalid durable input encoding")
	}
	var doc any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return "", errors.New("invalid durable request")
	}
	outer, _ := doc.(map[string]any)
	trigger, _ := outer["trigger"].(map[string]any)
	if trigger["tenant"] != move.Tenant {
		return "", nil
	}
	if !replaceOwnershipFields(&doc, runOwnerFields, move) {
		return "", nil
	}
	raw, err = json.Marshal(doc)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}
