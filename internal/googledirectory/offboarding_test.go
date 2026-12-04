package googledirectory_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen/internal/googledirectory"
	"github.com/urmzd/humagen/internal/googledirectory/directorytest"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
	directory "google.golang.org/api/admin/directory/v1"
	"google.golang.org/api/option"
)

func TestDirectoryPaginationIsolationAndRetry(t *testing.T) {
	t.Run("memory", func(t *testing.T) {
		st := state.NewMemory()
		checkDirectoryPagination(t, st, disableInMemory(st, "one"))
	})
	t.Run("postgres", func(t *testing.T) {
		st, _, job := directorytest.Postgres(t, "install.sql", "one")
		checkDirectoryPagination(t, st, directorytest.Disabler(t, job, "one"))
	})
}

func checkDirectoryPagination(t *testing.T, st state.Store, disable googledirectory.DisableSignIn) {
	ctx := t.Context()
	p, _ := people.Open(st)
	const google = "https://accounts.google.com"
	for _, sub := range []string{"active", "suspended", "archived", "deleted", "absent"} {
		if _, err := p.SignIn(ctx, "one", google, sub); err != nil {
			t.Fatal(err)
		}
	}
	for _, pair := range [][2]string{{"two", google}, {"one", "other"}} {
		if _, err := p.SignIn(ctx, pair[0], pair[1], "suspended"); err != nil {
			t.Fatal(err)
		}
	}
	var available atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("customer") != "C123" || q.Get("fields") != "nextPageToken,users(id,customerId,suspended,archived,deletionTime)" {
			t.Error("unexpected customer or directory fields")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case q.Get("showDeleted") == "true":
			_, _ = io.WriteString(w, `{"users":[{"id":"deleted","deletionTime":"2026-12-01T12:00:00Z"}]}`)
		case q.Get("pageToken") == "two":
			if !available.Load() {
				http.Error(w, "private fixture value", http.StatusForbidden)
				return
			}
			_, _ = io.WriteString(w, `{"users":[{"id":"archived","archived":true,"customerId":"C123"}]}`)
		default:
			_, _ = io.WriteString(w, `{"nextPageToken":"two","users":[{"id":"active","customerId":"C123"},{"id":"suspended","suspended":true,"customerId":"C123"},{"id":"never-signed-in","suspended":true,"customerId":"C123"}]}`)
		}
	}))
	defer server.Close()
	svc, err := directory.NewService(ctx, option.WithEndpoint(server.URL+"/"), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	if err = googledirectory.Reconcile(ctx, svc, disable, "C123"); err == nil || err.Error() != "directory sync: Google returned HTTP 403" {
		t.Fatalf("failed page: %v", err)
	}
	if _, err = p.SignIn(ctx, "one", google, "suspended"); !errors.Is(err, people.ErrDisabled) {
		t.Fatalf("confirmed suspension before retry: %v", err)
	}
	available.Store(true)
	for range 2 {
		if err = googledirectory.Reconcile(ctx, svc, disable, "C123"); err != nil {
			t.Fatal(err)
		}
	}
	for _, sub := range []string{"suspended", "archived", "deleted"} {
		if _, err = p.SignIn(ctx, "one", google, sub); !errors.Is(err, people.ErrDisabled) {
			t.Fatalf("%s still active: %v", sub, err)
		}
	}
	for _, tuple := range [][3]string{{"one", google, "active"}, {"one", google, "absent"}, {"two", google, "suspended"}, {"one", "other", "suspended"}} {
		if _, err = p.SignIn(ctx, tuple[0], tuple[1], tuple[2]); err != nil {
			t.Fatalf("unaffected account: %v", err)
		}
	}
	n := 0
	if err = p.EachDisabled(ctx, func(string, string) { n++ }); err != nil || n != 3 {
		t.Fatalf("disablement queue size %d, error %v", n, err)
	}
}

func TestIncompleteDirectoryEvidenceLeavesBindingActive(t *testing.T) {
	for _, tc := range []struct{ name, current, deleted string }{
		{"different customer", `{"users":[{"id":"123","suspended":true,"customerId":"C999"}]}`, "{}"},
		{"missing customer", `{"users":[{"id":"123","suspended":true}]}`, "{}"},
		{"missing deletion time", "{}", `{"users":[{"id":"123"}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			st := state.NewMemory()
			p, err := people.Open(st)
			if err != nil {
				t.Fatal(err)
			}
			id, err := p.SignIn(ctx, "one", "https://accounts.google.com", "123")
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Query().Get("showDeleted") == "true" {
					_, _ = io.WriteString(w, tc.deleted)
					return
				}
				_, _ = io.WriteString(w, tc.current)
			}))
			defer server.Close()
			svc, err := directory.NewService(ctx, option.WithEndpoint(server.URL+"/"), option.WithoutAuthentication())
			if err != nil {
				t.Fatal(err)
			}
			if err := googledirectory.Reconcile(ctx, svc, disableInMemory(st, "one"), "C123"); err == nil {
				t.Fatal("accepted incomplete directory evidence")
			}
			if err := p.RequireActive(ctx, "one", id); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func disableInMemory(st state.Store, tenant string) googledirectory.DisableSignIn {
	return func(ctx context.Context, subject string) error {
		return people.DisableBoundSignIn(ctx, st, tenant, "https://accounts.google.com", subject)
	}
}
