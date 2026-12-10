package platform

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/alerts"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/spec"
)

// Two hygiene kinds of suggestion (RFC 0019, slice 4), each about one of
// the workspace's agents and each read from one pass's view of who ran
// (activity):
//
//   - agent.unused: an agent the workspace made 30 days ago or more has not
//     run in 30 days. It is for the agent's manager, else role:admin, and
//     opens the agent's page. It is done once the agent runs or is retired.
//   - agent.no_manager: an agent ran 5 times in 30 days with no manager,
//     while 2 or more people may change agents. It is for role:admin, and
//     opens Agent controls. It is done once a manager is set.
//
// A dismissed key of either returns only once its dismissal is dropped,
// after alerts.DismissalLife.

const (
	// hygieneWindow is how far back the hygiene kinds look at runs, and how
	// old an agent is before it is unused.
	hygieneWindow = 30 * 24 * time.Hour
	// maxActivityRuns bounds the runs one pass reads to see who ran. A
	// workspace busier than that in hygieneWindow leaves what the read did
	// not reach undecided.
	maxActivityRuns = 5000
	// activitySlack is how far past the window the read goes, as runs are
	// listed close to, not exactly, in the order they were made.
	activitySlack = time.Hour
	// busyRuns is how often an agent with no manager ran in hygieneWindow
	// before it is suggested one, and changers how many people who may
	// change agents make naming one worth it.
	busyRuns = 5
	changers = 2
	// maxChangersRead bounds the people read to count those who may change
	// agents.
	maxChangersRead = 500
	// latestEnded is how many of a schedule's latest ended runs a pass
	// keeps: as many as a schedule that keeps failing needs.
	latestEnded = 3
)

// errUndecided reports a target a pass could not decide, as its reads did
// not cover what the kind needs: its suggestion stays as it is, and nothing
// is logged.
var errUndecided = errors.New("platform: the pass could not decide")

// activity is what one pass reads of the runs in hygieneWindow, newest
// first: how many runs each agent made, evaluations left out, and each
// schedule's latest ended runs. Complete is false when the read stopped at
// maxActivityRuns before the window's start. weeks are, by project, the
// sessions people had there in weeklyWindow (workspace_maintenance_weekly.go),
// and weekComplete is whether the read reached that window's start.
type activity struct {
	complete     bool
	runs         map[string]int
	scheduled    map[string][]runs.Status
	weeks        map[string]*projectWeek
	weekComplete bool
}

type activityKey struct{}

// activityOnce reads a workspace's activity once for a pass, however many
// targets ask, and the projects its schedules are filed in.
type activityOnce struct {
	once sync.Once
	a    activity
	err  error

	filedOnce sync.Once
	filed     map[string]bool
	filedErr  error
}

// withActivity has the pass under ctx read the runs at most once.
func withActivity(ctx context.Context) context.Context {
	return context.WithValue(ctx, activityKey{}, &activityOnce{})
}

// activity is tenant's activity, read once for the pass under ctx.
func (p *Platform) activity(ctx context.Context, tenant string) (activity, error) {
	h, _ := ctx.Value(activityKey{}).(*activityOnce)
	if h == nil {
		return p.readActivity(tenant)
	}
	h.once.Do(func() { h.a, h.err = p.readActivity(tenant) })
	return h.a, h.err
}

func (p *Platform) readActivity(tenant string) (activity, error) {
	now := p.now()
	since, week := now.Add(-hygieneWindow), now.Add(-weeklyWindow)
	out := activity{runs: map[string]int{}, scheduled: map[string][]runs.Status{}, weeks: map[string]*projectWeek{}}
	read, past, reached := 0, false, false
	err := p.Runs.Each(tenant, func(r runs.Run) bool {
		if r.CreatedAt.Before(since.Add(-activitySlack)) {
			past = true
			return false
		}
		if read++; read > maxActivityRuns {
			return false
		}
		if r.CreatedAt.Before(week.Add(-activitySlack)) {
			reached = true
		}
		if r.CreatedAt.Before(since) || IsEvaluation(r) {
			return true
		}
		out.runs[r.Agent]++
		if r.Schedule != "" && r.Status.Terminal() && len(out.scheduled[r.Schedule]) < latestEnded {
			out.scheduled[r.Schedule] = append(out.scheduled[r.Schedule], r.Status)
		}
		if !r.CreatedAt.Before(week) {
			out.noteSession(r)
		}
		return true
	})
	if err != nil {
		return activity{}, err
	}
	out.complete = past || read <= maxActivityRuns
	out.weekComplete = out.complete || reached
	return out, nil
}

// maintainAgentSoon brings every suggestion about an agent up to date in
// the background, after a write that may change whom it is for or whether
// it is wanted.
func (p *Platform) maintainAgentSoon(tenant, agent string) {
	// Only the kinds whose target is an agent: a weekly update's is a project.
	for _, k := range []suggester{flaggedAnswers{p}, unusedAgents{p}, unmanagedAgents{p}} {
		p.maintainSoon(tenant, k, agent)
	}
}

// unusedAgents is agent.unused.
type unusedAgents struct{ p *Platform }

func (unusedAgents) kind() string { return spec.SuggestionUnused }

func (u unusedAgents) targets(ctx context.Context, tenant string) ([]string, error) {
	return flaggedAnswers(u).targets(ctx, tenant)
}

// returns no dismissed key until its dismissal is dropped.
func (unusedAgents) returns(suggestion, alerts.Dismissal) bool { return false }

