package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/urmzd/humagen/pkg/state"
)

// RetainWorkingFiles drops working trees untouched since before. The head's
// touch time and absence of live base pins still have to hold at the drop.
// The caller runs it once for the deployment, in bounded reads by tenant.
func (s *Store) RetainWorkingFiles(ctx context.Context, before time.Time) error {
	if before.IsZero() {
		return fmt.Errorf("%w: working file retention needs a cutoff", ErrInvalid)
	}
	var first error
	failures := 0
	failed := func(err error) {
		if err == nil {
			return
		}
		failures++
		if first == nil {
			first = err
		}
	}
	err := s.tenants.Each(func(tenant string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		failed(s.retainTenantWorkingFiles(ctx, tenant, before, failed))
		return nil
	})
	if err != nil {
		return err
	}
	if first != nil {
		return fmt.Errorf("drive: working file retention skipped %d entries or pages: %w", failures, first)
	}
	return nil
}

func (s *Store) retainTenantWorkingFiles(ctx context.Context, tenant string, before time.Time, failed func(error)) error {
	after := ""
	for ctx.Err() == nil {
		rows, cursor, err := s.st.List(ctx, nsDir, tenant, state.Query{Prefix: workingTreePrefix, After: after, Limit: MaxPage})
		if err != nil {
			return err
		}
		for _, row := range rows {
			var tree Tree
			if err := json.Unmarshal(row.Value, &tree); err != nil || tree.Kind != FilesKind || tree.Key() != row.Key {
				failed(fmt.Errorf("%w: working tree directory key %q does not match its record", ErrInvalid, row.Key))
				continue
			}
			failed(s.drop(ctx, tenant, tree, "retention", before))
		}
		if cursor == "" {
			return nil
		}
		after = cursor
	}
	return ctx.Err()
}
