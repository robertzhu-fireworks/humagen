package app

import (
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/urmzd/humagen/internal/runschema"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

func TestOwnershipInventoryRequiresTenantAndRefusesApply(t *testing.T) {
	if err := inventoryOwnership(t.Context(), nil, io.Discard, noEnv); err == nil || !strings.Contains(err.Error(), "-tenant") {
		t.Fatalf("missing tenant: %v", err)
	}
	if err := inventoryOwnership(t.Context(), []string{"-tenant", "example", "-apply"}, io.Discard, noEnv); err == nil {
		t.Fatal("the inventory accepted a write request")
	}
	const secret = "sensitive-test-password"
	invalidURL := func(string) string { return "postgres://user:" + secret + "@host:invalid/db" }
	if err := inventoryOwnership(t.Context(), []string{"-tenant", "example"}, io.Discard, invalidURL); err == nil || strings.Contains(err.Error(), secret) {
		t.Fatalf("invalid connection URL must produce a sanitized error: %v", err)
	}
}

func TestOwnershipInventoryScopesLegacyAndCurrentStoresToTenant(t *testing.T) {
	ctx := t.Context()
	pool := statetest.Pool(t)
	st, err := state.OpenPostgres(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Write(ctx, "threads",
		state.Put("acme", "t:owned", []byte(`{"created_by":"tailscale:old@example.test"}`)),
		state.Put("acme", "t:new", []byte(`{"created_by":"person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"}`)),
		state.Put("other", "t:unrelated", []byte(`{"created_by":"tailscale:other@example.test"}`)),
	); err != nil {
		t.Fatal(err)
	}
	if err := st.Write(ctx, "prefs", state.Put("acme", "tailscale:old@example.test", []byte(`{}`))); err != nil {
		t.Fatal(err)
	}
	if err := runschema.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
		CREATE TABLE warp_state (LIKE humagen_state INCLUDING ALL);
		INSERT INTO warp_state (namespace,tenant,key,value) VALUES
			('threads','acme','t:old','{"created_by":"tailscale:old@example.test"}'),
			('threads','other','t:unrelated','{"created_by":"tailscale:other@example.test"}');
		CREATE TABLE fiber_runs (LIKE orchestration_runs INCLUDING ALL);
		CREATE TABLE fiber_run_records (LIKE orchestration_run_records INCLUDING ALL);
		INSERT INTO fiber_runs VALUES
			('old', 'succeeded', '{"tenant":"acme","actor":"tailscale:old@example.test"}', now()),
			('outside', 'succeeded', '{"tenant":"other","actor":"tailscale:other@example.test"}', now());
		INSERT INTO fiber_run_records VALUES
			('old', 'result', '{"subject":"tailscale:old@example.test"}'),
			('outside', 'result', '{"subject":"tailscale:other@example.test"}');
		INSERT INTO orchestration_runs VALUES
			('new', 'succeeded', '{"tenant":"acme","actor":"person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"}', now());
		INSERT INTO orchestration_run_records VALUES
			('new', 'result', '{"subject":"person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"}');
	`); err != nil {
		t.Fatal(err)
	}
	got, err := countOwnershipReferences(ctx, pool, "acme")
	if err != nil {
		t.Fatal(err)
	}
	want := []ownershipCount{
		{store: "legacy-state/threads", records: 1, matches: 1},
		{store: "state/prefs", records: 1, matches: 1},
		{store: "state/threads", records: 2, matches: 1},
		{store: "fiber_runs", records: 1, matches: 1},
		{store: "fiber_run_records", records: 1, matches: 1},
		{store: "orchestration_runs", records: 1, matches: 0},
		{store: "orchestration_run_records", records: 1, matches: 0},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("inventory = %+v, want %+v", got, want)
	}
	if _, err := countOwnershipReferences(ctx, pool, "missing"); err == nil {
		t.Fatal("an empty tenant returned an inventory")
	}

	// A restore from before the rename has no current state table yet.
	if _, err := pool.Exec(ctx, "ALTER TABLE humagen_state RENAME TO fixture_current_state"); err != nil {
		t.Fatal(err)
	}
	legacyOnly, err := countOwnershipReferences(ctx, pool, "acme")
	if err != nil || len(legacyOnly) == 0 || legacyOnly[0] != want[0] {
		t.Fatalf("legacy restore inventory = %+v, %v", legacyOnly, err)
	}
}
