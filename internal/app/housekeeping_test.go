package app

import (
	"testing"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/spec"
)

// workspace.housekeeping is applied at every start: a field left out takes
// its default, and a file that leaves the ceiling out has the defaults
// again.
func TestTheFileSetsTheHousekeepingCeiling(t *testing.T) {
	p := newProjectsPlatform(t)
	doc := func(w spec.Workspace) spec.Config {
		return spec.Config{Platforms: []spec.Platform{{Metadata: spec.Metadata{Name: "acme"}, Spec: spec.PlatformSpec{Workspace: w}}}}
	}
	if h := p.Settings("acme").Housekeeping; h == nil || *h != (platform.Housekeeping{DailyRuns: 2000, DailySpendMicros: 5_000_000}) {
		t.Fatalf("a new workspace's ceiling = %+v", h)
	}
	runs := 50
	if err := applyPlatforms(t.Context(), p, doc(spec.Workspace{Housekeeping: &spec.Housekeeping{DailyRuns: &runs}}), nil); err != nil {
		t.Fatal(err)
	}
	if h := p.Settings("acme").Housekeeping; *h != (platform.Housekeeping{DailyRuns: 50, DailySpendMicros: 5_000_000}) {
		t.Fatalf("the file's ceiling = %+v", h)
	}
	if err := applyPlatforms(t.Context(), p, doc(spec.Workspace{}), nil); err != nil {
		t.Fatal(err)
	}
	if h := p.Settings("acme").Housekeeping; *h != (platform.Housekeeping{DailyRuns: 2000, DailySpendMicros: 5_000_000}) {
		t.Fatalf("a file that leaves the ceiling out kept %+v, not the defaults", h)
	}
}
