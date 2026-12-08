package platform

import (
	"strings"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/event"
	"github.com/urmzd/humagen-sdk/orchestration/runtime"
	"github.com/urmzd/humagen-sdk/orchestration/turn/native"
	"github.com/urmzd/humagen/pkg/auth"
)

func TestGitHubMergeApprovalIsBoundToPersonAndExactDestination(t *testing.T) {
	policy, err := auth.ParsePolicy("merge", `role operator { allow write on runs }
grant operator to subject "ana"`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(Config{Workspace: t.TempDir(), Policy: policy})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	req := runtime.Request{Tenant: "acme", RunID: ownPrivateRun(t, p, "acme", "ana"), Park: true}
	args := map[string]any{"repository": "owner/repo", "pull_request": "7", "base": "main", "head_sha": strings.Repeat("a", 40)}
	merge, err := p.githubMergeRequest(req, args)
	if err != nil {
		t.Fatal(err)
	}
	if approvedExactToolCall(req, "call", ToolGitHubMerge, merge.person, merge.prompt) {
		t.Fatal("a merge was approved before a person answered")
	}
	req.Resume = &native.Parked{
		CallID: "call", Question: event.Question{ID: "approval", Kind: event.QuestionApproval, Prompt: merge.prompt,
			Approvers: []string{"ana"}, Tool: &event.QuestionTool{Name: ToolGitHubMerge, CallID: "call"}},
		Answers: map[string]event.Answer{"call": {QuestionID: "approval", Decision: event.DecisionApprove, By: "ana"}},
	}
	if !approvedExactToolCall(req, "call", ToolGitHubMerge, merge.person, merge.prompt) {
		t.Fatal("the exact approval was refused")
	}
	args["base"] = "production"
	changed, err := p.githubMergeRequest(req, args)
	if err != nil || approvedExactToolCall(req, "call", ToolGitHubMerge, changed.person, changed.prompt) {
		t.Fatalf("the approval survived changing the base: %v", err)
	}
	if approvedExactToolCall(req, "call", ToolGitHubMerge, "ben", merge.prompt) {
		t.Fatal("the approval survived changing the requester")
	}
}
