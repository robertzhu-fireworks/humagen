package platform

import (
	"context"
	"time"
)

func (p *Platform) runCredentialOffboarding(ctx context.Context) error {
	tick := time.NewTicker(5 * time.Minute)
	defer tick.Stop()
	for {
		var acknowledged, pending, manual int
		err := p.People.EachDisabled(ctx, func(tenant, person string) {
			result, err := p.ConnectionAuth.RevokeDisabled(ctx, tenant, person)
			if err != nil {
				pending++
			}
			acknowledged += result.Acknowledged
			pending += result.Pending
			manual += result.Manual
		})
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil || pending > 0 || manual > 0 {
			p.log.Warn("credential offboarding has outstanding work", "directory_error", err != nil, "pending", pending, "manual", manual, "acknowledged", acknowledged)
		} else if acknowledged > 0 {
			p.log.Info("provider acknowledged credential revocation", "count", acknowledged)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}
