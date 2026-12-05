package connectionauth

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

var errManualRevocation = errors.New("provider requires manual revocation")

type revokeTarget struct{ URL, Method string }

// The provider must acknowledge revocation on the same origin that received
// the exchanged code. Discovery never delegates client secrets to another host.
func grantTarget(md metadata, secret string) *revokeTarget {
	endpoint, err := url.Parse(md.RevocationEndpoint)
	token, tokenErr := url.Parse(md.TokenEndpoint)
	if err != nil || tokenErr != nil || !safeURL(md.RevocationEndpoint) || !safeURL(md.TokenEndpoint) || endpoint.RawQuery != "" || !strings.EqualFold(endpoint.Host, token.Host) {
		return nil
	}
	methods := md.RevocationMethods
	method := "none"
	if secret != "" {
		switch {
		case len(methods) == 0 || slices.Contains(methods, "client_secret_basic"):
			method = "client_secret_basic"
		case slices.Contains(methods, "client_secret_post"):
			method = "client_secret_post"
		default:
			return nil
		}
	} else if len(methods) > 0 && !slices.Contains(methods, "none") {
		return nil
	}
	return &revokeTarget{URL: endpoint.String(), Method: method}
}

func (m *Manager) revokeGrant(ctx context.Context, a account) error {
	tx := a.Transaction
	// Google revokes across all clients of a project. Native providers need an
	// explicit, grant-scoped protocol before automatic revocation is safe.
	if (tx.Native && tx.Revocation == nil) || tx.Issuer == "https://accounts.google.com" || tx.TokenURL == "https://oauth2.googleapis.com/token" {
		return errManualRevocation
	}
	target := tx.Revocation
	if target == nil {
		md, err := m.issuerMetadata(ctx, tx.Issuer)
		if err != nil {
			return err
		}
		if md.TokenEndpoint != tx.TokenURL {
			return errManualRevocation
		}
		target = grantTarget(md, tx.ClientSecret)
	}
	if target == nil {
		return errManualRevocation
	}
	for _, pair := range []struct{ hint, value string }{{"refresh_token", a.Token.RefreshToken}, {"access_token", a.Token.AccessToken}} {
		if pair.value == "" {
			continue
		}
		form := url.Values{"token": {pair.value}, "token_type_hint": {pair.hint}}
		if target.Method != "client_secret_basic" {
			form.Set("client_id", tx.ClientID)
		}
		if target.Method == "client_secret_post" {
			form.Set("client_secret", tx.ClientSecret)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.URL, strings.NewReader(form.Encode()))
		if err != nil {
			return ErrUnavailable
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if target.Method == "client_secret_basic" {
			req.SetBasicAuth(url.QueryEscape(tx.ClientID), url.QueryEscape(tx.ClientSecret))
		}
		resp, err := m.client.Do(req)
		if err != nil {
			return ErrUnavailable
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return ErrUnavailable
		}
	}
	return nil
}

// Revocations counts acknowledged grants separately from outstanding work.
// No provider response, person's identity, or token enters the report.
type Revocations struct{ Acknowledged, Pending, Manual int }

func (m *Manager) RevokeDisabled(ctx context.Context, tenant, person string) (Revocations, error) {
	var totals Revocations
	if m == nil || m.cfg.CheckPerson == nil || !people.ValidPersonID(person) || !errors.Is(m.cfg.CheckPerson(ctx, tenant, person), people.ErrDisabled) {
		return totals, ErrInvalid
	}
	for _, prefix := range []string{ownerPrefix("credential", person), ownerPrefix("account", person), ownerPrefix("account", WorkspaceOwner), ownerPrefix("revocation-pending", person)} {
		q := state.Query{Prefix: prefix, Limit: 64}
		for {
			if err := ctx.Err(); err != nil {
				return totals, err
			}
			rows, next, err := m.records.List(tenant, q)
			if err != nil {
				return totals, err
			}
			for _, row := range rows {
				changed, err := m.revokeRow(ctx, tenant, person, row)
				switch {
				case errors.Is(err, errManualRevocation):
					totals.Manual++
				case err != nil:
					totals.Pending++
				case changed:
					totals.Acknowledged++
				}
			}
			if next == "" {
				break
			}
			q.After = next
		}
	}
	return totals, nil
}

func (m *Manager) revokeRow(ctx context.Context, tenant, person string, row state.Item[string]) (bool, error) {
	var a account
	if err := m.open(tenant, row.Key, row.Value, &a); err != nil {
		return false, err
	}
	if a.Transaction.Person != person {
		return false, nil
	}
	if a.LeaseUntil.After(m.now()) {
		return false, ErrBusy
	}
	// An in-flight refresh finishes before this worker claims the row. A crash
	// or outage leaves the encrypted tokens available for a later replica.
	a.LeaseUntil = m.now().Add(2 * time.Minute)
	encoded, err := m.seal(tenant, row.Key, a)
	if err != nil {
		return false, err
	}
	b := m.records.Batch()
	b.PutAt(tenant, row.Key, encoded, row.Version)
	if err = b.Commit(); err != nil {
		return false, err
	}
	if err = m.revokeGrant(ctx, a); err != nil {
		return false, err
	}
	b = m.records.Batch()
	if strings.HasPrefix(row.Key, ownerPrefix("credential", person)) {
		entries, version, err := m.credentialIndex(tenant, person)
		if err != nil {
			return false, err
		}
		entries = slices.DeleteFunc(entries, func(e credentialEntry) bool { return recordKey("credential", person, e.ID) == row.Key })
		if version > 0 {
			if err := m.putIndex(b, tenant, person, entries, version); err != nil {
				return false, err
			}
		}
	}
	b.DeleteAt(tenant, row.Key, row.Version+1)
	return true, b.Commit()
}

// changeAccount preserves a disabled owner's grant when another actor
// reconnects or removes a shared slot before the leader reaches it.
func (m *Manager) changeAccount(b *state.Batch[string], tenant, key string, replacement *string) error {
	old, err := m.records.Lookup(tenant, key)
	if errors.Is(err, state.ErrNotFound) {
		if replacement != nil {
			b.Create(tenant, key, *replacement)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if m.cfg.CheckPerson != nil {
		var grant account
		if err := m.open(tenant, key, old.Value, &grant); err != nil {
			return err
		}
		if grant.LeaseUntil.After(m.now()) {
			return ErrBusy
		}
		if err := m.previousGrantStatus(tenant, grant.Transaction.Person); errors.Is(err, people.ErrDisabled) {
			if err := m.queueGrant(b, tenant, grant); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	if replacement == nil {
		b.DeleteAt(tenant, key, old.Version)
	} else {
		b.PutAt(tenant, key, *replacement, old.Version)
	}
	return nil
}

func (m *Manager) retainForOffboarding(tenant string, a account) error {
	b := m.records.Batch()
	if err := m.queueGrant(b, tenant, a); err != nil {
		return err
	}
	return b.Commit()
}

func (m *Manager) queueGrant(b *state.Batch[string], tenant string, a account) error {
	key := recordKey("revocation-pending", a.Transaction.Person, rand.Text())
	a.Transaction.Verifier = ""
	a.LeaseUntil = time.Time{}
	encoded, err := m.seal(tenant, key, a)
	if err != nil {
		return err
	}
	b.Create(tenant, key, encoded)
	return nil
}

// Legacy external subjects cannot acquire a primary identity. Their slots
// may still be replaced or disconnected during the primary-sign-in migration.
func (m *Manager) previousGrantStatus(tenant, owner string) error {
	if m.cfg.RequireMCPAccounts && !people.ValidPersonID(owner) {
		return nil
	}
	return m.checkPerson(context.Background(), tenant, owner)
}
