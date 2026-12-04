package httpapi

import (
	"net/http"
	"testing"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

func TestPrimarySignInKeepsIssuersSeparate(t *testing.T) {
	f := newFixture(t)
	// A valid token from a different issuer cannot claim a Google identity.
	f.authn.UsePrimarySignIn(f.p.People)
	c := f.signIn(t, "humagen-admins")
	res, me := f.do(t, c, "GET", "/api/me", "", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("OIDC session: %d", res.StatusCode)
	}
	id := me["principal"].(map[string]any)["subject"].(string)
	if !people.ValidPersonID(id) {
		t.Fatalf("unexpected person ID: %q", id)
	}
	res, _ = f.do(t, c, "GET", "/api/people", "", "")
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("an ungranted person could read the directory: %d", res.StatusCode)
	}

	signer := newIAPStandIn(t)
	iap := newIAP(t, signer, "urmzd.com", nil)
	iap.UsePrimarySignIn(f.p.People)
	assertion := signer.sign(t, func(c map[string]any) { c["sub"] = "accounts.google.com:00u-ada" })
	who, err := iap.Authenticate(iapRequest(assertion))
	if err != nil || who.Subject == id || len(who.Granted()) != 0 {
		t.Fatalf("IAP sign-in: %+v, %v", who, err)
	}
	googleID, err := f.p.People.SignIn(t.Context(), "acme", "https://accounts.google.com", "00u-ada")
	if err != nil || who.Subject != googleID {
		t.Fatalf("IAP and the Google OIDC binding differ: %v", err)
	}
}

func TestDownstreamCredentialsCannotAuthenticate(t *testing.T) {
	f := newFixture(t)
	f.authn.UsePrimarySignIn(f.p.People)
	// Sign both OAuth access tokens with the real test issuer. An audience
	// for another service and group claims must never start a person session.
	for _, token := range []string{
		"opaque-tool-access-token",
		f.iss.Sign(t, "external-account", "tool-api", map[string]any{"org": "acme", "scp": []string{"humagen:runs:read"}}),
		f.iss.Sign(t, "external-account", audience, map[string]any{"org": "acme", "groups": []string{"humagen-admins"}}),
		f.iss.Sign(t, "external-account", audience, map[string]any{"org": "acme", "scp": []string{"tool:read"}}),
	} {
		res, _ := f.do(t, nil, "GET", "/api/me", token, "")
		if res.StatusCode != http.StatusUnauthorized {
			t.Fatalf("downstream token authenticated: %d", res.StatusCode)
		}
	}
	res, me := f.do(t, nil, "GET", "/api/me", f.machine(t, "acme", "humagen:runs:read"), "")
	if res.StatusCode != http.StatusOK || me["principal"].(map[string]any)["kind"] != "machine" {
		t.Fatalf("workspace machine credential: %d", res.StatusCode)
	}
}

func TestOffboardingInvalidatesAnExistingSession(t *testing.T) {
	st := state.NewMemory()
	f := newFixtureWith(t, platform.Config{Backends: platform.Backends{Shared: st}, RequirePrimaryPerson: true})
	f.authn.UsePrimarySignIn(f.p.People)
	c := f.signIn(t)
	res, me := f.do(t, c, "GET", "/api/me", "", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("sign-in: %d", res.StatusCode)
	}
	id := me["principal"].(map[string]any)["subject"].(string)
	if err := people.DisableSignIn(t.Context(), st, "acme", id); err != nil {
		t.Fatal(err)
	}
	res, _ = f.do(t, c, "GET", "/api/me", "", "")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("disabled session: %d", res.StatusCode)
	}
}
