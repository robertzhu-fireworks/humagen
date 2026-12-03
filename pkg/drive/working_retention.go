package drive

import (
	"context"
	"fmt"
	"time"
)

// RetainWorkingFiles drops working trees untouched since before. The head's
// touch time and absence of live base pins still have to hold at the drop.
// The caller runs it once for the deployment, in bounded reads by tenant.
func (s *Store) RetainWorkingFiles(ctx context.Context, before time.Time) error {
	if before.IsZero() {
		return fmt.Errorf("%w: working file retention needs a cutoff", ErrInvalid)
	}
	return s.tenants.Each(func(tenant string) error {
		return s.retainTenantWorkingFiles(ctx, tenant, before)
	})
}

func (s *Store) retainTenantWorkingFiles(ctx context.Context, tenant string, before time.Time) error {
	after := ""
	for ctx.Err() == nil {
		trees, cursor, err := s.TreesOf(ctx, tenant, workingTreePrefix, after, MaxPage)
		if err != nil {
			return err
		}
		for _, tree := range trees {
			if err := s.drop(ctx, tenant, tree, "retention", before); err != nil {
				return err
			}
		}
		if cursor == "" {
			return nil
		}
		after = cursor
	}
	return ctx.Err()
}
