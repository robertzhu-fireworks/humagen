package platform

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/googledirectory"
	"github.com/urmzd/humagen/internal/googledirectory/directorytest"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
	directory "google.golang.org/api/admin/directory/v1"
	"google.golang.org/api/option"
)

func TestRunningLeaderRevokesBothProviderConfirmedAccounts(t *testing.T) {
	const tenant = "tenant"
	t.Run("memory", func(t *testing.T) {
		st := state.NewMemory()
		disable := func(ctx context.Context, subject string) error {
			return people.DisableBoundSignIn(ctx, st, tenant, "https://accounts.google.com", subject)
		}
		checkRunningLeaderRevokesBothAccounts(t, st, disable)
	})
	t.Run("postgres", func(t *testing.T) {
		st, _, job := directorytest.Postgres(t, "../googledirectory/install.sql", tenant)
		checkRunningLeaderRevokesBothAccounts(t, st, directorytest.Disabler(t, job, tenant))
	})
}

func checkRunningLeaderRevokesBothAccounts(t *testing.T, st state.Store, disable googledirectory.DisableSignIn) {
	cfg, sign := projectTestConsent(t)
	const endpoint = "https://identity.example/revoke"
	cfg.Providers[0].RevocationURL = endpoint
	received := make(chan string, 4)
	base := cfg.HTTP.Transport
	cfg.HTTP.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != endpoint {
			return base.RoundTrip(r)
		}
		if err := r.ParseForm(); err != nil {
			return nil, err
		}
		received <- r.PostForm.Get("token")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})
	p, err := New(Config{Workspace: t.TempDir(), RequirePrimaryPerson: true, Backends: Backends{Shared: st}, ConnectionAuth: cfg})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	id, err := p.People.SignIn(ctx, "tenant", "https://accounts.google.com", "12345")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"work", "home"} {
		a, err := p.ConnectionAuth.BeginCredential(ctx, "tenant", id, "notion", namedMCP, label, nil)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(a.URL)
		if err != nil {
			t.Fatal(err)
		}
		sign(label, u.Query().Get("nonce"))
		if err := p.ConnectionAuth.Complete(ctx, "tenant", id, "notion", u.Query().Get("state"), "code"); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("showDeleted") == "true" {
			_, _ = io.WriteString(w, "{}")
			return
		}
		_, _ = io.WriteString(w, `{"users":[{"id":"12345","customerId":"C123","suspended":true}]}`)
	}))
	defer server.Close()
	svc, err := directory.NewService(ctx, option.WithEndpoint(server.URL+"/"), option.WithoutAuthentication())
	if err != nil {
		t.Fatal(err)
	}
	if err = googledirectory.Reconcile(ctx, svc, disable, "C123"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx) }()
	defer func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()
	var calls []string
	for range 2 {
		select {
		case token := <-received:
			calls = append(calls, token)
		case <-ctx.Done():
			t.Fatal("running platform did not revoke both grants")
		}
	}
	slices.Sort(calls)
	if !slices.Equal(calls, []string{"test-bearer-home", "test-bearer-work"}) {
		t.Fatal("worker sent the wrong tokens")
	}
}
