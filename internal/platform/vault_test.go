package platform

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

func TestVaultConcurrentCreateAndTenantIsolation(t *testing.T) {
	ctx := t.Context()
	st := state.NewMemory()
	dir, err := people.Open(st)
	if err != nil {
		t.Fatal(err)
	}
	p := &Platform{cfg: Config{RequirePrimaryPerson: true}, vaultRows: st, People: dir}
	person := func(tenant string) auth.Principal {
		id, err := dir.SignIn(ctx, tenant, "https://accounts.google.com", "1234")
		if err != nil {
			t.Fatal(err)
		}
		return auth.Principal{Tenant: tenant, Subject: id, Kind: auth.User}
	}
	a, b := person("a"), person("b")
	row := VaultSelector{Category: "name", Token: strings.Repeat("a", 64)}
	input := VaultWrite{Row: row, Sealed: VaultCiphertext{Version: 1, IV: "AAAAAAAAAAAAAAAA", Ciphertext: base64.StdEncoding.EncodeToString([]byte("synthetic-ciphertext"))}}
	done := make(chan error, 8)
	for range cap(done) {
		go func() { done <- p.StoreVaultRow(ctx, a, input) }()
	}
	for range cap(done) {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.LookupVaultRow(ctx, b, row); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("cross-tenant lookup: %v", err)
	}
	input.Sealed.IV = "BBBBBBBBBBBBBBBB"
	if err := p.StoreVaultRow(ctx, b, input); err != nil {
		t.Fatal(err)
	}
	if err := p.StoreVaultRow(ctx, a, input); !errors.Is(err, state.ErrConflict) {
		t.Fatalf("overwrite: %v", err)
	}
	if err := people.DisableSignIn(ctx, st, "a", a.Subject); err != nil {
		t.Fatal(err)
	}
	if _, err := p.LookupVaultRow(ctx, a, row); !errors.Is(err, people.ErrDisabled) {
		t.Fatalf("disabled read: %v", err)
	}
	if err := p.StoreVaultRow(ctx, a, input); !errors.Is(err, people.ErrDisabled) {
		t.Fatalf("disabled write: %v", err)
	}
}
