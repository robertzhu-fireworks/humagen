package platform_test

import (
	"sync"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/operations"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/threads"
)

// housekeeping runs a platform whose turns are followed by housekeeping:
// scribe, which has tools of its own, names the runs and keeps memory.
func housekeeping(t *testing.T) *platform.Platform {
	t.Helper()
	p := startWith(t, platform.Config{OfflineHooks: true})
	spec := wire.AgentSpec{Name: "scribe", Model: "offline", Provider: "offline", SystemPrompt: "x", Tools: []string{platform.ToolFileRead, platform.ToolFileList}}
	if _, err := p.Agents.Create(t.Context(), tenant, spec, "test"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetSettings(t.Context(), tenant, platform.Settings{TitleAgent: "scribe", MemoryAgent: "scribe"}); err != nil {
		t.Fatal(err)
	}
	return p
}

// endingsSettled waits until no run's ending is left to act on: housekeeping after
// a turn has started, or been held, by then.
func endingsSettled(t *testing.T, p *platform.Platform) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		pending, err := p.Runs.PendingCompletions()
		if err == nil && len(pending) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("endings still pending: %d (%v)", len(pending), err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func housekeepingRuns(p *platform.Platform) []runs.Run {
	var out []runs.Run
	for _, r := range p.Runs.List(tenant, 0) {
		if r.Origin == runs.OriginSystem {
			out = append(out, r)
		}
	}
	return out
}

// Every housekeeping run only answers: whatever tools its agent has, none is
// offered to it. Each ended run is kept in its job's tally.
func TestEveryHousekeepingRunGetsNoTools(t *testing.T) {
	p := housekeeping(t)
	first, err := p.Converse(t.Context(), tenant, platform.Turn{ID: "api-1", Agent: "lead", Text: "Plan the launch"})
	if err != nil {
		t.Fatal(err)
	}
	await(t, p, first.ID, runs.Completed)
	deadline := time.Now().Add(15 * time.Second)
	for len(housekeepingRuns(p)) < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("housekeeping runs = %+v", housekeepingRuns(p))
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, r := range housekeepingRuns(p) {
		if tools := wire.Meta(r.Tag())[operations.MetaTools]; tools != "[]" {
			t.Fatalf("housekeeping run %s (%s) may use %q", r.ID, wire.Meta(r.Tag())["humagen.hook"], tools)
		}
		await(t, p, r.ID, runs.Completed)
	}
	endingsSettled(t, p)
	used, err := p.HousekeepingUsage(tenant)
	if err != nil {
		t.Fatal(err)
	}
	byJob := map[string]int{}
	for _, j := range used.Jobs {
		byJob[j.Job] = j.Runs
	}
	if byJob[platform.HousekeepingNaming] != 1 || byJob[platform.HousekeepingMemory] != 1 || used.TodayRuns != 2 {
		t.Fatalf("the jobs' tallies = %+v", used)
	}
}

// At the day's ceiling housekeeping does without its model: no title run,
// no memory run, and a session keeps its first-message title.
func TestAtTheCeilingHousekeepingDoesWithoutItsModel(t *testing.T) {
	p := housekeeping(t)
	if err := p.SetHousekeeping(tenant, platform.Housekeeping{DailyRuns: 0, DailySpendMicros: 5_000_000}); err != nil {
		t.Fatal(err)
	}
	first, err := p.Converse(t.Context(), tenant, platform.Turn{ID: "api-1", Agent: "lead", Text: "Plan the launch"})
	if err != nil {
		t.Fatal(err)
	}
	await(t, p, first.ID, runs.Completed)
	endingsSettled(t, p)
	if got := housekeepingRuns(p); len(got) != 0 {
		t.Fatalf("housekeeping ran at its ceiling: %+v", got)
	}
}

// A session's naming is held at the ceiling too: its model is never asked,
// and the session keeps its placeholder. Below it, each naming is counted.
func TestAtTheCeilingASessionKeepsItsFirstMessageTitle(t *testing.T) {
	f := &titles{name: "Sea and harbour sentences"}
	p := startTitled(t, f)
	named := titleSession(t, p, longFirst)
	p.WaitTitles()
	if th := record(t, p, named.ID); th.TitleSource != threads.TitleGenerated {
		t.Fatalf("below the ceiling: %q (%s)", th.Title, th.TitleSource)
	}
	used, err := p.HousekeepingUsage(tenant)
	if err != nil || used.Jobs[0].Job != platform.HousekeepingNaming || used.Jobs[0].Runs != 1 {
		t.Fatalf("naming's tally = %+v, %v", used, err)
	}
	if err := p.SetHousekeeping(tenant, platform.Housekeeping{DailyRuns: 1, DailySpendMicros: 5_000_000}); err != nil {
		t.Fatal(err)
	}
	held := titleSession(t, p, longFirst+" again")
	p.WaitTitles()
	if th := record(t, p, held.ID); th.TitleSource != threads.TitlePlaceholder || th.Title != held.Thread.Title {
		t.Fatalf("at the ceiling: %q (%s)", th.Title, th.TitleSource)
	}
	if asked := f.calls(); len(asked) != 1 {
		t.Fatalf("the model was asked %d times, want once", len(asked))
	}
}

// A turn's housekeeping done again, as a completion is when a later step
// fails, joins the run it already started: the day's tally keeps that run
// once and holds no start for it, however many calls start it at once.
func TestHousekeepingDoneAgainIsCountedOnce(t *testing.T) {
	p := startWith(t, platform.Config{OfflineHooks: true})
	spec := wire.AgentSpec{Name: "scribe", Model: "offline", Provider: "offline", SystemPrompt: "x"}
	if _, err := p.Agents.Create(t.Context(), tenant, spec, "test"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetSettings(t.Context(), tenant, platform.Settings{TitleAgent: "scribe"}); err != nil {
		t.Fatal(err)
	}
	turn := runs.Run{Tenant: tenant, ID: "turn-1", Agent: "lead", Text: "Plan the launch"}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := p.AfterTurn(t.Context(), turn); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	started := housekeepingRuns(p)
	if len(started) != 1 {
		t.Fatalf("housekeeping runs = %+v", started)
	}
	await(t, p, started[0].ID, runs.Completed)
	endingsSettled(t, p)
	// Done again once it has ended.
	if err := p.AfterTurn(t.Context(), turn); err != nil {
		t.Fatal(err)
	}
	endingsSettled(t, p)
	used, err := p.HousekeepingUsage(tenant)
	if err != nil {
		t.Fatal(err)
	}
	if used.Jobs[0].Job != platform.HousekeepingNaming || used.Jobs[0].Runs != 1 || used.TodayRuns != 1 || used.TodayGoing != 0 {
		t.Fatalf("the naming tally after a replay = %+v", used)
	}
}
