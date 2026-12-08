package platform_test

import (
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen-sdk/agent/agenttest"
	"github.com/urmzd/humagen-sdk/agent/types"
	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/credref"
	"github.com/urmzd/humagen/pkg/operations"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/spec"
)

func TestA2ASendWaitsForThePersonEvenWhenPolicyAllows(t *testing.T) {
	const tool = "send_a2a"
	const callText = "Confirm rollout timing"
	const endpoint = "https://agent.example.com/a2a"
	var resolutions atomic.Int32
	c := &cast{continues: true,
		says: map[string][][]types.Delta{"dispatcher": {
			agenttest.ToolCallResponse("send", tool, map[string]any{"peer": "partner", "text": callText}),
			say("Call returned."),
		}},
		tools: map[string][]string{"dispatcher": {tool}},
	}
	p := stage(t, c, platform.Config{
		A2APeers: map[string]spec.A2APeer{"partner": {
			Tenant: tenant, Agent: "dispatcher", Project: "Launch", Endpoint: endpoint, Credential: spec.Ref{Ref: "env:A2A_TEST_TOKEN"},
		}},
		A2ACredentials: credref.Resolver{LookupEnv: func(name string) (string, bool) {
			resolutions.Add(1)
			if name != "A2A_TEST_TOKEN" {
				t.Errorf("resolved name %q", name)
			}
			return "", false // Record the execution boundary without network I/O.
		}},
	})
	ctx := t.Context()
	writer := projects.Writer{By: admin.Subject, Govern: true}
	project, err := p.CreateProject(ctx, tenant, writer, platform.ProjectInput{Name: "Launch"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetProjectAgents(ctx, tenant, project.Name, writer, platform.AgentsInput{
		Version: project.Version, Enable: []string{"dispatcher"}, Default: "dispatcher",
	}); err != nil {
		t.Fatal(err)
	}
	scope := operations.Scope{Kind: "workspace"}
	policy, err := p.Operations.Policy(tenant, scope)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.SetActionPolicy(admin, scope, map[operations.Category]operations.Level{operations.ExternalMessages: operations.Allow}, policy.Version); err != nil {
		t.Fatal(err)
	}
	run, err := p.Converse(ctx, tenant, platform.Turn{
		ID: "partner-send", Agent: "dispatcher", Project: project.Name, Text: "Ask the partner", Actor: platform.ActorOf(admin),
	})
	if err != nil {
		t.Fatal(err)
	}
	run = await(t, p, run.ID, runs.Parked)
	if run.Question == nil || run.Question.Tool == nil || run.Question.Tool.Name != tool ||
		!strings.Contains(run.Question.Prompt, endpoint) || !strings.Contains(run.Question.Prompt, callText) || resolutions.Load() != 0 {
		t.Fatalf("unexpected question %v, %d credential reads", run.Question, resolutions.Load())
	}
	if _, err := p.AnswerQuestion(ctx, admin, run.ID, run.Question.ID, platform.QuestionAnswer{Action: platform.ActApprove}); err != nil {
		t.Fatal(err)
	}
	await(t, p, run.ID, runs.Completed)
	if resolutions.Load() != 1 {
		t.Fatalf("expected one approved credential lookup, got %d (model saw %s)", resolutions.Load(), strings.Join(c.requests("dispatcher"), "\n"))
	}
}
