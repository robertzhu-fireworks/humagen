package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/urmzd/humagen/pkg/connectionauth"
	"github.com/urmzd/humagen/pkg/feedback"
	"github.com/urmzd/humagen/pkg/inbox"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

type ownershipMove struct {
	Tenant   string `json:"tenant"`
	Legacy   string `json:"legacy_subject"`
	Person   string `json:"person_id"`
	Issuer   string `json:"issuer"`
	External string `json:"issuer_subject"`
}

const ownershipMoves = "migrations.ownership"

var legacyTailscaleSubject = regexp.MustCompile(`^tailscale:[^[:space:][:cntrl:]/]+$`)

func (m ownershipMove) valid() bool {
	issuer, err := url.Parse(m.Issuer)
	return m.Tenant != "" && len(m.Tenant) <= 200 && strings.TrimSpace(m.Tenant) == m.Tenant &&
		!strings.ContainsFunc(m.Tenant, unicode.IsControl) &&
		legacyTailscaleSubject.MatchString(m.Legacy) && len(m.Legacy) <= 200 &&
		people.ValidPersonID(m.Person) && err == nil && issuer.Scheme == "https" &&
		issuer.Host != "" && issuer.User == nil && issuer.RawQuery == "" &&
		issuer.Fragment == "" && m.External != "" && len(m.External) <= 255 &&
		!strings.ContainsFunc(m.External, unicode.IsControl)
}

func (m ownershipMove) fingerprint() string {
	data, _ := json.Marshal(m)
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func migrateOwnership(ctx context.Context, args []string, out io.Writer, getenv func(string) string) error {
	fs := flag.NewFlagSet("migrate ownership-transfer", flag.ContinueOnError)
	fs.SetOutput(out)
	input := fs.String("mapping", "", "operator-verified identity mapping JSON file")
	apply := fs.Bool("apply", false, "commit the migration while all writers are stopped")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *input == "" || fs.NArg() != 0 {
		return errors.New("ownership-transfer requires -mapping FILE")
	}
	file, err := os.Open(*input)
	if err != nil {
		return errors.New("could not open the identity mapping file")
	}
	defer file.Close()
	var move ownershipMove
	dec := json.NewDecoder(io.LimitReader(file, 4096))
	dec.DisallowUnknownFields()
	if dec.Decode(&move) != nil || dec.Decode(new(any)) != io.EOF || !move.valid() {
		return errors.New("invalid identity mapping")
	}
	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(getenv(postgresURLEnv)))
	if err != nil || strings.TrimSpace(getenv(postgresURLEnv)) == "" {
		return fmt.Errorf("ownership-transfer requires a valid $%s", postgresURLEnv)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return errors.New("could not open the ownership migration database")
	}
	defer pool.Close()
	counts, err := runOwnershipTransfer(ctx, pool, move, getenv("HUMAGEN_CONNECTION_KEY"), *apply)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		fmt.Fprintf(out, "%s: %d\n", key, counts[key])
	}
	if *apply {
		fmt.Fprintln(out, "Ownership transfer committed.")
	} else {
		fmt.Fprintln(out, "Ownership transfer verified and rolled back.")
	}
	return nil
}

func runOwnershipTransfer(ctx context.Context, pool *pgxpool.Pool, move ownershipMove, encryptionKey string, apply bool) (map[string]int, error) {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "LOCK TABLE humagen_state IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return nil, errors.New("stop all Humagen writers and rename the legacy tables first")
	}
	st := state.InPostgresTransaction(tx)
	var previous string
	prior, err := st.Lookup(ctx, ownershipMoves, move.Tenant, move.Legacy)
	if err == nil {
		if json.Unmarshal(prior.Value, &previous) != nil || previous != move.fingerprint() {
			return nil, errors.New("the legacy owner was already transferred to a different identity")
		}
		return map[string]int{"previously transferred": 1}, nil
	}
	if !errors.Is(err, state.ErrNotFound) {
		return nil, err
	}
	if _, err := st.Lookup(ctx, "people", move.Tenant, move.Legacy); err != nil {
		return nil, errors.New("the legacy owner does not exist in this tenant")
	}
	// Check denial and collision before applying any changes. The sign-in
	// binding and all store writes commit or roll back together.
	directory, err := people.Open(st)
	if err != nil {
		return nil, err
	}
	if err := directory.BindOffline(ctx, move.Tenant, move.Issuer, move.External, move.Person); err != nil {
		return nil, fmt.Errorf("reserve the verified person ID: %w", err)
	}
	counts, err := transferOwnershipRecords(ctx, tx, move)
	if err != nil {
		return nil, err
	}
	counts["inbox"], err = inbox.ReassignOffline(ctx, st, move.Tenant, move.Legacy, move.Person)
	if err != nil {
		return nil, fmt.Errorf("transfer inbox ownership: %w", err)
	}
	counts["feedback"], err = feedback.ReassignOffline(ctx, st, move.Tenant, move.Legacy, move.Person)
	if err != nil {
		return nil, fmt.Errorf("transfer feedback ownership: %w", err)
	}
	var connections bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM humagen_state WHERE namespace='connection_oauth' AND tenant=$1)", move.Tenant).Scan(&connections); err != nil {
		return nil, err
	}
	if connections {
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encryptionKey))
		if err != nil || len(key) != 32 {
			return nil, errors.New("encrypted connections require the existing HUMAGEN_CONNECTION_KEY")
		}
		manager, err := connectionauth.New(st, connectionauth.Config{Key: key, RedirectURL: "http://127.0.0.1/connections/callback"})
		if err != nil {
			return nil, err
		}
		counts["connection_oauth"], err = manager.ReassignOffline(ctx, move.Tenant, move.Legacy, move.Person)
		if err != nil {
			return nil, fmt.Errorf("transfer encrypted connections: %w", err)
		}
	}
	counts["orchestration_runs"], err = transferOrchestrationRuns(ctx, tx, move)
	if err != nil {
		return nil, err
	}
	data, _ := json.Marshal(move.fingerprint())
	if err := st.Write(ctx, ownershipMoves, state.Create(move.Tenant, move.Legacy, data)); err != nil {
		return nil, err
	}
	if apply {
		return counts, tx.Commit(ctx)
	}
	return counts, tx.Rollback(ctx)
}
