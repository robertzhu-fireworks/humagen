package platform_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/connectors/cron"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/call"
	"github.com/urmzd/humagen/pkg/clients"
	"github.com/urmzd/humagen/pkg/runs"
)

// The approval agent, the skill runner and the housekeeper are platform
// roles: none is handed work. A schedule, a session's handoff, a client's
// default agent and a GitHub rule refuse each, saying which and why, and
// every other agent is taken as before.
func TestAPlatformRoleIsNeverHandedWork(t *testing.T) {
	p := start(t, call.Limits{})
	field(t, p)
	ctx := t.Context()
	root, err := p.StartSession(ctx, admin, platform.SessionInput{Project: "Field", Agent: "lead", Text: "Begin the inspection"})
	if err != nil {
		t.Fatal(err)
	}
	await(t, p, sessionRun(t, root).ID, runs.Completed)
	refused := func(what string, err error, role string) {
		t.Helper()
		if !errors.Is(err, platform.ErrPlatformRole) || !strings.Contains(err.Error(), "@"+role+" ") || !strings.Contains(err.Error(), "takes no other work. Choose another agent.") {
			t.Fatalf("%s naming @%s = %v, want a platform role refused", what, role, err)
		}
	}
	for _, role := range []string{platform.BuiltinApprover, platform.BuiltinSkillRunner, platform.BuiltinHousekeeper} {
		if job, ok := platform.PlatformRole(role); !ok || job == "" {
			t.Fatalf("%s is no platform role: %q", role, job)
		}
		_, err := p.HandOff(ctx, admin, root.ID, role)
		refused("a handoff", err, role)
		err = p.Schedules.Add(cron.Schedule{Name: "nightly-" + role, Expression: "0 2 * * *", Agent: role, Text: "Report", Tenant: tenant}, platform.About{})
		refused("a schedule", err, role)
		_, err = p.CreateClient(ctx, tenant, "ada", platform.ClientInput{Client: clients.Client{ID: "app-" + role, Name: "App", Surface: clients.Slack, DefaultAgent: role}})
		refused("a client's default", err, role)
		_, err = p.CreateClient(ctx, tenant, "ada", platform.ClientInput{Client: clients.Client{ID: "gh-" + role, Name: "GH", Surface: clients.GitHub, DefaultAgent: "lead",
			GitHub: &clients.GitHubOptions{Automations: []clients.GitHubAutomation{{Name: "triage", Repository: "acme/app", Event: "issues", Action: "opened", Agent: role, Instructions: "Triage it."}}}}})
		refused("a GitHub rule", err, role)
	}
	if _, ok := platform.PlatformRole("lead"); ok {
		t.Fatal("a workspace's own agent is a platform role")
	}
	if err := platform.RefusePlatformRole("lead"); err != nil {
		t.Fatalf("a workspace's own agent refused: %v", err)
	}
	// A schedule replaced with a platform role is refused too, and one
	// naming any other agent is kept.
	sc := cron.Schedule{Name: "nightly-lead", Expression: "0 2 * * *", Agent: "lead", Text: "Report", Tenant: tenant}
	if err := p.Schedules.Add(sc, platform.About{}); err != nil {
		t.Fatal(err)
	}
	sc.Agent = platform.BuiltinApprover
	refused("a schedule's edit", p.Schedules.Replace(sc, platform.About{UpdatedBy: "ada"}), platform.BuiltinApprover)
	if kept, _, err := p.Schedules.Get(tenant, sc.Name); err != nil || kept.Agent != "lead" {
		t.Fatalf("the schedule after a refused edit = %+v, %v", kept, err)
	}
	if view, err := p.HandOff(ctx, admin, root.ID, "helper"); err != nil || view.Agent != "helper" {
		t.Fatalf("a handoff to helper = %+v, %v", view, err)
	}
}

// The agents list marks each agent's job: the entry agent coordinates, the
// platform roles are named for their jobs, a store agent is a specialist,
// and an agent the workspace made is its own.
func TestEachAgentIsMarkedWithItsJob(t *testing.T) {
	ctx := t.Context()
	p, err := platform.New(platform.Config{Workspace: t.TempDir(), TestBuiltinProvider: "offline", TestBuiltinModel: "offline"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if err := p.EnsureBuiltins(ctx, tenant); err != nil {
		t.Fatal(err)
	}
	install(t, p, tenant, "humagen/core", "humagen/review")
	if _, err := p.Agents.Create(ctx, tenant, wire.AgentSpec{Name: "biller", Provider: "offline", Model: "offline", SystemPrompt: "Bills."}, "ada"); err != nil {
		t.Fatal(err)
	}
	// A store agent someone changed is still the package's specialist.
	writer, err := p.Agents.Get(ctx, tenant, platform.BuiltinWriter, 0)
	if err != nil {
		t.Fatal(err)
	}
	writer.Spec.SystemPrompt += " Keep it short."
	if _, err := p.Agents.Revise(ctx, tenant, writer.Spec, writer.Rev, "ada"); err != nil {
		t.Fatal(err)
	}
	revs, _, err := p.AgentDirectory(ctx, tenant, wire.Page{Size: 100})
	if err != nil {
		t.Fatal(err)
	}
	jobs := p.AgentJobs(ctx, tenant, revs)
	for name, want := range map[string]string{
		platform.BuiltinEntry:        platform.JobCoordinator,
		platform.BuiltinApprover:     platform.JobApproval,
		platform.BuiltinHousekeeper:  platform.JobHousekeeper,
		platform.BuiltinSkillRunner:  platform.JobSkillRunner,
		platform.BuiltinWriter:       platform.JobSpecialist,
		platform.BuiltinCodeReviewer: platform.JobSpecialist,
		"biller":                     platform.JobCustom,
	} {
		if jobs[name] != want {
			t.Errorf("%s's job = %q, want %q", name, jobs[name], want)
		}
	}
	if len(jobs) != len(revs) {
		t.Fatalf("jobs for %d of %d agents: %v", len(jobs), len(revs), jobs)
	}
}
