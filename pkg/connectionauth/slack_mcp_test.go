package connectionauth

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/state"
)

func TestSlackMCPGrantsAreBoundToTheConsentingUserAndWorkspace(t *testing.T) {
	provider := SlackMCPProvider()
	provider.ClientID, provider.ClientSecret = "registered", "secret"
	tokenReply := `{"ok":true,"access_token":"person-token","token_type":"Bearer","user_id":"U123","team":{"id":"T123"}}`
	client := &http.Client{Transport: transport(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != slackMCPToken || req.ParseForm() != nil ||
			req.Form.Get("code_verifier") == "" || req.Form.Get("client_secret") != "secret" {
			t.Fatalf("unexpected token exchange: %s", req.URL)
		}
		return response(tokenReply), nil
	})}
	m, err := New(state.NewMemory(), Config{Key: []byte(strings.Repeat("s", 32)),
		RedirectURL: "https://humagen.test/connections/callback", HTTP: client,
		RequireMCPAccounts: true, Providers: []Provider{provider}})
	if err != nil {
		t.Fatal(err)
	}
	connect := func() error {
		t.Helper()
		begin, err := m.BeginCredential(t.Context(), "workspace", "ana", SlackMCPName, SlackMCPResource, "work", nil)
		if err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(begin.URL)
		if err != nil || u.Host != "slack.com" || u.Path != "/oauth/v2_user/authorize" ||
			u.Query().Get("scope") != strings.Join(provider.Scopes, ",") || u.Query().Get("nonce") != "" {
			t.Fatalf("invalid Slack consent URL: %v", err)
		}
		return m.Complete(t.Context(), "workspace", "ana", SlackMCPName, nonceOf(t, begin), "code")
	}
	if err := connect(); err != nil {
		t.Fatal(err)
	}
	entries, err := m.Credentials(t.Context(), "workspace", "ana")
	if err != nil || len(entries) != 1 || entries[0].Account != "T123/U123" {
		t.Fatalf("unexpected account list: %v, %v", entries, err)
	}
	id := entries[0].ID
	if token, err := m.CredentialToken(t.Context(), "workspace", "ana", SlackMCPName, SlackMCPResource, id); err != nil || token != "person-token" {
		t.Fatal("the authorized owner could not use the grant")
	}
	if _, err := m.CredentialToken(t.Context(), "workspace", "ben", SlackMCPName, SlackMCPResource, id); err == nil {
		t.Fatal("another person could use the grant")
	}
	tokenReply = `{"ok":true,"access_token":"unverified","token_type":"Bearer","team":{"id":"T123"}}`
	if err := connect(); !errors.Is(err, ErrReconnect) {
		t.Fatalf("missing user identity did not stop consent: %v", err)
	}
}
