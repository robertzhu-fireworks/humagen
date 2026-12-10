package platform

import (
	"context"
	"github.com/urmzd/humagen-sdk/orchestration/runtime"
	"github.com/urmzd/humagen-sdk/orchestration/turn/native"
	"github.com/urmzd/humagen/pkg/accounts"
	"github.com/urmzd/humagen/pkg/clients"
	"github.com/urmzd/humagen/pkg/integrations/github"
	"github.com/urmzd/humagen/pkg/threads"
	"strings"
	"testing"
	"time"
)

type personalPullFixture struct {
	*github.Fake
	calls int
}

func (f *personalPullFixture) PersonalPulls(_ context.Context, r github.Ref, id int64, _ time.Time, ci bool, page int) (github.PersonalPulls, bool, error) {
	f.calls++
	if id != 42 || !ci || page != 1 {
		return github.PersonalPulls{}, false, nil
	}
	return github.PersonalPulls{Open: []github.PersonalPull{{Repository: r.Owner + "/" + r.Repo, Number: 7, Title: "linked reader only"}}}, true, nil
}
func TestPersonalPullsFromLinkedSlackDM(t *testing.T) {
	const tenant = "acme"
	p := registryPlatform(t)
	t.Cleanup(func() { _ = p.Close() })
	for _, c := range []clients.Client{
		{ID: "slack", Name: "Slack", Surface: clients.Slack, Enabled: true, Identity: clients.Identity{Team: "T01"}},
		{ID: "github", Name: "GitHub", Surface: clients.GitHub, Enabled: true, DefaultAgent: BuiltinEntry, Identity: clients.Identity{Owners: []string{"acme"}}, GitHub: &clients.GitHubOptions{ReadRepositories: []string{"acme/one", "acme/two"}}, Capabilities: &clients.Capabilities{Events: []string{}, Actions: []string{"github_read_context", "github_workflow_status"}}},
	} {
		current, err := p.Clients.Create(tenant, c, clients.DefaultCaps(), p.now())
		if err != nil {
			t.Fatal(err)
		}
		if c.Surface == clients.GitHub {
			p.surfaces[github.Name].seats = []*seat{{client: current, commenter: &personalPullFixture{Fake: github.NewFake()}}}
		}
	}
	if _, err := p.Accounts.Link(tenant, accounts.Account{Surface: accounts.GitHub, ID: "42", Login: "ana", Subject: "ana"}); err != nil {
		t.Fatal(err)
	}
	for _, channel := range []string{"D01", "C01"} {
		th := threads.Thread{Visibility: threads.Private, Participants: participantsNamed("ana"), Surface: &threads.Surface{Client: "slack", Channel: channel, TS: "1700000000.000100"}}
		req := runtime.Request{Tenant: tenant, RunID: recordRunIn(t, p, tenant, BuiltinEntry, "ana", th), Definition: native.Revision{Spec: native.Spec{Name: BuiltinEntry}}}
		decl, ok := p.runTool(ToolGitHubPersonalPulls)
		if !ok || !decl.ActsForPerson {
			t.Fatal("personal PR reads must use the person-scoped operation gate")
		}
		got, err := p.operationTool(req, p.githubPersonalPullsTool(req), decl).Execute(t.Context(), map[string]any{})
		if channel == "C01" {
			if err == nil || got != "" {
				t.Fatal("shared message returned personal activity")
			}
			continue
		}
		if err != nil || !strings.Contains(got, "acme/one") || !strings.Contains(got, "acme/two") {
			t.Fatalf("DM: %q %v", got, err)
		}
		run, err := p.Runs.Get(tenant, req.RunID)
		if err != nil || !run.UsesPrivateContext() || !p.threadMarked(tenant, run.Thread) {
			t.Fatalf("returned personal GitHub content without durable private context: %v", err)
		}
	}
}
