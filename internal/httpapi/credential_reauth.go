package httpapi

import (
	"net/http"
	"net/url"
	"time"

	"golang.org/x/oauth2"

	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/connectionauth"
)

const googleOIDCIssuer = "https://accounts.google.com"

func credentialLoginOptions(issuer string) []oauth2.AuthCodeOption {
	if issuer == googleOIDCIssuer {
		// Google reports when the user last authenticated if the app requests
		// the claim. It cannot force reauthentication from an OIDC request.
		return []oauth2.AuthCodeOption{
			oauth2.SetAuthURLParam("prompt", "select_account"),
			oauth2.SetAuthURLParam("claims", googleAuthTimeClaim),
		}
	}
	return []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("max_age", "0"),
		oauth2.SetAuthURLParam("prompt", "login"),
	}
}

const googleAuthTimeClaim = `{"id_token":{"auth_time":{"essential":true}}}`

// credentialConsent authorizes exactly one downstream callback in its
// original session. The state and destination came from the provider manager.
type credentialConsent struct {
	state   string
	expires time.Time
}

type credentialChallenge struct {
	sessionID, provider, destination string
	consent                          credentialConsent
}

func (a *Authn) credentialLoginURL(w http.ResponseWriter, r *http.Request, out connectionauth.Authorization) (string, error) {
	c, err := r.Cookie(a.cookieName("humagen_session"))
	if err != nil || c.Value == "" {
		return "", auth.ErrForbidden
	}
	u, err := url.Parse(out.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Query().Get("state") == "" || out.Provider == "" || !a.clock().Before(out.ExpiresAt) {
		return "", connectionauth.ErrInvalid
	}
	challenge := &credentialChallenge{sessionID: c.Value, provider: out.Provider, destination: out.URL,
		consent: credentialConsent{state: u.Query().Get("state"), expires: out.ExpiresAt}}
	return a.loginURL(w, login{credential: challenge}), nil
}

func (a *Authn) finishCredentialChallenge(w http.ResponseWriter, r *http.Request, who auth.Principal, challenge *credentialChallenge) {
	// Authenticate the freshly verified identity against the original session
	// before resolving a person: switching accounts cannot create a binding.
	c, err := r.Cookie(a.cookieName("humagen_session"))
	if err != nil || c.Value != challenge.sessionID {
		http.Error(w, "The original sign-in session is required.", http.StatusForbidden)
		return
	}
	current, err := a.verified(r)
	if err != nil || who.Kind != auth.User || current.Kind != auth.User || who.Subject != current.Subject || who.Tenant != current.Tenant {
		http.Error(w, "Use the same account to add this credential.", http.StatusForbidden)
		return
	}
	if _, err := a.bindPerson(r.Context(), who); err != nil {
		http.Error(w, "Sign-in is unavailable.", http.StatusForbidden)
		return
	}
	a.mu.Lock()
	session, live := a.sessions[c.Value]
	now := a.clock()
	if !live || !now.Before(session.expires) || !now.Before(challenge.consent.expires) {
		a.mu.Unlock()
		http.Error(w, "Credential consent expired.", http.StatusForbidden)
		return
	}
	if session.credentials == nil {
		session.credentials = make(map[string]credentialConsent)
	}
	for provider, grant := range session.credentials {
		if !now.Before(grant.expires) {
			delete(session.credentials, provider)
		}
	}
	session.credentials[challenge.provider] = challenge.consent
	a.sessions[c.Value] = session
	a.mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, challenge.destination, http.StatusFound)
}

func (a *Authn) spendCredentialConsent(r *http.Request, provider, state string) bool {
	c, err := r.Cookie(a.cookieName("humagen_session"))
	if err != nil || state == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	session := a.sessions[c.Value]
	grant, ok := session.credentials[provider]
	now := a.clock()
	if !ok || grant.state != state || !now.Before(session.expires) || !now.Before(grant.expires) {
		return false
	}
	delete(session.credentials, provider)
	return true
}
