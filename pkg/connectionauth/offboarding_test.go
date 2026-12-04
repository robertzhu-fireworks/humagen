package connectionauth

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
	"golang.org/x/oauth2"
)

func TestProviderOffboardingRetriesAfterRestart(t *testing.T) {
	m, st, _ := setup(t)
	ctx := t.Context()
	dir, err := people.Open(st)
	if err != nil {
		t.Fatal(err)
	}
	person, err := dir.SignIn(ctx, "tenant", "issuer", "owner")
	if err != nil {
		t.Fatal(err)
	}
	other, err := dir.SignIn(ctx, "tenant", "issuer", "other")
	if err != nil {
		t.Fatal(err)
	}
	clock := time.Now()
	outage := true
	live := map[string]bool{}
	m.cfg.CheckPerson = dir.RequireActive
	m.cfg.Now = func() time.Time { return clock }
	m.cfg.HTTP = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "POST" || r.URL.String() != "https://issuer.example/revoke" {
			t.Fatalf("unexpected request to %s", r.URL.Host)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.PostForm.Get("client_id") != "client" {
			t.Fatal("missing public client")
		}
		token := r.PostForm.Get("token")
		if _, ok := live[token]; !ok {
			t.Fatal("unknown token")
		}
		result := response("")
		if outage {
			result.StatusCode = http.StatusServiceUnavailable
		} else {
			live[token] = false
		}
		return result, nil
	})}
	restart := func() *Manager {
		m2, err := New(st, m.cfg)
		if err != nil {
			t.Fatal(err)
		}
		return m2
	}
	m = restart()
	seed := func(tenant, owner, actor, kind, name string, native bool) {
		t.Helper()
		grant := account{Transaction: transaction{Native: native, Issuer: "https://issuer.example", TokenURL: "https://issuer.example/token", ClientID: "client", Owner: owner, Person: actor, Provider: "notes", Revocation: &revokeTarget{"https://issuer.example/revoke", "none"}}, Token: oauth2.Token{AccessToken: name + "-access", RefreshToken: name + "-refresh"}}
		if native {
			grant.Transaction.Revocation = nil
		}
		live[grant.Token.AccessToken] = true
		live[grant.Token.RefreshToken] = true
		if kind == "credential" {
			err := m.saveCredential(ctx, tenant, credentialEntry{Credential: Credential{Label: name, Provider: "notes"}, Issuer: grant.Transaction.Issuer, Subject: name}, grant)
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		k := recordKey(kind, owner, name)
		v, err := m.seal(tenant, k, grant)
		if err != nil {
			t.Fatal(err)
		}
		if err = m.records.Put(tenant, k, v); err != nil {
			t.Fatal(err)
		}
	}
	seed("tenant", person, person, "credential", "work", false)
	seed("tenant", person, person, "credential", "home", false)
	seed("tenant", WorkspaceOwner, person, "account", "workspace", false)
	seed("tenant", person, person, "account", "legacy", false)
	seed("tenant", person, person, "account", "manual", true)
	seed("tenant", WorkspaceOwner, other, "account", "other", false)
	seed("other", person, person, "account", "another-tenant", false)
	if _, err := m.RevokeDisabled(ctx, "tenant", person); !errors.Is(err, ErrInvalid) {
		t.Fatal("revoked active person")
	}
	if err = people.DisableSignIn(ctx, st, "tenant", person); err != nil {
		t.Fatal(err)
	}
	// Disconnecting a shared slot before the worker starts must not lose
	// the disabled person's upstream credentials.
	if err = m.Disconnect("tenant", WorkspaceOwner, "workspace"); err != nil {
		t.Fatal(err)
	}
	if _, err = m.Credentials(ctx, "tenant", person); !errors.Is(err, people.ErrDisabled) {
		t.Fatal("disabled grant accessible")
	}
	sweep := func() (result Revocations) {
		t.Helper()
		if err := dir.EachDisabled(ctx, func(tenant, id string) {
			r, err := m.RevokeDisabled(ctx, tenant, id)
			if err != nil {
				t.Fatal(err)
			}
			result = r
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	if r := sweep(); r != (Revocations{Pending: 4, Manual: 1}) {
		t.Fatalf("outage: %+v", r)
	}
	outage = false
	clock = clock.Add(5 * time.Minute)
	m = restart()
	if r := sweep(); r != (Revocations{Acknowledged: 4, Manual: 1}) {
		t.Fatalf("retry: %+v", r)
	}
	entries, _, err := m.credentialIndex("tenant", person)
	if err != nil || len(entries) != 0 {
		t.Fatal("stale index", err)
	}
	for token, valid := range live {
		base, _, _ := strings.Cut(token, "-")
		want := slices.Contains([]string{"other", "another", "manual"}, base)
		if valid != want {
			t.Fatal("incorrect provider token status", token)
		}
	}
}

func TestRevocationMetadataCannotDelegateClientCredentials(t *testing.T) {
	md := metadata{TokenEndpoint: "https://auth.example/token", RevocationEndpoint: "https://outside.example/revoke"}
	for _, v := range []string{md.RevocationEndpoint, "https://auth.example:8443/revoke", "http://auth.example/revoke", "https://auth.example/revoke?key=unsafe", "https://guest@auth.example/revoke"} {
		md.RevocationEndpoint = v
		if grantTarget(md, "secret") != nil {
			t.Fatal("accepted untrusted endpoint")
		}
	}
	md.RevocationEndpoint = "https://auth.example/revoke"
	md.RevocationMethods = []string{"custom"}
	if grantTarget(md, "secret") != nil {
		t.Fatal("accepted unknown authentication")
	}
	md.RevocationMethods = []string{"client_secret_post", "client_secret_basic"}
	if target := grantTarget(md, "secret"); target == nil || target.Method != "client_secret_basic" {
		t.Fatal("unexpected client authentication")
	}
}

func TestProviderOffboardingKeepsTokenIssuedDuringDisable(t *testing.T) {
	m, st, _ := setup(t)
	dir, err := people.Open(st)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	person, err := dir.SignIn(ctx, "tenant", "issuer", "owner")
	if err != nil {
		t.Fatal(err)
	}
	m.cfg.CheckPerson = dir.RequireActive
	base := m.client.Transport
	var revoked []string
	m.client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/.well-known/oauth-authorization-server":
			return response(`{"issuer":"https://auth.test","token_endpoint":"https://auth.test/token","authorization_endpoint":"https://auth.test/authorize","registration_endpoint":"https://auth.test/register","revocation_endpoint":"https://auth.test/revoke","code_challenge_methods_supported":["S256"]}`), nil
		case "/token":
			if err := people.DisableSignIn(ctx, st, "tenant", person); err != nil {
				t.Fatal(err)
			}
		case "/revoke":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			revoked = append(revoked, r.PostForm.Get("token"))
			return response(""), nil
		}
		return base.RoundTrip(r)
	})
	start, err := m.Begin(ctx, "tenant", person, "notes")
	if err != nil {
		t.Fatal(err)
	}
	err = m.Complete(ctx, "tenant", person, "notes", nonceOf(t, start), "fake-code")
	if !errors.Is(err, people.ErrDisabled) {
		t.Fatal(err)
	}
	stats, err := m.RevokeDisabled(ctx, "tenant", person)
	if err != nil || stats != (Revocations{Acknowledged: 1}) || !slices.Equal(revoked, []string{"secret-refresh", "secret-access"}) {
		t.Fatal("new provider tokens escaped revocation", stats, err)
	}
	if _, err := m.records.Lookup("tenant", recordKey("account", person, "notes")); !errors.Is(err, state.ErrNotFound) {
		t.Fatal("interrupted consent created a usable grant")
	}
}
