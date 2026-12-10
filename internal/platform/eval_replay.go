package platform

import (
	"context"
	"fmt"

	"github.com/urmzd/humagen-sdk/orchestration/evaltrace"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/evals"
	"github.com/urmzd/humagen/pkg/runs"
)

// RecordedEvalCase snapshots inputs and outcomes only after checking the source
// run's visibility in the builder's conversation. Truncated arguments cannot replay.
func (p *Platform) recordedEvalCase(tenant, own, runID, id string, checks []evals.Check) (evals.Case, error) {
	run, err := p.Runs.Get(tenant, runID)
	if err != nil || p.privateRun(run) || !p.openWork(tenant, own)(run) {
		return evals.Case{}, ErrForbidden
	}
	events, err := p.Journal.Events(tenant, []string{runID})
	if err != nil {
		return evals.Case{}, err
	}
	retrieval, err := p.recordedRetrievalFor(tenant, own, runID, run.Text)
	if err != nil {
		return evals.Case{}, err
	}
	if retrieval == nil {
		rev, err := p.Catalog().Get(context.Background(), tenant, run.Agent, run.Rev)
		if err != nil || len(rev.Spec.Sources) > 0 || len(runs.SourcesOf(wire.Meta(run.Tag()))) > 0 || len(run.Citations) > 0 {
			return evals.Case{}, fmt.Errorf("exact recorded retrieval context is unavailable for this run")
		}
	}
	return evaltrace.Capture(runID, id, run.Text, checks, retrieval, events)
}
