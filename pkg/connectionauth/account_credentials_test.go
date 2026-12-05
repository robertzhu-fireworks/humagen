package connectionauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/auth/authtest"
	"github.com/urmzd/humagen/pkg/state"
	"golang.org/x/oauth2"
)

const testMCPResource = "https://notes.example/mcp"
const testAccountIssuer = "https://accounts.example"

type accountConsentTest struct {
	m        *Manager
	store    state.Store
	issuer   *authtest.Issuer
	disabled bool
	idToken  string
	access   string
}

func newAccountConsentTest(t *testing.T) *accountConsentTest {
	t.Helper()
	f := &accountConsentTest{store: state.NewMemory(), issuer: authtest.New(t)}
	client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case testAccountIssuer + "/keys":
			req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, f.issuer.URL+"/keys", nil)
			if err != nil {
				return nil, err
			}
			return http.DefaultClient.Do(req)
		case testAccountIssuer + "/token":
			if err := r.ParseForm(); err != nil || r.Form.Get("code_verifier") == "" {
				return nil, errors.New("missing PKCE verifier")
			}
			body, err := json.Marshal(map[string]any{"token_type": "Bearer", "expires_in": 3600, "access_token": f.access, "id_token": f.idToken})
			return response(string(body)), err
		default:
			return nil, fmt.Errorf("unexpected request to %s", r.URL.Host)
		}
	})}
	var err error
	f.m, err = New(f.store, Config{RequireMCPAccounts: true, HTTP: client, Key: []byte(strings.Repeat("k", 32)), RedirectURL: "https://humagen.example/callback", CheckPerson: func(context.Context, string, string) error {
		if f.disabled {
			return ErrReconnect
		}
		return nil
	}, Providers: []Provider{{Name: "notes", ClientID: "notes-client", Resource: testMCPResource, Issuer: testAccountIssuer, AuthorizationURL: testAccountIssuer + "/authorize", TokenURL: testAccountIssuer + "/token", AccountKeysURL: testAccountIssuer + "/keys", Offline: true}}})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *accountConsentTest) consent(t *testing.T, label, subject, access string, alter func(map[string]any)) error {
	t.Helper()
	a, err := f.m.BeginCredential(t.Context(), "tenant", "person", "notes", testMCPResource, label, nil)
	if err != nil {
		return err
	}
	u, err := url.Parse(a.URL)
	if err != nil {
		t.Fatal(err)
	}
	nonce := u.Query().Get("nonce")
	if nonce == "" || nonce == nonceOf(t, a) || !strings.Contains(u.Query().Get("scope"), "openid") {
		t.Fatal("authorization lacks independent account proof")
	}
	claims := map[string]any{"iss": testAccountIssuer, "nonce": nonce, "email": "shared@example.test", "email_verified": true}
	if alter != nil {
		alter(claims)
	}
	f.access = access
	f.idToken = f.issuer.Sign(t, subject, "notes-client", claims)
	return f.m.CompleteFor(t.Context(), "tenant", "person", "person", "notes", nonceOf(t, a), "test-code")
}

func TestTwoAccountGrantsStayBoundToProviderSubjectAndOwner(t *testing.T) {
	f := newAccountConsentTest(t)
	enroll := func(label, sub, access string) {
		t.Helper()
		if err := f.consent(t, label, sub, access, nil); err != nil {
			t.Fatal(err)
		}
	}
	enroll("work", "work-sub", "work-bearer")
	enroll("personal", "home-sub", "home-bearer")
	creds, err := f.m.Credentials(t.Context(), "tenant", "person")
	if err != nil || len(creds) != 2 {
		t.Fatalf("credentials=%d err=%v", len(creds), err)
	}
	work, home := creds[0], creds[1]
	if work.Label != "work" || home.Label != "personal" || work.ID == home.ID || work.Account != home.Account {
		t.Fatal("credential identity or display mismatch")
	}
	if err = f.consent(t, "work", "stranger", "wrong-bearer", nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("accepted a duplicate label", err)
	}
	enroll("", "work-sub", "new-work-bearer")
	get := func(tenant, person, resource, id string) (string, error) {
		return f.m.CredentialToken(t.Context(), tenant, person, "notes", resource, id)
	}
	for id, want := range map[string]string{work.ID: "new-work-bearer", home.ID: "home-bearer"} {
		got, err := get("tenant", "person", testMCPResource, id)
		if err != nil || got != want {
			t.Fatal("wrong stored grant", err)
		}
	}
	if _, err := f.m.Token(t.Context(), "tenant", "person", "notes"); !errors.Is(err, ErrReconnect) {
		t.Fatal("implicit grant accepted", err)
	}
	for _, args := range [][3]string{{"other", "person", testMCPResource}, {"tenant", "other", testMCPResource}, {"tenant", "person", "https://other.example/mcp"}} {
		if _, err := get(args[0], args[1], args[2], work.ID); !errors.Is(err, ErrReconnect) {
			t.Fatal("escaped credential scope", err)
		}
	}
	rows, err := f.store.Load(t.Context(), "connection_oauth")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		for _, private := range []string{"work-bearer", "home-bearer", "shared@example.test", "home-sub"} {
			if strings.Contains(string(row.Value), private) {
				t.Fatal("private data in stored row")
			}
		}
	}
	if err := f.m.DisconnectCredential(t.Context(), "tenant", "person", "notes", work.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := get("tenant", "person", testMCPResource, work.ID); !errors.Is(err, ErrReconnect) {
		t.Fatal("disconnected grant usable", err)
	}
	if got, err := get("tenant", "person", testMCPResource, home.ID); got != "home-bearer" || err != nil {
		t.Fatal("other account damaged", err)
	}
	f.disabled = true
	if _, err := get("tenant", "person", testMCPResource, home.ID); !errors.Is(err, ErrReconnect) {
		t.Fatal("offboarded grant usable", err)
	}
}