// find is an agent the workspace made 30 days ago or more that has not run
// in 30 days, for its manager, else role:admin.
func (u unusedAgents) find(ctx context.Context, tenant, agent string) (suggestion, bool, error) {
	p := u.p
	rev, err := p.Catalog().Get(ctx, tenant, agent, 0)
	if errors.Is(err, wire.ErrNotFound) {
		return suggestion{}, false, nil
	}
	if err != nil {
		return suggestion{}, false, err
	}
	if p.AgentJobs(ctx, tenant, []wire.Revision{rev})[agent] != JobCustom {
		return suggestion{}, false, nil
	}
	made := rev.CreatedAt
	if rev.Rev > 1 {
		first, err := p.Catalog().Get(ctx, tenant, agent, 1)
		if err != nil && !errors.Is(err, wire.ErrNotFound) {
			return suggestion{}, false, err
		}
		if err == nil {
			made = first.CreatedAt
		}
	}
	if made.IsZero() || p.now().Sub(made) < hygieneWindow {
		return suggestion{}, false, nil
	}
	act, err := p.activity(ctx, tenant)
	if err != nil {
		return suggestion{}, false, err
	}
	switch {
	case act.runs[agent] > 0:
		return suggestion{}, false, nil
	case !act.complete:
		return suggestion{}, false, errUndecided
	}
	to, ok := p.agentRecipient(tenant, agent)
	if !ok {
		return suggestion{}, false, nil
	}
	home, _ := p.ProjectTree(tenant).Home(agent)
	return suggestion{
		kind: spec.SuggestionUnused, key: suggestionKey(spec.SuggestionUnused, agent), who: to.who,
		count: 1, oldest: made, newest: made,
		alert: alerts.Alert{
			Kind: alerts.Suggestion, Priority: alerts.Low, Severity: alerts.Warning, State: alerts.OpenState,
			Agent: agent, Project: home,
			Title:       p.shownAgent(tenant, agent) + " has not run in 30 days",
			Body:        "No runs in 30 days.",
			Action:      "/agents/" + url.PathEscape(agent),
			ResolveWhen: "It runs, or it is retired.",
			Who:         []string{to.who},
		},
	}, true, nil
}

// unmanagedAgents is agent.no_manager.
type unmanagedAgents struct{ p *Platform }

func (unmanagedAgents) kind() string { return spec.SuggestionNoManager }

func (n unmanagedAgents) targets(ctx context.Context, tenant string) ([]string, error) {
	return flaggedAnswers(n).targets(ctx, tenant)
}

// returns no dismissed key until its dismissal is dropped.
func (unmanagedAgents) returns(suggestion, alerts.Dismissal) bool { return false }

// find is an agent that ran busyRuns times in 30 days with no manager,
// where changers people may change agents, for role:admin. The entry agent
// and the platform roles are the platform's to look after.
func (n unmanagedAgents) find(ctx context.Context, tenant, agent string) (suggestion, bool, error) {
	p := n.p
	rev, err := p.Catalog().Get(ctx, tenant, agent, 0)
	if errors.Is(err, wire.ErrNotFound) {
		return suggestion{}, false, nil
	}
	if err != nil {
		return suggestion{}, false, err
	}
	if job := p.AgentJobs(ctx, tenant, []wire.Revision{rev})[agent]; job != JobCustom && job != JobSpecialist {
		return suggestion{}, false, nil
	}
	c, err := p.AgentControl(tenant, agent)
	if err != nil {
		return suggestion{}, false, err
	}
	if c.Manager != "" {
		return suggestion{}, false, nil
	}
	act, err := p.activity(ctx, tenant)
	if err != nil {
		return suggestion{}, false, err
	}
	ran := act.runs[agent]
	switch {
	case ran < busyRuns && act.complete:
		return suggestion{}, false, nil
	case ran < busyRuns:
		return suggestion{}, false, errUndecided
	}
	if many, err := p.agentChangers(tenant, changers); err != nil || !many {
		return suggestion{}, false, err
	}
	// With no manager, agentRecipient is role:admin, when everyone sees
	// the agent and the policy has an admin role.
	to, ok := p.agentRecipient(tenant, agent)
	if !ok {
		return suggestion{}, false, nil
	}
	home, _ := p.ProjectTree(tenant).Home(agent)
	return suggestion{
		kind: spec.SuggestionNoManager, key: suggestionKey(spec.SuggestionNoManager, agent), who: to.who,
		count: ran, oldest: rev.CreatedAt, newest: rev.CreatedAt,
		alert: alerts.Alert{
			Kind: alerts.Suggestion, Priority: alerts.Low, Severity: alerts.Warning, State: alerts.OpenState,
			Agent: agent, Project: home,
			Title:       p.shownAgent(tenant, agent) + " has no manager",
			Body:        fmt.Sprintf("%d runs in 30 days.", ran),
			Action:      "/agents/" + url.PathEscape(agent) + "/control",
			ResolveWhen: "A manager is set.",
			Who:         []string{to.who},
		},
	}, true, nil
}

// agentChangers reports whether at least n people in the workspace's
// directory may change agents, reading at most maxChangersRead of them.
func (p *Platform) agentChangers(tenant string, n int) (bool, error) {
	if p.People == nil {
		return false, nil
	}
	found, read, cursor := 0, 0, ""
	for read < maxChangersRead {
		page, next, err := p.People.List(tenant, people.Query{Before: cursor})
		if err != nil {
			return false, err
		}
		for _, person := range page {
			read++
			if person.Subject != "" && p.invitationReader(tenant, person.Subject).Can(auth.AgentsWrite) {
				if found++; found >= n {
					return true, nil
				}
			}
		}
		if next == "" || len(page) == 0 {
			break
		}
		cursor = next
	}
	return false, nil
}
