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
	"github.com/urmzd/humagen/pkg/clients"
	"github.com/urmzd/humagen/pkg/runs"
)

// scheduledRun records one ended run a schedule raised.
func (m *maintained) scheduledRun(schedule, agent string, status runs.Status) {
	m.t.Helper()
	m.runs++
	id := fmt.Sprintf("cron-%s-%d", schedule, m.runs)
	tag := wire.NewEvent(wire.Raise{ID: id, Origin: "cron", Tenant: suggesting, Agent: agent, Actor: event.Actor{ID: "cron"}, At: m.clock.now(),
		Context: map[string]string{wire.MetaCronSchedule: schedule}, Text: "Report"})
	if err := m.p.Runs.Record(id, tag, 1); err != nil {
		m.t.Fatal(err)
	}
	if _, ok := m.p.Runs.End(suggesting, id, status, "", "it broke", m.clock.now()); !ok {
		m.t.Fatalf("run %s did not end", id)
	}
	m.clock.add(time.Minute)
}

// A schedule whose last 3 runs failed is told to whoever wrote it, in a
// Normal workspace alert in their alert session, and the alert resolves
// itself once a run of it ends without failing.
func TestASchedulesFailuresInARowAreToldToItsAuthor(t *testing.T) {
	m := maintainedWorkspace(t, Config{}, "scout")
	m.person("00u-ana", "admin")
	sc := cron.Schedule{Name: "nightly", Expression: "0 2 * * *", Agent: "scout", Text: "Report", Tenant: suggesting, Context: map[string]string{"created_by": "00u-ana"}}
	if err := m.p.Schedules.Add(sc, About{}); err != nil {
		t.Fatal(err)
	}
	key := workspaceAlertKey(causeScheduleFailing, "nightly")
	for range 2 {
		m.scheduledRun("nightly", "scout", runs.Failed)
	}
	m.pass()
	if a, open := m.openWith(key); open {
		t.Fatalf("told after 2 failures: %+v", a)
	}
	m.scheduledRun("nightly", "scout", runs.Failed)
	m.pass()
	a, open := m.openWith(key)
	if !open || a.Kind != alerts.Workspace || a.Priority != alerts.Normal || !slices.Equal(a.Who, []string{"00u-ana"}) ||
		a.Title != "Schedule nightly failed 3 times in a row" || a.Action != "/schedules/nightly" || a.Agent != "scout" {
		t.Fatalf("the schedule's alert = %+v (open %v)", a, open)
	}
	m.pass()
	if again := mustRead(m.p.Alerts.Alerts(suggesting)); len(slices.DeleteFunc(again, func(x alerts.Alert) bool { return x.Rule != key })) != 1 {
		t.Fatalf("a second pass raised another: %+v", again)
	}
	m.scheduledRun("nightly", "scout", runs.Completed)
	m.pass()
	if _, open := m.openWith(key); open {
		t.Fatal("the alert stays open after a run that did not fail")
	}
}

// A housekeeping job whose last 3 runs failed is told to admins, and the
// alert resolves itself once the job answers again or nobody is assigned it.
// One an admin resolves while the cause stays returns after a day.
func TestAHousekeepingJobThatKeepsFailingIsToldToAdmins(t *testing.T) {
	m := maintainedWorkspace(t, Config{}, "scout")
	m.person("00u-ana", "admin")
	if err := m.p.SetSettings(t.Context(), suggesting, Settings{MemoryAgent: "scout"}); err != nil {
		t.Fatal(err)
	}
	for range failuresInARow {
		if err := m.p.countHousekeeping(suggesting, HousekeepingMemory, 0, true, false); err != nil {
			t.Fatal(err)
		}
	}
	key := workspaceAlertKey(causeHousekeepingFailing, HousekeepingMemory)
	m.pass()
	a, open := m.openWith(key)
	if !open || !slices.Equal(a.Who, []string{"role:admin"}) || a.Title != "Memory notes keep failing" || a.Action != "/settings/workspace" || a.Priority != alerts.Normal {
		t.Fatalf("the housekeeping alert = %+v (open %v)", a, open)
	}
	// It sits in the admins' alert session, where it counts in the badge.
	if a.Session == "" {
		t.Fatal("the alert has no session to count in the badge")
	}
	if _, err := m.p.AckAlert(suggesting, a.ID, "00u-ana"); err != nil {
		t.Fatal(err)
	}
	m.pass()
	if _, open := m.openWith(key); open {
		t.Fatal("an alert an admin resolved returned at once")
	}
	m.clock.add(25 * time.Hour)
	m.pass()
	if _, open := m.openWith(key); !open {
		t.Fatal("an alert an admin resolved did not return after a day while its cause stayed")
	}
	if err := m.p.countHousekeeping(suggesting, HousekeepingMemory, 0, false, false); err != nil {
		t.Fatal(err)
	}
	m.pass()
	if _, open := m.openWith(key); open {
		t.Fatal("the alert stays open once the job answers")
	}
}

// Automatic review that paused in the last week, and automatic review on
// while the agent that reviews is not installed, are told to admins, and
// each alert resolves itself once its cause is gone.
func TestAutomaticReviewTroubleIsToldToAdmins(t *testing.T) {
	m := maintainedWorkspace(t, Config{}, "scout")
	m.person("00u-ana", "admin")
	on := true
	gh := clients.Client{ID: "gh", Name: "Acme GitHub", Surface: clients.GitHub, Enabled: true, DefaultAgent: BuiltinCodeReviewer, Identity: clients.Identity{Owners: []string{"acme"}},
		GitHub: &clients.GitHubOptions{AutoReview: &clients.AutoReview{Enabled: &on}}}
	gh, err := m.p.Clients.Create(suggesting, gh, clients.DefaultCaps(), m.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	if err := m.p.pullReviews.Put(suggesting, pullReviewKey("gh", "acme/app", 12), PullReview{Paused: true, PausedAt: m.clock.now(), Pushes: AutoReviewPushes}); err != nil {
		t.Fatal(err)
	}
	// One that paused before pauses were dated tells nobody.
	if err := m.p.pullReviews.Put(suggesting, pullReviewKey("gh", "acme/old", 3), PullReview{Paused: true}); err != nil {
		t.Fatal(err)
	}
	m.pass()
	paused, open := m.openWith(workspaceAlertKey(causeReviewPaused, "gh"))
	if !open || !slices.Equal(paused.Who, []string{"role:admin"}) || paused.Title != "Automatic review paused on 1 pull request" ||
		paused.Action != "/settings/apps/github/gh/repositories/acme/app" {
		t.Fatalf("the paused review's alert = %+v (open %v)", paused, open)
	}
	missing, open := m.openWith(workspaceAlertKey(causeReviewMissing, "gh"))
	if !open || missing.Title != "Automatic review is on, but Review is not installed" || missing.Action != "/agent-store/humagen/review" {
		t.Fatalf("the missing reviewer's alert = %+v (open %v)", missing, open)
	}
	if err := m.p.resumeAutoReview(gh, "acme/app", 12, "ana", 7); err != nil {
		t.Fatal(err)
	}
	ana := auth.Principal{Subject: "00u-ana", Tenant: suggesting, Kind: auth.User, Roles: []auth.Role{auth.Admin}}
	if _, err := m.p.InstallPackage(t.Context(), ana, "humagen/review"); err != nil {
		t.Fatal(err)
	}
	m.pass()
	for _, cause := range []string{causeReviewPaused, causeReviewMissing} {
		if a, open := m.openWith(workspaceAlertKey(cause, "gh")); open {
			t.Fatalf("%s stays open once its cause is gone: %+v", cause, a)
		}
	}
}
