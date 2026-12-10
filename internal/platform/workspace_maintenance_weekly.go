package platform

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/urmzd/humagen/pkg/alerts"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/spec"
)

// The project week (RFC 0019, slice 5): project.weekly_update, the
// suggestion about a project its people are busy in that has no schedule.
// A project with busySessions sessions from busyPeople people in
// weeklyWindow, and no schedule filed in it, is suggested to its owners. It
// opens the project's page with its Scheduled sheet, whose first action is
// Weekly Update (schedule_presets.go). It is done once a schedule is filed
// in the project, and when the project goes quiet, is archived or is gone.
// A dismissed key returns only once its dismissal is dropped.
//
// It reads the pass's one read of the runs (activity). A session counts when
// a person asked in it, in the project itself, and not a schedule, an
// assignment, an evaluation or the platform. A session in a private
// conversation or a restricted channel is never counted, so a count holds
// only what every owner, and role:admin, may read.

const (
	// weeklyWindow is how far back project.weekly_update counts sessions.
	weeklyWindow = 14 * 24 * time.Hour
	// busySessions and busyPeople are how many sessions, from how many
	// people, make a project busy enough for a weekly update.
	busySessions = 5
	busyPeople   = 2
	// maxWeekSessions bounds the sessions a pass keeps of each project, and
	// maxSessionPeople the people it keeps of each session.
	maxWeekSessions  = 200
	maxSessionPeople = 16
	// maxMaintainedProjects bounds the projects a pass looks at.
	maxMaintainedProjects = 200
	// maxOwnersTold bounds the people and roles one suggestion is for: an
	// alert names at most 20.
	maxOwnersTold = 20
)

// projectWeek is what a pass read of one project's sessions in
// weeklyWindow, by session. capped is whether it stopped keeping sessions
// at maxWeekSessions.
type projectWeek struct {
	sessions map[string]*weekSession
	capped   bool
}

// weekSession is one session of a project's week: the people who asked in
// it, and when.
type weekSession struct {
	people         []string
	oldest, newest time.Time
}

// noteSession counts a run toward its project's week when a person asked
// for it: a root run filed in a project, not raised by a schedule, an
// assignment, an evaluation or the platform. Its session is its
// conversation.
func (a *activity) noteSession(r runs.Run) {
	person := personOf(r.Actor)
	if r.Project == "" || r.Parent != "" || r.Schedule != "" || person == "" ||
		r.Origin == runs.OriginSystem || r.Origin == runs.OriginAssignment || r.Origin == runs.OriginEval {
		return
	}
	week := a.weeks[r.Project]
	if week == nil {
		week = &projectWeek{sessions: map[string]*weekSession{}}
		a.weeks[r.Project] = week
	}
	id := cmp.Or(r.Thread, r.ID)
	s := week.sessions[id]
	if s == nil {
		if len(week.sessions) >= maxWeekSessions {
			week.capped = true
			return
		}
		s = &weekSession{oldest: r.CreatedAt, newest: r.CreatedAt}
		week.sessions[id] = s
	}
	if !slices.Contains(s.people, person) && len(s.people) < maxSessionPeople {
		s.people = append(s.people, person)
	}
	if r.CreatedAt.Before(s.oldest) {
		s.oldest = r.CreatedAt
	}
	if r.CreatedAt.After(s.newest) {
		s.newest = r.CreatedAt
	}
}

// countWeek is how many sessions there are and how many people asked in
// them, and whether that makes a project busy.
func countWeek(sessions map[string]*weekSession) (n, people int, busy bool) {
	seen := map[string]bool{}
	for _, s := range sessions {
		for _, who := range s.people {
			seen[who] = true
		}
	}
	return len(sessions), len(seen), len(sessions) >= busySessions && len(seen) >= busyPeople
}

// weeklyUpdates is project.weekly_update.
type weeklyUpdates struct{ p *Platform }

func (weeklyUpdates) kind() string { return spec.SuggestionWeeklyUpdate }

// targets are the projects whose sessions in weeklyWindow, as the pass read
// them, make them busy, at most maxMaintainedProjects.
func (w weeklyUpdates) targets(ctx context.Context, tenant string) ([]string, error) {
	act, err := w.p.activity(ctx, tenant)
	if err != nil {
		return nil, err
	}
	var out []string
	for project, week := range act.weeks {
		if _, _, busy := countWeek(week.sessions); busy {
			out = append(out, project)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maxMaintainedProjects)], nil
}

// returns no dismissed key until its dismissal is dropped.
func (weeklyUpdates) returns(suggestion, alerts.Dismissal) bool { return false }

