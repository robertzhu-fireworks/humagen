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
	if tenant == "" || issuer == "" || subject == "" || strings.ContainsFunc(issuer, unicode.IsControl) || strings.ContainsFunc(subject, unicode.IsControl) {
		return "", ErrInvalid
	}
	const namespace = "person_signins"
	digest := sha256.Sum256([]byte(issuer + "\x00" + subject))
	key := hex.EncodeToString(digest[:])
	ctx, cancel := context.WithTimeout(ctx, state.Timeout)
	defer cancel()
	for {
		rec, err := s.st.Lookup(ctx, namespace, tenant, key)
		if err == nil {
			var id string
			if json.Unmarshal(rec.Value, &id) != nil || !ValidPersonID(id) {
				return "", ErrInvalid
			}
			return id, nil
		}
		if !errors.Is(err, state.ErrNotFound) {
			return "", err
		}
		id := "person:" + rand.Text()
		raw, err := json.Marshal(id)
		if err != nil {
			return "", err
		}
		err = s.st.Write(ctx, namespace, state.Create(tenant, key, raw))
		if !errors.Is(err, state.ErrConflict) {
			if err != nil {
				return "", err
			}
			return id, nil
		}
	}
}

// ValidPersonID reports whether id has the format issued by SignIn.
func ValidPersonID(id string) bool {
	suffix, ok := strings.CutPrefix(id, "person:")
	return ok && len(suffix) >= 26 && len(suffix) <= 64 && strings.Trim(suffix, "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == ""
}
