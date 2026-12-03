package platform

import (
	"context"
	"time"
)

// retainWorkingFiles is a leader task. Host scratch and temporary working
// copies still have separate per-process cleanup.
func (p *Platform) retainWorkingFiles(ctx context.Context) error {
	if !p.sharedWorkingFiles() {
		return nil
	}
	tick := time.NewTicker(retainEvery)
	defer tick.Stop()
	for {
		if err := p.Drive.RetainWorkingFiles(ctx, p.now().Add(-SandboxRetention)); err != nil && ctx.Err() == nil {
			p.log.Warn("platform: working file retention will retry", "error", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}
