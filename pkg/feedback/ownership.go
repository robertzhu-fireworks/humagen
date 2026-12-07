package feedback

import (
	"context"
	"encoding/json"

	"github.com/urmzd/humagen/pkg/state"
)

// ReassignOffline moves a person's feedback and its per-run and per-finding
// indexes. The caller supplies a transaction-backed store with writers stopped.
func ReassignOffline(ctx context.Context, st state.Store, tenant, from, to string) (int, error) {
	count := 0
	for q := (state.Query{Prefix: "r:", Limit: 128}); ; {
		records, next, err := st.List(ctx, namespace, tenant, q)
		if err != nil {
			return 0, err
		}
		for _, record := range records {
			var value Record
			if err := json.Unmarshal(record.Value, &value); err != nil {
				return 0, err
			}
			if value.Subject != from {
				continue
			}
			old, err := st.Lookup(ctx, namespace, tenant, ownKey(value))
			if err != nil {
				return 0, err
			}
			value.Subject = to
			// Keep fields unknown to this release and all recorded prose.
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(record.Value, &fields); err != nil {
				return 0, err
			}
			fields["subject"], _ = json.Marshal(to)
			raw, err := json.Marshal(fields)
			if err != nil {
				return 0, err
			}
			if err := st.Write(ctx, namespace, state.PutAt(tenant, record.Key, raw, record.Version),
				state.Create(tenant, ownKey(value), old.Value), state.DeleteAt(tenant, old.Key, old.Version)); err != nil {
				return 0, err
			}
			count++
		}
		if next == "" {
			return count, nil
		}
		q.After = next
	}
}
