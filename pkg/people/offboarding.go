package people

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/urmzd/humagen/pkg/state"
)

type disabledPerson struct{ Tenant, Person string }

func disabledMarker(tenant, person string) state.Op {
	key := sha256.Sum256([]byte(tenant + "\x00" + person))
	raw, _ := json.Marshal(disabledPerson{tenant, person})
	return state.Put("", "disabled/"+hex.EncodeToString(key[:]), raw)
}

// EachDisabled visits permanent disablements, including those written before
// the directory was introduced. Sign-in disablement and its marker commit together.
func (s *Store) EachDisabled(ctx context.Context, visit func(tenant, person string)) error {
	const filled = "offboarding:v1"
	if _, err := s.st.Get(ctx, signInNamespace, "", filled); errors.Is(err, state.ErrNotFound) {
		rows, err := s.st.Load(ctx, signInNamespace)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Tenant != "" && ValidPersonID(row.Key) && string(row.Value) == `"disabled"` {
				if err := s.st.Write(ctx, signInNamespace, disabledMarker(row.Tenant, row.Key)); err != nil {
					return err
				}
			}
		}
		if err := s.st.Write(ctx, signInNamespace, state.Put("", filled, []byte("true"))); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	q := state.Query{Prefix: "disabled/", Limit: 128}
	for {
		rows, next, err := s.st.List(ctx, signInNamespace, "", q)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			var person disabledPerson
			if json.Unmarshal(row.Value, &person) != nil || !ValidPersonID(person.Person) || person.Tenant == "" {
				return ErrInvalid
			}
			visit(person.Tenant, person.Person)
		}
		if next == "" {
			return nil
		}
		q.After = next
	}
}
