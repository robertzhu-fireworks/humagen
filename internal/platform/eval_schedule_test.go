package platform

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/urmzd/humagen-sdk/agent/agenttest"
	"github.com/urmzd/humagen-sdk/agent/types"
	"github.com/urmzd/humagen-sdk/orchestration/event"
	"github.com/urmzd/humagen-sdk/orchestration/turn"
	"github.com/urmzd/humagen-sdk/orchestration/turn/native"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/evals"
)

func TestScheduledRecordedCasesRunOnceWithinTheirInterval(t *testing.T) {
	engine := turn.Func(func(context.Context, turn.Pinned, turn.Input, func(context.Context, event.Body) error) (turn.Result, error) {
		return turn.Result{Text: "evidence"}, nil
	})
	p, suite, _ := scheduledReplayFixture(t, engine)
	if err := p.Evals.Put("acme", suite, false); err != nil {
		t.Fatal(err)
	}
	if err := p.runDueEvals(t.Context()); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		runs, err := p.Evals.Runs("acme", suite.Name)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 1 && runs[0].Status != evals.Running {
			if runs[0].Passed != 1 || runs[0].Rev != 1 {
				t.Fatalf("scheduled result: %+v", runs)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("scheduled evaluation did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	if err := p.runDueEvals(t.Context()); err != nil {
		t.Fatal(err)
	}
	runs, err := p.Evals.Runs("acme", suite.Name)
	if err != nil || len(runs) != 1 {
		t.Fatalf("schedule duplicated run: %+v %v", runs, err)
	}
}
func TestCandidateToolReplayUsesRecordedResultsWithoutLiveTools(t *testing.T) {
	p, err := New(Config{Workspace: t.TempDir(), AgentOptions: []native.Option{native.WithScript(agenttest.ToolCallResponse("search-1", "search", map[string]any{"q": "original"}), agenttest.TextResponse("evidence"))}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	prefix, err := p.promptLayers("acme", "")
	if err != nil {
		t.Fatal(err)
	}
	spec := wire.AgentSpec{Name: "writer", Provider: "offline", Model: "offline", SystemPrompt: "Use search", Tools: []string{"search"}}
	c := evals.Case{ID: "c", Input: "question", Trace: &evals.Trace{Run: "source", Tools: []evals.ToolResult{{Name: "search", Arguments: []byte(`{"q":"original"}`), Result: "recorded evidence"}}}}
	out, err := p.evaluateCandidate(t.Context(), "acme", spec, prefix)(t.Context(), c)
	if err != nil || out != "evidence" {
		t.Fatalf("isolated replay: %q %v", out, err)
	}
	sourced := spec
	sourced.Sources = []wire.Source{{Name: "private-source"}}
	if _, err = p.evaluateCandidate(t.Context(), "acme", sourced, prefix)(t.Context(), c); err == nil {
		t.Fatal("missing retrieval context passed")
	}
	c.Trace.Tools[0].Arguments = []byte(`{"q":"different"}`)
	if _, err = p.evaluateCandidate(t.Context(), "acme", spec, prefix)(t.Context(), c); err == nil {
		t.Fatal("changed tool arguments passed replay")
	}
}

func TestHostedAndLocalForkExposeSameHistoryAndTools(t *testing.T) {
	fixture := func() *agenttest.ScriptedProvider {
		return &agenttest.ScriptedProvider{Responses: [][]types.Delta{
			agenttest.ToolCallResponse("later", "lookup", map[string]any{"q": "next"}), agenttest.TextResponse("finished"),
		}}
	}
	hosted, local := fixture(), fixture()
	p, err := New(Config{Workspace: t.TempDir(), AgentOptions: []native.Option{native.WithProvider("offline", func(native.Spec) (types.Provider, error) { return hosted, nil })}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	prefix, err := p.promptLayers("acme", "")
	if err != nil {
		t.Fatal(err)
	}
	original := evals.Case{ID: "case", Input: "question", Trace: &evals.Trace{Run: "source", Tools: []evals.ToolResult{
		{Name: "lookup", Arguments: []byte(`{"q":"first"}`), Result: "original"},
		{Name: "lookup", Arguments: []byte(`{"q":"next"}`), Result: "later result"},
	}}}
	branch, err := original.Fork(1, "edited", "")
	if err != nil {
		t.Fatal(err)
	}
	spec := wire.AgentSpec{Name: "writer", Provider: "offline", Model: "offline", Tools: []string{"lookup"}}
	got, err := p.evaluateCandidate(t.Context(), "acme", spec, prefix)(t.Context(), branch)
	if err != nil {
		t.Fatal(err)
	}
	out, err := branch.Run(t.Context(), local, "")
	if err != nil || out.Text != got {
		t.Fatalf("hosted %q, local %q: %v", got, out.Text, err)
	}
	results := func(req agenttest.ScriptedCall) []string {
		var out []string
		for _, m := range req.Messages {
			for _, p := range types.Each[types.ToolResultPart](m) {
				out = append(out, p.Text())
			}
		}
		return out
	}
	h, l := hosted.Requests(), local.Requests()
	if len(h) != 2 || len(l) != 2 {
		t.Fatalf("hosted %d, local %d requests", len(h), len(l))
	}
	if !reflect.DeepEqual(h[0].Tools, l[0].Tools) || !reflect.DeepEqual(results(h[1]), results(l[1])) || !reflect.DeepEqual(results(h[1]), []string{"edited", "later result"}) {
		t.Fatal("tool definitions or forked outcomes differ")
	}
}
