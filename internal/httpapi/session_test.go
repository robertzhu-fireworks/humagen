package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/auth"
)

func TestAddingABrowserSessionSweepsExpiredSessions(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ada := auth.Principal{Tenant: "acme", Subject: "ada", Kind: auth.User}
	a := &Authn{
		now: func() time.Time { return now },
		sessions: map[string]session{
			"discarded": {who: ada, expires: now.Add(-time.Second)},
			"active":    {who: ada, expires: now.Add(time.Hour)},
		},
	}

	a.addSession("new", ada, now)

	if _, ok := a.sessions["discarded"]; ok {
		t.Fatal("an expired session whose cookie was discarded was retained")
	}
	if len(a.sessions) != 2 {
		t.Fatalf("sessions = %d, want the active and newly issued sessions", len(a.sessions))
	}
	assertBrowserSessionAuthenticates(t, a, "active", ada)
	assertBrowserSessionAuthenticates(t, a, "new", ada)
}

func TestBrowserSessionsAreBoundedPerSubject(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	ada := auth.Principal{Tenant: "acme", Subject: "ada", Kind: auth.User}
	otherTenant := auth.Principal{Tenant: "globex", Subject: "ada", Kind: auth.User}
	a := &Authn{now: func() time.Time { return now }, sessions: map[string]session{
		"other-tenant": {who: otherTenant, expires: now.Add(sessionTTL)},
	}}
	for i := range maxBrowserSessionsPerSubject {
		id := fmt.Sprintf("old-%02d", i)
		a.sessions[id] = session{who: ada, expires: now.Add(sessionTTL)}
	}

	a.addSession("new", ada, now)

	if _, ok := a.sessions["old-00"]; ok {
		t.Fatal("the deterministic oldest session was retained over the per-subject limit")
	}
	if len(a.sessions) != maxBrowserSessionsPerSubject+1 {
		t.Fatalf("sessions = %d, want %d for Acme Ada and one for Globex Ada", len(a.sessions), maxBrowserSessionsPerSubject)
	}
	assertBrowserSessionAuthenticates(t, a, "new", ada)
	assertBrowserSessionAuthenticates(t, a, "other-tenant", otherTenant)
}

func TestBrowserSessionsAreBoundedProcessWide(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	a := &Authn{now: func() time.Time { return now }, sessions: make(map[string]session, maxBrowserSessions)}
	for i := range maxBrowserSessions {
		expires := now.Add(2 * time.Hour)
		if i == 0 {
			expires = now.Add(time.Hour)
		}
		id := fmt.Sprintf("session-%05d", i)
		a.sessions[id] = session{
			who:     auth.Principal{Tenant: "acme", Subject: fmt.Sprintf("person-%05d", i), Kind: auth.User},
			expires: expires,
		}
	}
	newest := auth.Principal{Tenant: "acme", Subject: "new-person", Kind: auth.User}

	a.addSession("new", newest, now)

	if _, ok := a.sessions["session-00000"]; ok {
		t.Fatal("the earliest-expiring session was retained over the process limit")
	}
	if len(a.sessions) != maxBrowserSessions {
		t.Fatalf("sessions = %d, want process limit %d", len(a.sessions), maxBrowserSessions)
	}
	assertBrowserSessionAuthenticates(t, a, "session-00001", a.sessions["session-00001"].who)
	assertBrowserSessionAuthenticates(t, a, "new", newest)
}

func assertBrowserSessionAuthenticates(t *testing.T, a *Authn, id string, want auth.Principal) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.AddCookie(&http.Cookie{Name: a.cookieName("humagen_session"), Value: id})
	got, err := a.Authenticate(r)
	if err != nil || got.Subject != want.Subject || got.Tenant != want.Tenant {
		t.Fatalf("session %q authenticated as %#v, %v; want %s in %s", id, got, err, want.Subject, want.Tenant)
	}
}
