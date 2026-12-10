package platform

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/urmzd/humagen-sdk/orchestration/connectors/cron"
	"github.com/urmzd/humagen-sdk/orchestration/event"

	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/alerts"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/spec"
	"github.com/urmzd/humagen/pkg/threads"
)

// project makes a project at the top of the tree, which by owns.
func (m *maintained) project(name, by string) {
	m.t.Helper()
	if _, err := m.p.CreateProject(m.t.Context(), suggesting, projects.Writer{By: by}, ProjectInput{Name: name}); err != nil {
		m.t.Fatal(err)
	}
}

// session records a run person asked for in project: in a session of its
// own, or in thread when it is set. A schedule's run now names schedule.
func (m *maintained) session(project, person, thread string, schedule ...string) runs.Run {
	m.t.Helper()
	m.runs++
	id, origin := fmt.Sprintf("run-%s-%d", person, m.runs), runs.OriginAPI
	meta := map[string]string{runs.MetaProject: project}
	if thread != "" {
		meta[runs.MetaThread] = thread
	}
	if len(schedule) > 0 {
		id, origin = fmt.Sprintf("manual-%s-%d", person, m.runs), runs.OriginManual
		meta[wire.MetaCronSchedule] = schedule[0]
	}
	tag := wire.NewEvent(wire.Raise{ID: id, Origin: origin, Tenant: suggesting, Agent: BuiltinEntry, Actor: event.Actor{ID: person, User: person}, At: m.clock.now(), Context: meta, Text: "SECRET QUESTION"})
	if err := m.p.Runs.Record(id, tag, 1); err != nil {
		m.t.Fatal(err)
	}
	return mustRead(m.p.Runs.Get(suggesting, id))
}

// privately is a private conversation of person's in project.
func (m *maintained) privately(project, person string) string {
	m.t.Helper()
	m.runs++
	th, err := m.p.Threads.Create(suggesting, threads.Thread{ID: fmt.Sprintf("th-%016x", m.runs), Project: project, Channel: "general", Visibility: threads.Private, CreatedBy: person}, m.clock.now())
	if err != nil {
		m.t.Fatal(err)
	}
	return th.ID
}

// scheduleIn files a schedule in project, as a person's POST does.
func (m *maintained) scheduleIn(project, name string) {
	m.t.Helper()
	sc := cron.Schedule{Name: name, Expression: "0 9 * * 1", Agent: BuiltinEntry, Text: "What changed?", Tenant: suggesting, Context: map[string]string{runs.MetaProject: project, "created_by": "ana"}}
	if err := m.p.Schedules.Add(sc, About{CreatedAt: m.clock.now()}); err != nil {
		m.t.Fatal(err)
	}
	m.p.ScheduleFiled(suggesting, project)
	m.p.WaitMaintenance()
}

// A project 2 people had 5 sessions in over 14 days, with no schedule, is
// suggested to its owners: a Low row with no session that names the
// project, counts its sessions and people, and opens its Scheduled sheet. A
// schedule filed in it is done at once, and one removed lets it return. A
// dismissed one stays quiet while the project stays busy.
func TestABusyProjectWithNoScheduleIsSuggestedToItsOwners(t *testing.T) {
	m := maintainedWorkspace(t, Config{})
	m.person("ana", "operator")
	m.person("bob", "operator")
	m.project("Field", "ana")
	key := suggestionKey(spec.SuggestionWeeklyUpdate, "Field")
	for range 3 {
		m.session("Field", "ana", "")
	}
	m.session("Field", "bob", "")
	m.pass()
	if a, open := m.openWith(key); open {
		t.Fatalf("4 sessions are suggested: %+v", a)
	}
	m.session("Field", "bob", "")
	m.pass()
	a, open := m.openWith(key)
	if !open || !slices.Equal(a.Who, []string{"ana"}) || a.Title != "Field has no weekly update" || a.Body != "5 sessions from 2 people in 14 days." ||
		a.Action != "/projects/Field?sheet=scheduled" || a.Priority != alerts.Low || a.Kind != alerts.Suggestion || a.Session != "" || a.Project != "Field" || a.Agent != "" {
		t.Fatalf("the weekly update suggestion = %+v (open %v)", a, open)
	}

	m.scheduleIn("Field", "field-recap")
	if _, open := m.openWith(key); open {
		t.Fatal("the suggestion stays open once a schedule is filed in the project")
	}
	if err := m.p.Schedules.Remove(suggesting, "field-recap"); err != nil {
		t.Fatal(err)
	}
	m.pass()
	again, open := m.openWith(key)
	if !open || again.ID == a.ID {
		t.Fatalf("a busy project whose schedule went is not suggested again: %+v (open %v)", again, open)
	}

	if _, err := m.p.ChangeSuggestion(suggesting, again, "ana", alerts.Resolved, time.Time{}); err != nil {
		t.Fatal(err)
	}
	m.session("Field", "bob", "")
	m.pass()
	if a, open := m.openWith(key); open {
		t.Fatalf("a dismissed weekly update returned: %+v", a)
	}
}

