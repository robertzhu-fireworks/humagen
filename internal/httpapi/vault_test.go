package httpapi

import (
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

// exerciseVault drives the same primary IAP sign-in as deployed vault routes.
func exerciseVault(c *contract) {
	t := c.t
	t.Helper()
	st := state.NewMemory()
	f := newFixtureWith(t, platform.Config{RequirePrimaryPerson: true, Backends: platform.Backends{Shared: st}})
	var grants string
	var owner string
	for _, sub := range []string{"1234", "5678"} {
		id, err := f.p.People.SignIn(t.Context(), "acme", "https://accounts.google.com", sub)
		if err != nil {
			t.Fatal(err)
		}
		if sub == "1234" {
			owner = id
		}
		grants += fmt.Sprintf("grant admin to subject %q\n", id)
	}
	policy, err := auth.ParsePolicy("vault", fixtureRoles+grants)
	if err != nil {
		t.Fatal(err)
	}
	signer := newIAPStandIn(t)
	a := newIAP(t, signer, "urmzd.com", policy)
	a.UsePrimarySignIn(f.p.People)
	s := &Server{P: f.p, Authn: a, Log: slog.New(slog.DiscardHandler), Branding: fixtureBranding(t)}
	srv := httptest.NewUnstartedServer(s.Handler())
	a.proxy.host = normalHost(srv.Listener.Addr().String())
	srv.Start()
	t.Cleanup(srv.Close)
	v := &contract{t: t, f: &fixture{srv: srv}, spec: c.spec, seen: c.seen}
	own := signer.sign(t, nil)
	other := signer.sign(t, func(cl map[string]any) { cl["sub"] = "accounts.google.com:5678" })
	call := func(path, assertion, body string, status int) reply {
		return v.call("", "POST", path, path, body, status, "Content-Type", "application/json", iapAssertion, assertion)
	}
	const write = "/api/me/vault/rows"
	const lookup = "/api/me/vault/lookup"
	row := fmt.Sprintf(`{"category":"name","token":%q}`, strings.Repeat("a", 64))
	sealed := fmt.Sprintf(`{"version":1,"iv":"AAAAAAAAAAAAAAAA","ciphertext":%q}`, base64.StdEncoding.EncodeToString([]byte("synthetic-ciphertext")))
	body := fmt.Sprintf(`{"row":%s,"sealed":%s}`, row, sealed)
	call(write, own, body, 204)
	call(write, own, body, 204)
	call(write, own, strings.Replace(body, "AAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBB", 1), 409)
	for _, bad := range []string{body + "{}", strings.Replace(body, `"sealed":`, `"wrappedKey":"unwanted","sealed":`, 1), strings.Replace(body, "AAAAAAAAAAAAAAAA", "not an IV", 1)} {
		call(write, own, bad, 400)
	}
	call(lookup, own, `{"category":"name"}`, 400)
	call(lookup, own, strings.Replace(row, `"token":`, `"subject":"other","token":`, 1), 400)
	call(lookup, other, row, 404)
	res := call(lookup, own, row, 200)
	if res.header.Get("Cache-Control") != "no-store" || strings.TrimSpace(string(res.raw)) != sealed {
		t.Fatal("unexpected sealed row or cache policy")
	}
	// A tool dispatch can carry the owner's actual principal.
	req := iapRequest(own)
	req.Host = srv.Listener.Addr().String()
	who, err := a.Authenticate(req)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, lookup, strings.NewReader(row))
	r = r.WithContext(context.WithValue(r.Context(), dispatchedKey{}, who))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("tool dispatch: %d", w.Code)
	}
	c.call(c.f.machine(t, "acme", "runs:read"), "POST", lookup, lookup, row, 403)
	if err := people.DisableSignIn(t.Context(), st, "acme", owner); err != nil {
		t.Fatal(err)
	}
	call(lookup, own, row, 401)
}

func TestPersonalVault(t *testing.T) {
	exerciseVault(&contract{t: t, f: newFixture(t), spec: loadSpec(t), seen: map[string]bool{}})
}
