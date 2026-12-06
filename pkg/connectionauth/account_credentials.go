package connectionauth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/urmzd/humagen/pkg/state"
	"golang.org/x/oauth2"
)

// Credential describes one provider grant to its consenting person. The
// provider confirms Account. ID is the capability selector.
type Credential struct {
	Resource string `json:"resource"`
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Label    string `json:"label"`
	Account  string `json:"account"`
}

type credentialEntry struct {
	Credential
	Issuer, Subject string
}
type consentProof struct{ KeysURL, Nonce, Label string }

var labelPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

func (m *Manager) needsAccountProof(tx transaction) bool {
	p := m.providers[tx.Provider]
	return m.cfg.RequireMCPAccounts && tx.Owner == tx.Person && (!tx.Native || p.AccountKeysURL != "" || slackMCP(p))
}

// BeginCredential begins personal MCP consent. The optional label is a local
// nickname. The account is unknown until the code exchange completes.
func (m *Manager) BeginCredential(ctx context.Context, tenant, person, provider, resource, label string, reg *Registration) (Authorization, error) {
	if label != "" && !labelPattern.MatchString(label) {
		return Authorization{}, fmt.Errorf("%w: label uses 1 to 32 lowercase letters, digits or hyphens and starts with a letter", ErrInvalid)
	}
	return m.beginRegistered(ctx, tenant, person, person, provider, resource, reg, "", &label)
}

func (m *Manager) completeCredential(ctx context.Context, tenant string, tx transaction, token *oauth2.Token) error {
	proof := tx.AccountProof
	if slackMCP(m.providers[tx.Provider]) && tx.Native && tx.Resource == SlackMCPResource && tx.Owner == tx.Person && proof != nil {
		subject, ok := slackMCPSubject(token)
		if !ok {
			return ErrReconnect
		}
		return m.saveProvenCredential(ctx, tenant, tx, token, subject, subject)
	}
	raw, _ := token.Extra("id_token").(string)
	if proof == nil || tx.Owner != tx.Person || len(raw) == 0 || len(raw) > 32<<10 {
		return ErrReconnect
	}
	keyset := oidc.NewRemoteKeySet(oidc.ClientContext(ctx, m.client), proof.KeysURL)
	verify := oidc.NewVerifier(tx.Issuer, keyset, &oidc.Config{ClientID: tx.ClientID, Now: m.now})
	id, err := verify.Verify(ctx, raw)
	if err != nil || len(id.Audience) != 1 || id.Subject == "" || len(id.Subject) > 255 || strings.ContainsFunc(id.Subject, unicode.IsControl) || subtle.ConstantTimeCompare([]byte(id.Nonce), []byte(proof.Nonce)) != 1 {
		return ErrReconnect
	}
	var claims struct {
		Email           string `json:"email"`
		Verified        bool   `json:"email_verified"`
		AuthorizedParty string `json:"azp"`
	}
	if id.Claims(&claims) != nil || (claims.AuthorizedParty != "" && claims.AuthorizedParty != tx.ClientID) || (id.AccessTokenHash != "" && id.VerifyAccessToken(token.AccessToken) != nil) {
		return ErrReconnect
	}
	display := id.Subject
	if claims.Verified && claims.Email != "" && len(claims.Email) <= 320 && !strings.ContainsFunc(claims.Email, unicode.IsControl) {
		display = claims.Email
	}
	return m.saveProvenCredential(ctx, tenant, tx, token, id.Subject, display)
}

func (m *Manager) saveProvenCredential(ctx context.Context, tenant string, tx transaction, token *oauth2.Token, subject, display string) error {
	entry := credentialEntry{Credential: Credential{Provider: tx.Provider, Label: tx.AccountProof.Label, Account: display, Resource: tx.Resource}, Issuer: tx.Issuer, Subject: subject}
	tx.AccountProof = nil
	scopes, known := grantedScopes(token)
	return m.saveCredential(ctx, tenant, entry, account{Transaction: tx, Token: *token, GrantedScopes: scopes, ScopesKnown: known})
}

func (m *Manager) credentialIndex(tenant, person string) ([]credentialEntry, int64, error) {
	key := recordKey("credential-index", person, "v1")
	row, err := m.records.Lookup(tenant, key)
	if errors.Is(err, state.ErrNotFound) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	var entries []credentialEntry
	if err = m.open(tenant, key, row.Value, &entries); err != nil {
		return nil, 0, err
	}
	if len(entries) > MaxAccounts {
		return nil, 0, ErrInvalid
	}
	return entries, row.Version, nil
}

