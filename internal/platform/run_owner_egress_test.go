package platform

import (
	"context"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/event"
	"github.com/urmzd/humagen-sdk/orchestration/isolation"
	"github.com/urmzd/humagen-sdk/orchestration/runtime"

	"github.com/urmzd/humagen/internal/egressscope"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/call"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/threads"
)

func TestOffboardingWithholdsModelAccessFromTheRunTree(t *testing.T) {
	const tenant, project = "acme", "weather"
	shared := state.NewMemory()
	p, err := New(Config{Workspace: t.TempDir(), RequirePrimaryPerson: true, Backends: Backends{Shared: shared}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	owner, err := p.People.SignIn(t.Context(), tenant, "https://primary.example", "synthetic")
	if err != nil {
		t.Fatal(err)
	}
	thread, err := p.Threads.Create(tenant, threads.Thread{ID: "th-0000000000000001", Project: project, CreatedBy: owner, Channel: "weather", Visibility: threads.Private, Participants: participantsNamed(owner)}, p.now())
	if err != nil {
		t.Fatal(err)
	}
	record := func(tag event.Envelope) context.Context {
		t.Helper()
		id := runtime.RunID(tenant, tag.ID)
		if err := p.Runs.Record(id, tag, 1); err != nil {
			t.Fatal(err)
		}
		return isolation.WithRun(t.Context(), isolation.NewRun(nil, isolation.Request{Tenant: tenant, Run: id}, nil))
	}
	root := wire.NewEvent(wire.Raise{ID: "start", Tenant: tenant, Agent: "lead", Origin: runs.OriginAPI, Actor: PersonActor(owner), At: p.now(), Context: map[string]string{runs.MetaThread: thread.ID, runs.MetaProject: project}})
	current := root
	contexts := []context.Context{record(root)}
	for _, mode := range []call.Mode{call.Subagent, call.Delegate, call.Handoff} {
		current, err = call.New(current, call.Request{Key: "child", Agent: "helper", Text: "weather", Mode: mode}, call.State{}, call.Limits{MaxDepth: 4, MaxFanOut: 2}, p.now())
		if err != nil {
			t.Fatal(err)
		}
		contexts = append(contexts, record(current))
	}
	want := egressscope.Scope{Tenant: tenant, Project: project}
	var queries []context.Context
	for _, ctx := range contexts {
		if got := p.ModelEgressScope(ctx); got != want {
			t.Fatalf("active run scope = %+v", got)
		}
		queries = append(queries, egressscope.Query(p.modelQueryContext(ctx), tenant))
	}
	for _, actor := range []event.Actor{{Bot: true, User: owner}, PersonActor("old-login")} {
		tag := wire.NewEvent(wire.Raise{ID: "other-" + actor.User, Tenant: tenant, Agent: "lead", Origin: runs.OriginAPI, Actor: actor, At: p.now(), Context: map[string]string{runs.MetaThread: thread.ID, runs.MetaProject: project}})
		if got := p.ModelEgressScope(record(tag)); got != (egressscope.Scope{}) {
			t.Fatal("unverified root received model scope")
		}
	}
	if err := people.DisableSignIn(t.Context(), shared, tenant, owner); err != nil {
		t.Fatal(err)
	}
	for i, ctx := range contexts {
		if got := p.ModelEgressScope(ctx); got != (egressscope.Scope{}) {
			t.Fatalf("disabled run %d kept chat scope", i)
		}
		if got := egressscope.For(queries[i]); got != (egressscope.Scope{}) {
			t.Fatalf("disabled run %d kept its existing query scope", i)
		}
	}
}
