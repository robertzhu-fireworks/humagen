package connectionauth

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"golang.org/x/oauth2"

	"github.com/urmzd/humagen/pkg/state"
)

func TestOfflineOwnershipResealsGrantsAndPreservesTenantIsolation(t *testing.T) {
	ctx := context.Background()
	from, to := "tailscale:fixture@github", "person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	m, err := New(state.NewMemory(), Config{Key: bytes.Repeat([]byte{23}, 32), RedirectURL: "http://127.0.0.1/connections/callback"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []string{"acme", "other"} {
		for _, owner := range []string{from, WorkspaceOwner} {
			key := recordKey("account", owner, "fixture")
			secret, err := m.seal(tenant, key, account{
				Transaction: transaction{Person: from, Owner: owner, Provider: "fixture"},
				Token:       oauth2.Token{AccessToken: "fixture-token"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := m.records.Put(tenant, key, secret); err != nil {
				t.Fatal(err)
			}
		}
	}
	moved, err := m.ReassignOffline(ctx, "acme", from, to)
	if err != nil || moved != 2 {
		t.Fatalf("moved %d: %v", moved, err)
	}
	for _, owner := range []string{to, WorkspaceOwner} {
		key := recordKey("account", owner, "fixture")
		row, err := m.records.Lookup("acme", key)
		var grant account
		if err != nil || m.open("acme", key, row.Value, &grant) != nil || grant.Transaction.Person != to ||
			grant.Transaction.Owner != owner || grant.Token.AccessToken != "fixture-token" {
			t.Fatalf("new encrypted slot did not retain its usable grant: %v", err)
		}
	}
	for _, tc := range []struct {
		tenant string
		exists bool
	}{{"other", true}, {"acme", false}} {
		_, err := m.records.Lookup(tc.tenant, recordKey("account", from, "fixture"))
		if tc.exists && err != nil || !tc.exists && !errors.Is(err, state.ErrNotFound) {
			t.Fatalf("unexpected old grant in %s: %v", tc.tenant, err)
		}
	}
}