func TestAccountConsentRejectsUnverifiedClaims(t *testing.T) {
	f := newAccountConsentTest(t)
	for _, c := range []struct {
		key   string
		value any
	}{
		{"nonce", "wrong"}, {"iss", "https://other.example"}, {"aud", "other-client"}, {"azp", "other-client"}, {"at_hash", "incorrect"}, {"exp", 1}, {"sub", ""}, {"aud", []string{"notes-client", "other-client"}},
	} {
		t.Run(c.key, func(t *testing.T) {
			if err := f.consent(t, "work", "subject", "bearer", func(claims map[string]any) { claims[c.key] = c.value }); !errors.Is(err, ErrReconnect) {
				t.Fatal("unverified account was accepted", err)
			}
		})
	}
	creds, err := f.m.Credentials(t.Context(), "tenant", "person")
	if err != nil || len(creds) != 0 {
		t.Fatal("invalid consent persisted", err)
	}
}

func TestCredentialConsentRequiresSignedAccountProof(t *testing.T) {
	f := newAccountConsentTest(t)
	for _, raw := range []string{"", authtest.New(t).Sign(t, "subject", "notes-client", map[string]any{"iss": testAccountIssuer, "nonce": "correct"})} {
		tx := transaction{Person: "person", Owner: "person", Provider: "notes", ClientID: "notes-client", Issuer: testAccountIssuer, Resource: testMCPResource, AccountProof: &consentProof{KeysURL: testAccountIssuer + "/keys", Nonce: "correct", Label: "work"}}
		tok := (&oauth2.Token{AccessToken: "test-token"}).WithExtra(map[string]any{"id_token": raw})
		if err := f.m.completeCredential(t.Context(), "tenant", tx, tok); !errors.Is(err, ErrReconnect) {
			t.Fatal("accepted an unverified token", err)
		}
	}
	saved, err := f.m.Credentials(t.Context(), "tenant", "person")
	if err != nil || len(saved) != 0 {
		t.Fatal("invalid grant saved", err)
	}
}

func TestCredentialIndexSurvivesConcurrentWriters(t *testing.T) {
	f := newAccountConsentTest(t)
	replica, err := New(f.store, f.m.cfg)
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for i, m := range []*Manager{f.m, replica} {
		go func() {
			subject := fmt.Sprint(i)
			entry := credentialEntry{Credential: Credential{Provider: "notes", Resource: testMCPResource, Label: "work-" + subject, Account: subject}, Issuer: testAccountIssuer, Subject: subject}
			grant := account{Transaction: transaction{Owner: "person", Person: "person", Provider: "notes", Resource: testMCPResource}, Token: oauth2.Token{AccessToken: "bearer-" + subject}}
			results <- m.saveCredential(t.Context(), "tenant", entry, grant)
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	for _, m := range []*Manager{f.m, replica} {
		creds, err := m.Credentials(t.Context(), "tenant", "person")
		if err != nil || len(creds) != 2 {
			t.Fatal("lost a concurrent account", err)
		}
		for _, c := range creds {
			got, err := m.CredentialToken(t.Context(), "tenant", "person", "notes", testMCPResource, c.ID)
			if err != nil || got != "bearer-"+c.Account {
				t.Fatal("lost a concurrent token", err)
			}
		}
	}
}
