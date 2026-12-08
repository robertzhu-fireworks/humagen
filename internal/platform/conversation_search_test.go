package platform

import (
	"strings"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/runtime"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/threads"
)

func TestConversationSearchScopesAndMarksPrivateRecall(t *testing.T) {
	const tenant, person = "acme", "ana"
	policy, err := auth.ParsePolicy("recall", `role viewer { allow read on runs }
grant viewer to subject "ana"`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(Config{Workspace: t.TempDir(), Policy: policy})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	current := ownPrivateRun(t, p, tenant, person)
	add := func(id, text string) {
		t.Helper()
		run, err := p.Runs.Get(tenant, id)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = p.Threads.Post(tenant, run.Thread, threads.Message{By: run.Actor.User, Text: text}, p.now())
		if err != nil {
			t.Fatal(err)
		}
	}
	add(current, "zephyr current question")
	add(ownPrivateRun(t, p, tenant, person), "zephyr accepted decision")
	add(ownPrivateRun(t, p, tenant, "ben"), "zephyr confidential decision")
	search := func(id string) (string, error) {
		tool := p.conversationSearchTool(runtime.Request{Tenant: tenant, RunID: id})
		return tool.Execute(t.Context(), map[string]any{"query": "zephyr"})
	}
	out, err := search(current)
	if err != nil || !strings.Contains(out, "accepted decision") || strings.Contains(out, "confidential decision") || strings.Contains(out, "current question") {
		t.Fatalf("search returned %q, %v", out, err)
	}
	run, err := p.Runs.Get(tenant, current)
	if err != nil || !run.UsesPrivateContext() || !p.threadMarked(tenant, run.Thread) {
		t.Fatalf("recall left no privacy mark: %v", err)
	}
	shared := recordRunIn(t, p, tenant, "lead", person, threads.Thread{
		Visibility: threads.Shared, Participants: participantsNamed(person, "ben"),
	})
	if out, err := search(shared); err == nil || out != "" {
		t.Fatalf("shared conversation received recall: %q, %v", out, err)
	}
	if out, err := search(ownPrivateRun(t, p, tenant, "ben")); err == nil || out != "" {
		t.Fatalf("person without runs:read received recall: %q, %v", out, err)
	}
}
