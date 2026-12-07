package people

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode"

	"github.com/urmzd/humagen/pkg/state"
)

// SignIn returns the tenant's private person ID for a verified issuer and subject.
// Network addresses, email addresses and directory handles never identify a binding.
// The first concurrent request that commits chooses the ID for every replica.
func (s *Store) SignIn(ctx context.Context, tenant, issuer, subject string) (string, error) {
	if !validSignIn(tenant, issuer, subject) {
		return "", ErrInvalid
	}
	key := signInKey(issuer, subject)
	ctx, cancel := context.WithTimeout(ctx, state.Timeout)
	defer cancel()
	var personID string
	err := state.Retry(func() error {
		rec, err := s.st.Lookup(ctx, signInNamespace, tenant, key)
		if err == nil {
			var binding signInBinding
			if json.Unmarshal(rec.Value, &binding) == nil && ValidPersonID(binding.ID) {
				personID = binding.ID
				return s.RequireActive(ctx, tenant, personID)
			}
			// Upgrade a binding from before lifecycle records exactly once.
			if json.Unmarshal(rec.Value, &personID) != nil || !ValidPersonID(personID) {
				return ErrInvalid
			}
		} else if errors.Is(err, state.ErrNotFound) {
			personID = "person:" + rand.Text()
		} else {
			return err
		}
		raw, err := json.Marshal(signInBinding{ID: personID})
		if err != nil {
			return err
		}
		bind := state.Create(tenant, key, raw)
		if rec.Version > 0 {
			bind = state.PutAt(tenant, key, raw, rec.Version)
		}
		return s.st.Write(ctx, signInNamespace, bind, state.Create(tenant, personID, activePerson))
	})
	if err != nil {
		return "", err
	}
	return personID, nil
}

func validSignIn(tenant, issuer, subject string) bool {
	return tenant != "" && issuer != "" && subject != "" &&
		!strings.ContainsFunc(issuer, unicode.IsControl) && !strings.ContainsFunc(subject, unicode.IsControl)
}

// BindOffline reserves a person ID for a verified issuer and subject during an
// offline ownership migration. It never merges identities or replaces a binding.
// Call only on an operator-controlled transaction-backed store.
func (s *Store) BindOffline(ctx context.Context, tenant, issuer, subject, personID string) error {
	if !validSignIn(tenant, issuer, subject) || !ValidPersonID(personID) {
		return ErrInvalid
	}
	key := signInKey(issuer, subject)
	raw, err := s.st.Get(ctx, signInNamespace, tenant, key)
	if err == nil {
		var existing signInBinding
		if json.Unmarshal(raw, &existing) != nil || existing.ID != personID {
			return state.ErrConflict
		}
		return s.RequireActive(ctx, tenant, personID)
	}
	if !errors.Is(err, state.ErrNotFound) {
		return err
	}
	raw, _ = json.Marshal(signInBinding{ID: personID})
	return s.st.Write(ctx, signInNamespace,
		state.Create(tenant, key, raw), state.Create(tenant, personID, activePerson))
}

// ValidPersonID reports whether id has the format issued by SignIn.
func ValidPersonID(id string) bool {
	suffix, ok := strings.CutPrefix(id, "person:")
	return ok && len(suffix) >= 26 && len(suffix) <= 64 && strings.Trim(suffix, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}

type signInBinding struct {
	ID string `json:"id"`
}

func signInKey(issuer, subject string) string {
	digest := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return hex.EncodeToString(digest[:])
}

const signInNamespace = "person_signins"

var (
	activePerson = []byte(`"active"`)
	ErrDisabled  = errors.New("people: sign-in is disabled")
)

// RequireActive reads the current status from the shared store on every use.
func (s *Store) RequireActive(ctx context.Context, tenant, id string) error {
	if !ValidPersonID(id) || tenant == "" {
		return ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, state.Timeout)
	defer cancel()
	raw, err := s.st.Get(ctx, signInNamespace, tenant, id)
	if err != nil {
		return err
	}
	var status string
	if json.Unmarshal(raw, &status) != nil {
		return ErrInvalid
	}
	switch status {
	case "active":
		return nil
	case "disabled":
		return ErrDisabled
	default:
		return ErrInvalid
	}
}

// DisableSignIn permanently disables an existing person's binding in the tenant.
// It leaves the issuer binding in place so a later sign-in cannot create a replacement.
func DisableSignIn(ctx context.Context, st state.Store, tenant, id string) error {
	if !ValidPersonID(id) || tenant == "" || st == nil {
		return ErrInvalid
	}
	return state.Retry(func() error {
		rec, err := st.Lookup(ctx, signInNamespace, tenant, id)
		if err != nil {
			return err
		}
		var status string
		if json.Unmarshal(rec.Value, &status) != nil {
			return ErrInvalid
		}
		switch status {
		case "disabled":
			return st.Write(ctx, signInNamespace, disabledMarker(tenant, id))
		case "active":
			return st.Write(ctx, signInNamespace, state.PutAt(tenant, id, []byte(`"disabled"`), rec.Version), disabledMarker(tenant, id))
		default:
			return ErrInvalid
		}
	})
}
