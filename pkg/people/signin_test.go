package people

import (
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