func (m *Manager) putIndex(batch *state.Batch[string], tenant, person string, entries []credentialEntry, version int64) error {
	key := recordKey("credential-index", person, "v1")
	encr, err := m.seal(tenant, key, entries)
	if err != nil {
		return err
	}
	if version == 0 {
		batch.Create(tenant, key, encr)
	} else {
		batch.PutAt(tenant, key, encr, version)
	}
	return nil
}

func (m *Manager) saveCredential(ctx context.Context, tenant string, entry credentialEntry, grant account) error {
	owner := grant.Transaction.Owner
	return state.Retry(func() error {
		if err := m.checkPerson(ctx, tenant, owner); err != nil {
			return errors.Join(err, m.retainForOffboarding(tenant, grant))
		}
		entries, version, err := m.credentialIndex(tenant, owner)
		if err != nil {
			return err
		}
		index := slices.IndexFunc(entries, func(e credentialEntry) bool {
			return e.Provider == entry.Provider && e.Issuer == entry.Issuer && e.Subject == entry.Subject && e.Resource == entry.Resource
		})
		next := entry
		if index >= 0 {
			next.ID = entries[index].ID
			if next.Label == "" {
				next.Label = entries[index].Label
			}
		} else {
			if len(entries) >= MaxAccounts {
				return fmt.Errorf("%w: credential limit reached", ErrInvalid)
			}
			next.ID = rand.Text()
			if next.Label == "" {
				next.Label = "account-" + strings.ToLower(next.ID[:12])
			}
		}
		for _, e := range entries {
			if e.Provider == next.Provider && e.Label == next.Label && e.ID != next.ID {
				return fmt.Errorf("%w: credential label already in use", ErrInvalid)
			}
		}
		if index < 0 {
			entries = append(entries, next)
		} else {
			entries[index] = next
		}
		b := m.records.Batch()
		if err := m.putIndex(b, tenant, owner, entries, version); err != nil {
			return err
		}
		key := recordKey("credential", owner, next.ID)
		encr, err := m.seal(tenant, key, grant)
		if err != nil {
			return err
		}
		b.Put(tenant, key, encr)
		return b.Commit()
	})
}

// Credentials lists only the authenticated owner's saved accounts. Never
// return the OAuth token, grant revision, signing proof or issuer key.
func (m *Manager) Credentials(ctx context.Context, tenant, person string) ([]Credential, error) {
	if m == nil {
		return nil, nil
	}
	if !identity(tenant, person) {
		return nil, ErrInvalid
	}
	if err := m.checkPerson(ctx, tenant, person); err != nil {
		return nil, err
	}
	entries, _, err := m.credentialIndex(tenant, person)
	if err != nil {
		return nil, err
	}
	out := make([]Credential, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Credential)
	}
	return out, nil
}

// CredentialToken opens only an explicitly selected credential at its original
// resource. Callers must first apply the project's credential allow-list.
func (m *Manager) CredentialToken(ctx context.Context, tenant, person, provider, resource, id string) (string, error) {
	if m == nil || !identity(tenant, person) || id == "" {
		return "", ErrInvalid
	}
	entries, _, err := m.credentialIndex(tenant, person)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(entries, func(e credentialEntry) bool { return e.ID == id && e.Provider == provider && e.Resource == resource }) {
		return "", ErrReconnect
	}
	return m.waitToken(ctx, tenant, person, provider, recordKey("credential", person, id), true)
}

func (m *Manager) DisconnectCredential(ctx context.Context, tenant, person, provider, id string) error {
	if m == nil || !identity(tenant, person) || id == "" {
		return ErrInvalid
	}
	return state.Retry(func() error {
		if err := m.checkPerson(ctx, tenant, person); err != nil {
			return err
		}
		entries, version, err := m.credentialIndex(tenant, person)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(entries, func(e credentialEntry) bool { return e.ID == id && e.Provider == provider })
		if i < 0 {
			return ErrInvalid
		}
		b := m.records.Batch()
		if err := m.putIndex(b, tenant, person, slices.Delete(entries, i, i+1), version); err != nil {
			return err
		}
		b.Delete(tenant, recordKey("credential", person, id))
		return b.Commit()
	})
}
