package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

const vaultNamespace = "personal_vault_rows"

var vaultCategory = regexp.MustCompile("^[a-z][a-z0-9_-]{0,63}$")
var vaultToken = regexp.MustCompile("^[0-9a-f]{64}$")

type VaultSelector struct {
	Category string `json:"category"`
	Token    string `json:"token"`
}

type VaultCiphertext struct {
	Version    int    `json:"version"`
	IV         string `json:"iv"`
	Ciphertext string `json:"ciphertext"`
}

type VaultWrite struct {
	Row    VaultSelector   `json:"row"`
	Sealed VaultCiphertext `json:"sealed"`
}

func canonicalBase64(s string, min, max int) bool {
	if len(s) > base64.StdEncoding.EncodedLen(max) {
		return false
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	return err == nil && len(b) >= min && len(b) <= max && base64.StdEncoding.EncodeToString(b) == s
}

func (v VaultCiphertext) valid() bool {
	return v.Version == 1 && canonicalBase64(v.IV, 12, 12) && canonicalBase64(v.Ciphertext, 17, 65536+16)
}

func (p *Platform) vaultKey(ctx context.Context, who auth.Principal, row VaultSelector) (string, error) {
	if !p.cfg.RequirePrimaryPerson || who.Kind != auth.User || !people.ValidPersonID(who.Subject) || who.Tenant == "" {
		return "", people.ErrDisabled
	}
	if p.People == nil || p.vaultRows == nil {
		return "", errors.New("vault storage unavailable")
	}
	if err := p.People.RequireActive(ctx, who.Tenant, who.Subject); err != nil {
		return "", err
	}
	if !vaultCategory.MatchString(row.Category) || !vaultToken.MatchString(row.Token) {
		return "", state.ErrInvalid
	}
	return who.Subject + "/" + row.Category + "/" + row.Token, nil
}

// StoreVaultRow persists only the device's encrypted value. A duplicate of the
// same sealed row can be retried. Another ciphertext never replaces it.
func (p *Platform) StoreVaultRow(ctx context.Context, who auth.Principal, input VaultWrite) error {
	key, err := p.vaultKey(ctx, who, input.Row)
	if err != nil {
		return err
	}
	if !input.Sealed.valid() {
		return state.ErrInvalid
	}
	data, err := json.Marshal(input.Sealed)
	if err != nil {
		return err
	}
	err = p.vaultRows.Write(ctx, vaultNamespace, state.Create(who.Tenant, key, data))
	if !errors.Is(err, state.ErrConflict) {
		return err
	}
	stored, err := p.vaultRows.Get(ctx, vaultNamespace, who.Tenant, key)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, stored) {
		return state.ErrConflict
	}
	return nil
}

func (p *Platform) LookupVaultRow(ctx context.Context, who auth.Principal, row VaultSelector) (VaultCiphertext, error) {
	key, err := p.vaultKey(ctx, who, row)
	if err != nil {
		return VaultCiphertext{}, err
	}
	raw, err := p.vaultRows.Get(ctx, vaultNamespace, who.Tenant, key)
	if err != nil {
		return VaultCiphertext{}, err
	}
	var sealed VaultCiphertext
	if json.Unmarshal(raw, &sealed) != nil || !sealed.valid() {
		return VaultCiphertext{}, errors.New("invalid stored vault row")
	}
	return sealed, nil
}