// Only sessions people asked for in the project itself in the last 14 days
// count, and only those every owner may read: one person alone, a private
// conversation, a schedule's run and a session older than 14 days do not.
// The workspace itself and a Personal project are never suggested.
func TestOnlyOpenSessionsPeopleAskedForMakeAProjectBusy(t *testing.T) {
	m := maintainedWorkspace(t, Config{})
	m.person("ana", "operator")
	m.person("bob", "operator")
	m.project("Field", "ana")
	key := suggestionKey(spec.SuggestionWeeklyUpdate, "Field")
	for range 4 {
		m.session("Field", "ana", "")
	}
	m.session("Field", "bob", m.privately("Field", "bob"))
	m.session("Field", "bob", "", "field-recap")
	m.pass()
	if a, open := m.openWith(key); open {
		t.Fatalf("a private conversation or a schedule's run counted: %+v", a)
	}
	m.session("Field", "bob", "")
	m.pass()
	a, open := m.openWith(key)
	if !open || a.Body != "5 sessions from 2 people in 14 days." {
		t.Fatalf("the count holds what an owner may not read: %+v (open %v)", a, open)
	}

	// Two weeks on, those sessions are history: the suggestion is done.
	m.setClock(m.clock.now().Add(weeklyWindow + time.Hour))
	m.pass()
	if _, open := m.openWith(key); open {
		t.Fatal("sessions older than 14 days keep the project busy")
	}

	personal, err := m.p.Projects.EnsurePersonal(suggesting, "bob", m.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"ana", "bob", "ana", "bob", "ana"} {
		m.session("", person, "")
		m.session(personal.Name, person, "")
	}
	m.pass()
	for _, project := range []string{"", personal.Name} {
		if a, open := m.openWith(suggestionKey(spec.SuggestionWeeklyUpdate, project)); open {
			t.Fatalf("project %q is suggested a weekly update: %+v", project, a)
		}
	}
}

// A project whose owners may not act, as a viewer cannot write schedules,
// is suggested to role:admin, who owns every project. A role that owns a
// project and may act is told as a role.
func TestAProjectWithNoOwnerWhoMayActIsSuggestedToAdmins(t *testing.T) {
	m := maintainedWorkspace(t, Config{})
	m.person("vi", "viewer")
	m.person("ana", "operator")
	m.person("bob", "operator")
	m.project("Field", "vi")
	if _, err := m.p.CreateProject(t.Context(), suggesting, projects.Writer{By: "ana"}, ProjectInput{Name: "Ops", Members: []projects.Entry{
		{Who: projects.Everyone, Role: projects.Member}, {Who: projects.RolePrefix + string(auth.Operator), Role: projects.Owner},
	}}); err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"ana", "bob", "ana", "bob", "ana"} {
		m.session("Field", person, "")
		m.session("Ops", person, "")
	}
	m.pass()
	a, open := m.openWith(suggestionKey(spec.SuggestionWeeklyUpdate, "Field"))
	if !open || !slices.Equal(a.Who, []string{alerts.RolePrefix + string(auth.Admin)}) {
		t.Fatalf("the suggestion for a project its owner cannot act on = %+v (open %v)", a, open)
	}
	ops, open := m.openWith(suggestionKey(spec.SuggestionWeeklyUpdate, "Ops"))
	if !open || !slices.Equal(ops.Who, []string{alerts.RolePrefix + string(auth.Operator)}) {
		t.Fatalf("the suggestion for a project a role owns = %+v (open %v)", ops, open)
	}
}
