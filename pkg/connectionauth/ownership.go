package connectionauth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

// ReassignOffline moves grants and their bindings for one verified subject.
// Run with a transaction-backed store while all application writers are stopped.
// Opaque credential slots are re-encrypted against their new keys, never copied
// between keys as ciphertext. Pending browser consent has to be started again.
func (m *Manager) ReassignOffline(ctx context.Context, tenant, from, to string) (int, error) {
	if m == nil || !identity(tenant, from) || !strings.HasPrefix(from, "tailscale:") || !people.ValidPersonID(to) {
		return 0, ErrInvalid
	}
	count := 0
	batch := m.records.Batch()
	for q := (state.Query{Limit: 128}); ; {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		rows, next, err := m.records.List(tenant, q)
		if err != nil {
			return 0, err
		}
		for _, row := range rows {
			changed, err := m.reassignRow(tenant, from, to, row, batch)
			if err != nil {
				return 0, err
			}
			if changed {
				count++
			}
		}
		if next == "" {
			break
		}
		q.After = next
	}
	if err := batch.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}

func (m *Manager) reassignRow(tenant, from, to string, row state.Item[string], b *state.Batch[string]) (bool, error) {
	kind, _, ok := strings.Cut(row.Key, "/")
	if !ok {
		return false, errors.New("unrecognized OAuth state key shape")
	}
	oldPrefix := ownerPrefix(kind, from)
	suffix, owned := strings.CutPrefix(row.Key, oldPrefix)
	key := row.Key
	if owned {
		key = ownerPrefix(kind, to) + suffix
	}

	var raw json.RawMessage
	if err := m.open(tenant, row.Key, row.Value, &raw); err != nil {
		return false, errors.New("cannot authenticate an encrypted OAuth record")
	}
	switch kind {
	case "account", "credential", "revocation-pending":
		var held account
		if json.Unmarshal(raw, &held) != nil {
			return false, errors.New("invalid encrypted OAuth grant")
		}
		actor := held.Transaction.Person == from
		owner := held.Transaction.Owner == from
		if !owned && !actor && !owner {
			return false, nil
		}
		if owned != owner && kind != "revocation-pending" {
			return false, errors.New("OAuth owner disagrees with its encrypted slot")
		}
		if held.LeaseUntil.After(m.now()) {
			return false, ErrBusy
		}
		// Keep unknown fields from older versions and modify only the two
		// authorization fields that belong to the application identity.
		var fields map[string]json.RawMessage
		var transaction map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(fields["Transaction"], &transaction) != nil || transaction == nil {
			return false, errors.New("invalid OAuth transaction envelope")
		}
		id, _ := json.Marshal(to)
		if actor {
			transaction["Person"] = id
		}
		if owner {
			transaction["Owner"] = id
		}
		fields["Transaction"], _ = json.Marshal(transaction)
		raw, _ = json.Marshal(fields)
	case "binding", "credential-index":
		if !owned {
			return false, nil
		}
	case "pending":
		var pending pendingConsent
		if json.Unmarshal(raw, &pending) != nil {
			return false, errors.New("invalid OAuth consent transaction")
		}
		if owned || pending.Transaction.Person == from || pending.Transaction.Owner == from {
			b.DeleteAt(tenant, row.Key, row.Version)
			return true, nil
		}
		return false, nil
	case "state":
		// A callback can no longer complete when its pending grant was
		// invalidated. Leave unrelated browser state to its normal expiry.
		var index stateIndex
		if json.Unmarshal(raw, &index) != nil {
			return false, errors.New("invalid OAuth state index")
		}
		if strings.HasPrefix(index.Pending, ownerPrefix("pending", from)) {
			b.DeleteAt(tenant, row.Key, row.Version)
			return true, nil
		}
		return false, nil
	default:
		return false, errors.New("unrecognized encrypted OAuth record kind")
	}
	encoded, err := m.seal(tenant, key, raw)
	if err != nil {
		return false, err
	}
	if key != row.Key {
		b.Create(tenant, key, encoded)
		b.DeleteAt(tenant, row.Key, row.Version)
	} else {
		b.PutAt(tenant, key, encoded, row.Version)
	}
	return true, nil
}
