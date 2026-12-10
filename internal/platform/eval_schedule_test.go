package platform

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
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

// TestHostedForkReplaysAsTheLocalCaseRuns drives a fork through the path the
// platform takes when a deployment runs turns on a host runtime, and through
// Case.Run, the path the CLI's trace run takes. The host runtime brings its
// own models and tools, so a fork must never reach it: only the isolated
// replay gives the model the recorded prefix, which ends at the edit. The
// recorded tools look the same on both paths; the hosted path also offers the
// agent's other granted tools, and a call to one fails closed.
func TestHostedForkReplaysAsTheLocalCaseRuns(t *testing.T) {
	fixture := func() *agenttest.ScriptedProvider {
		return &agenttest.ScriptedProvider{Responses: [][]types.Delta{agenttest.TextResponse("finished")}}
	}
	hosted, local := fixture(), fixture()
	var live atomic.Int32
	host := turn.Func(func(context.Context, turn.Pinned, turn.Input, func(context.Context, event.Body) error) (turn.Result, error) {
		live.Add(1)
		return turn.Result{Text: "answered with live tools"}, nil
	})
	p, err := New(Config{Workspace: t.TempDir(), Runtime: host, AgentOptions: []native.Option{native.WithProvider("offline", func(native.Spec) (types.Provider, error) { return hosted, nil })}})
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
		{Name: "search", Arguments: []byte(`{"q":"next"}`), Result: "later result"},
	}}}
	branch, err := original.Fork(1, "edited", "")
	if err != nil {
		t.Fatal(err)
	}
	// The agent grants its tools in its own order, not the trace's.
	spec := wire.AgentSpec{Name: "writer", Provider: "offline", Model: "offline", SystemPrompt: "Answer from the tools", Tools: []string{"search", "lookup"}}
	got, err := p.evaluateCandidate(t.Context(), "acme", spec, prefix)(t.Context(), branch)
	if err != nil {
		t.Fatal(err)
	}
	if n := live.Load(); n != 0 {
		t.Fatalf("a fork ran %d turns on the host runtime", n)
	}
	out, err := branch.Run(t.Context(), local, prefix.System(spec.SystemPrompt))
	if err != nil || out.Text != got || got != "finished" {
		t.Fatalf("hosted %q, local %q: %v", got, out.Text, err)
	}
	h, l := hosted.Requests(), local.Requests()
	if len(h) != 1 || len(l) != 1 {
		t.Fatalf("hosted %d, local %d requests", len(h), len(l))
	}
	byName := func(defs []types.ToolDef) []types.ToolDef {
		defs = slices.Clone(defs)
		slices.SortFunc(defs, func(a, b types.ToolDef) int { return strings.Compare(a.Name, b.Name) })
		return defs
	}
	results := func(req agenttest.ScriptedCall) []string {
		var out []string
		for _, m := range req.Messages {
			for _, part := range types.Each[types.ToolResultPart](m) {
				out = append(out, part.Text())
			}
		}
		return out
	}
	for i := range h {
		if !reflect.DeepEqual(h[i].Messages, l[i].Messages) {
			t.Fatalf("request %d messages: hosted %+v, local %+v", i, h[i].Messages, l[i].Messages)
		}
		hostedTools, localTools := byName(h[i].Tools), byName(l[i].Tools)
		var shared, extra []types.ToolDef
		for _, def := range hostedTools {
			if slices.ContainsFunc(localTools, func(d types.ToolDef) bool { return d.Name == def.Name }) {
				shared = append(shared, def)
			} else {
				extra = append(extra, def)
			}
		}
		if len(localTools) == 0 || !reflect.DeepEqual(shared, localTools) {
			t.Fatalf("request %d recorded tools: hosted %+v, local %+v", i, hostedTools, localTools)
		}
		if len(extra) != 1 || extra[0].Name != "search" {
			t.Fatalf("request %d: hosted offers %+v besides the recorded tools, want the granted search", i, extra)
		}
	}
	// The fork discards the call after the edit, so the model sees only the edit.
	if !reflect.DeepEqual(results(h[0]), []string{"edited"}) {
		t.Fatalf("forked outcomes: %q", results(h[0]))
	}
}
