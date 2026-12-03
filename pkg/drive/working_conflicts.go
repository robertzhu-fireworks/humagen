package drive

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/urmzd/humagen/pkg/state"
)

// ConflictCopy names a refused file in one recorded activity outcome.
type ConflictCopy struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

func workingOutcomePrefix(thread, run string) string {
	return Files(thread).Key() + "#published/" + hashOf([]byte(run)) + "/"
}

// WorkingConflictCopies lists available byte copies for a run. The caller
// authorizes the run and its conversation, including the original audience.
func (s *Store) WorkingConflictCopies(ctx context.Context, tenant, thread, run string, limit int) ([]ConflictCopy, error) {
	if limit <= 0 {
		return nil, nil
	}
	prefix := workingOutcomePrefix(thread, run)
	var copies []ConflictCopy
	after := ""
	for {
		rows, cursor, err := s.st.List(ctx, nsTrees, tenant, state.Query{Prefix: prefix, After: after, Limit: MaxPage})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			var outcome WorkingOutcome
			if err := json.Unmarshal(row.Value, &outcome); err != nil {
				return nil, err
			}
			for n, refused := range outcome.Refused {
				if refused.Change.Delete || refused.Change.Hash == "" {
					continue
				}
				id := strings.TrimPrefix(row.Key, prefix) + "." + strconv.Itoa(n)
				copies = append(copies, ConflictCopy{ID: id, Path: refused.Change.Path})
				if len(copies) >= limit {
					return copies, nil
				}
			}
		}
		if cursor == "" {
			return copies, nil
		}
		after = cursor
	}
}

// ReadWorkingConflict resolves a refused file within one recorded outcome.
// A content hash supplied by a caller is never used as a blob key.
func (s *Store) ReadWorkingConflict(ctx context.Context, tenant, thread, run, id, path string) ([]byte, string, error) {
	receipt, pos, ok := strings.Cut(id, ".")
	_, hashErr := hex.DecodeString(receipt)
	n, posErr := strconv.Atoi(pos)
	if !ok || len(receipt) != 64 || hashErr != nil || posErr != nil || n < 0 || strconv.Itoa(n) != pos {
		return nil, "", ErrNotFound
	}
	var outcome WorkingOutcome
	if err := s.workingRecord(ctx, tenant, workingOutcomePrefix(thread, run)+receipt, &outcome); err != nil {
		if errors.Is(err, state.ErrNotFound) {
			return nil, "", ErrNotFound
		}
		return nil, "", err
	}
	if n >= len(outcome.Refused) {
		return nil, "", ErrNotFound
	}
	c := outcome.Refused[n].Change
	if c.Path != path || c.Delete || c.Hash == "" {
		return nil, "", ErrNotFound
	}
	data, err := s.Content(ctx, tenant, c.Hash)
	return data, c.Hash, err
}
