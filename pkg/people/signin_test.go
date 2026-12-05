package people

import (
	"errors"
	"sync"
	"testing"

	"github.com/urmzd/humagen/pkg/state"
)

func TestSignInBindsOnePersonAcrossReplicas(t *testing.T) {
	st := state.NewMemory()
	open := func() *Store {
		s, err := Open(st)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	replicas := []*Store{open(), open()}
	var ids [16]string
	var group sync.WaitGroup
	for i := range ids {
		group.Go(func() {
			id, err := replicas[i%2].SignIn(t.Context(), "acme", "issuer", "123")
			if err != nil {
				t.Error(err)
			}
			ids[i] = id
		})
	}
	group.Wait()
	reopened := open()
	for _, id := range ids {
		if !ValidPersonID(id) || id != ids[0] {
			t.Fatal("concurrent sign-ins did not agree on one person")
		}
	}
	for _, tc := range []struct {
		tenant, issuer, subject string
		same                    bool
	}{
		{"acme", "issuer", "123", true},
		{"acme", "other", "123", false},
		{"other", "issuer", "123", false},
		{"acme", "issuer", "124", false},
	} {
		id, err := reopened.SignIn(t.Context(), tc.tenant, tc.issuer, tc.subject)
		if err != nil || !ValidPersonID(id) || (id == ids[0]) != tc.same {
			t.Fatalf("binding for %+v: %s, %v", tc, id, err)
		}
	}
}

func TestOffboardingIsTenantScopedAndMissingStatusFailsClosed(t *testing.T) {
	ctx := t.Context()
	st := state.NewMemory()
	dir, err := Open(st)
	if err != nil {
		t.Fatal(err)
	}
	id, err := dir.SignIn(ctx, "one", "issuer", "subject")
	if err != nil {
		t.Fatal(err)
	}
	if err := DisableSignIn(ctx, st, "two", id); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("wrong tenant: %v", err)
	}
	if err := dir.RequireActive(ctx, "one", id); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := DisableSignIn(ctx, st, "one", id); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Write(ctx, signInNamespace, state.Delete("one", id)); err != nil {
		t.Fatal(err)
	}
	if got, err := dir.SignIn(ctx, "one", "issuer", "subject"); got != "" || !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("missing status was accepted: %q, %v", got, err)
	}
}

func TestDirectoryDisablementUpgradesALegacyBinding(t *testing.T) {
	ctx := t.Context()
	st := state.NewMemory()
	dir, err := Open(st)
	if err != nil {
		t.Fatal(err)
	}
	const legacy = "person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	key := signInKey("issuer", "account")
	if err := st.Write(ctx, signInNamespace, state.Put("one", key, []byte(`"`+legacy+`"`))); err != nil {
		t.Fatal(err)
	}
	if err := DisableBoundSignIn(ctx, st, "one", "issuer", "account"); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.SignIn(ctx, "one", "issuer", "account"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("legacy binding remained usable: %v", err)
	}
}

func TestDisabledDirectoryImportsEarlierLifecycleRecords(t *testing.T) {
	st := state.NewMemory()
	ctx := t.Context()
	dir, err := Open(st)
	if err != nil {
		t.Fatal(err)
	}
	old, err := dir.SignIn(ctx, "one", "issuer", "old")
	if err != nil {
		t.Fatal(err)
	}
	active, err := dir.SignIn(ctx, "one", "issuer", "active")
	if err != nil {
		t.Fatal(err)
	}
	if err = st.Write(ctx, signInNamespace, state.Put("one", old, []byte(`"disabled"`))); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	visit := func(tenant, id string) { seen[tenant+"/"+id]++ }
	if err = dir.EachDisabled(ctx, visit); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 1 || seen["one/"+old] != 1 {
		t.Fatal("did not import exactly the earlier disablement")
	}
	if err = DisableSignIn(ctx, st, "one", active); err != nil {
		t.Fatal(err)
	}
	if err = DisableSignIn(ctx, st, "one", active); err != nil {
		t.Fatal(err)
	}
	clear(seen)
	if err = dir.EachDisabled(ctx, visit); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen["one/"+old] != 1 || seen["one/"+active] != 1 {
		t.Fatal("disablements missing or duplicated")
	}
}