// find is a busy project with no schedule filed in it, for its owners. Its
// title names the project, and its body counts the sessions and the people
// in them. A read that did not reach weeklyWindow's start, or a project
// whose sessions were capped, leaves a project that does not look busy as
// it is.
func (w weeklyUpdates) find(ctx context.Context, tenant, project string) (suggestion, bool, error) {
	p := w.p
	tree := p.ProjectTree(tenant)
	pr, ok := tree.Get(project)
	if !ok || pr.IsRoot() || pr.PersonalOwner != "" || tree.PendingFork(project) {
		return suggestion{}, false, nil
	}
	if _, archived := tree.ArchivedOn(project); archived {
		return suggestion{}, false, nil
	}
	filed, err := p.filedProjects(ctx, tenant)
	if err != nil {
		return suggestion{}, false, err
	}
	if filed[project] {
		return suggestion{}, false, nil
	}
	act, err := p.activity(ctx, tenant)
	if err != nil {
		return suggestion{}, false, err
	}
	week := act.weeks[project]
	undecided := !act.weekComplete || week != nil && week.capped
	var open map[string]*weekSession
	if week != nil {
		if _, _, busy := countWeek(week.sessions); busy {
			if open, err = p.openSessions(tenant, week.sessions); err != nil {
				return suggestion{}, false, err
			}
		}
	}
	sessions, people, busy := countWeek(open)
	switch {
	case !busy && undecided:
		return suggestion{}, false, errUndecided
	case !busy:
		return suggestion{}, false, nil
	}
	who, ok := p.projectOwners(tenant, project)
	if !ok {
		return suggestion{}, false, nil
	}
	s := suggestion{
		kind: spec.SuggestionWeeklyUpdate, key: suggestionKey(spec.SuggestionWeeklyUpdate, project),
		who: strings.Join(who, ","), count: sessions,
	}
	for _, x := range open {
		if s.oldest.IsZero() || x.oldest.Before(s.oldest) {
			s.oldest = x.oldest
		}
		if x.newest.After(s.newest) {
			s.newest = x.newest
		}
	}
	counted := fmt.Sprintf("%d sessions", sessions)
	if week.capped {
		counted = "At least " + counted
	}
	s.alert = alerts.Alert{
		Kind: alerts.Suggestion, Priority: alerts.Low, Severity: alerts.Warning, State: alerts.OpenState,
		Project:     project,
		Title:       cmp.Or(pr.Title, pr.Name) + " has no weekly update",
		Body:        fmt.Sprintf("%s from %d people in 14 days.", counted, people),
		Action:      scheduledSheet(project),
		ResolveWhen: "A schedule is filed in the project.",
		Who:         who,
	}
	return s, true, nil
}

// scheduledSheet is the console's path to a project's page with its
// Scheduled sheet open: /projects/<name>?sheet=scheduled. A console that
// does not know the sheet opens the project's page.
func scheduledSheet(project string) string {
	return "/projects/" + url.PathEscape(project) + "?sheet=scheduled"
}

// openSessions are the sessions every owner of their project may read: none
// in a private conversation or a restricted channel. Their records are read
// in one batch. A session whose record is gone is counted, as privateThread
// counts it.
func (p *Platform) openSessions(tenant string, sessions map[string]*weekSession) (map[string]*weekSession, error) {
	found, err := p.Threads.Many(tenant, slices.Sorted(maps.Keys(sessions)))
	if err != nil {
		return nil, err
	}
	out := maps.Clone(sessions)
	for _, th := range found {
		if p.confined(tenant, th) {
			delete(out, th.ID)
		}
	}
	return out, nil
}

// projectOwners is whom a suggestion about a project is for: the owners the
// nearest project on its chain names, the project's own first, who may read
// alerts and write schedules and own the project now, each a person or a
// role, at most maxOwnersTold. Else it is role:admin, who owns every project
// through projects:govern. false is nobody: a policy with no admin role,
// which is logged once.
func (p *Platform) projectOwners(tenant, project string) ([]string, bool) {
	tree := p.ProjectTree(tenant)
	pol := p.cfg.Policy
	if pol == nil {
		pol = auth.DefaultPolicy()
	}
	acts := func(who string) bool {
		var as auth.Principal
		if role, ok := strings.CutPrefix(who, projects.RolePrefix); ok {
			// The holders of a role, as one who holds that role alone.
			as = auth.Principal{Subject: who, Tenant: tenant, Kind: auth.User, Roles: []auth.Role{auth.Role(role)}}.WithPolicy(pol)
		} else {
			as = p.invitationReader(tenant, who)
		}
		return as.Subject != "" && as.Can(auth.AlertsRead) && as.Can(auth.SchedulesWrite) &&
			tree.Resolve(project, ReaderOf(as)).Role == projects.Owner
	}
	for _, pr := range tree.Chain(project) {
		var out []string
		for _, m := range pr.Members {
			if m.Role == projects.Owner && m.Who != projects.Everyone && !slices.Contains(out, m.Who) && acts(m.Who) {
				out = append(out, m.Who)
			}
		}
		if len(out) > 0 {
			slices.Sort(out)
			return out[:min(len(out), maxOwnersTold)], true
		}
	}
	if !pol.HasRole(auth.Admin) {
		if _, told := p.maintenance.noAdmin.LoadOrStore(tenant, true); !told {
			p.log.Warn("platform: a suggestion for role:admin is not raised: the policy has no admin role", "tenant", tenant, "project", project)
		}
		return nil, false
	}
	return []string{alerts.RolePrefix + string(auth.Admin)}, true
}

// filedProjects are the projects a schedule of the workspace is filed in,
// paused or not, read once for the pass under ctx.
func (p *Platform) filedProjects(ctx context.Context, tenant string) (map[string]bool, error) {
	read := func() (map[string]bool, error) {
		list, err := p.Schedules.List(tenant)
		if err != nil {
			return nil, err
		}
		out := map[string]bool{}
		for _, e := range list {
			if project := e.Context[runs.MetaProject]; project != "" {
				out[project] = true
			}
		}
		return out, nil
	}
	h, _ := ctx.Value(activityKey{}).(*activityOnce)
	if h == nil {
		return read()
	}
	h.filedOnce.Do(func() { h.filed, h.filedErr = read() })
	return h.filed, h.filedErr
}

// ScheduleFiled brings the suggestion of a weekly update for a project up to
// date in the background, after a schedule was filed in it, so an open one
// is done within seconds. It never slows or fails the write.
func (p *Platform) ScheduleFiled(tenant, project string) {
	if project = projects.NameOf(project); project != projects.Root {
		p.maintainSoon(tenant, weeklyUpdates{p}, project)
	}
}
