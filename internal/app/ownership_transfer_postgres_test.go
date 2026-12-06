package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

func TestOwnershipTransferCommitsItsBindingAndRecordsTogether(t *testing.T) {
	ctx := t.Context()
	pool := statetest.Pool(t)
	st, err := state.OpenPostgres(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `CREATE TABLE orchestration_runs (run_id text PRIMARY KEY, status text, envelope jsonb)`); err != nil {
		t.Fatal(err)
	}
	m := testOwnershipMove()
	directory, err := people.Open(st)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(people.Person{Subject: m.Legacy, Handle: "fixture"})
	if err := st.Write(ctx, "people", state.Create(m.Tenant, m.Legacy, raw), state.Create(m.Tenant, "\x1fh:fixture", raw)); err != nil {
		t.Fatal(err)
	}
	thread := []byte(`{"id":"thread","visibility":"private","created_by":"` + m.Legacy + `","participants":[{"kind":"person","name":"` + m.Legacy + `"}]}`)
	if err := st.Write(ctx, "threads", state.Create(m.Tenant, "t:thread", thread), state.Create("another-tenant", "t:thread", thread)); err != nil {
		t.Fatal(err)
	}
	counts, err := runOwnershipTransfer(ctx, pool, m, "", false)
	if err != nil || counts["threads"] != 1 {
		t.Fatalf("dry run = %v, %v", counts, err)
	}
	if _, err := st.Lookup(ctx, "people", m.Tenant, m.Person); !errors.Is(err, state.ErrNotFound) {
		t.Fatal("dry run wrote the destination person")
	}
	if err := directory.RequireActive(ctx, m.Tenant, m.Person); !errors.Is(err, state.ErrNotFound) {
		t.Fatal("dry run persisted an active binding")
	}
	counts, err = runOwnershipTransfer(ctx, pool, m, "", true)
	if err != nil || counts["threads"] != 1 {
		t.Fatalf("apply = %v, %v", counts, err)
	}
	person, err := directory.SignIn(ctx, m.Tenant, m.Issuer, m.External)
	if err != nil || person != m.Person {
		t.Fatalf("verified identity read the wrong person: %v", err)
	}
	row, err := st.Lookup(ctx, "threads", m.Tenant, "t:thread")
	if err != nil || strings.Contains(string(row.Value), m.Legacy) || !strings.Contains(string(row.Value), m.Person) {
		t.Fatalf("private session did not transfer: %v", err)
	}
	row, err = st.Lookup(ctx, "threads", "another-tenant", "t:thread")
	if err != nil || string(row.Value) != string(thread) {
		t.Fatal("another tenant's session changed")
	}
	counts, err = runOwnershipTransfer(ctx, pool, m, "", true)
	if err != nil || counts["previously transferred"] != 1 {
		t.Fatalf("retry = %v, %v", counts, err)
	}
}
