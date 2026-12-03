package platform_test

import (
	"sync"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/state"
)

// Every console page reads the agents list as it opens. The built-in agents
// are made sure of once a BuiltinsRecheck, not on each read, and at once
// after a write to the workspace's agents through this process.
func TestReadingTheAgentsChecksTheBuiltinsOnceUntilAnAgentChanges(t *testing.T) {
	ctx := t.Context()
	var mu sync.Mutex
	clock := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	now := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return clock
	}
	later := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(d)
	}
	defs, err := wire.OpenAgents(state.NewMemory(), "offline")
	if err != nil {
		t.Fatal(err)
	}
	p, err := platform.New(platform.Config{Workspace: t.TempDir(), Now: now, TestBuiltinProvider: "offline", TestBuiltinModel: "offline", Backends: platform.Backends{Agents: defs}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	const tenant = "acme"
	read := func() {
		t.Helper()
		if err := p.EnsureBuiltinsOnRead(ctx, tenant); err != nil {
			t.Fatal(err)
		}
	}
	has := func(name string) bool {
		_, err := p.Catalog().Get(ctx, tenant, name, 0)
		return err == nil
	}
	// Another process retires the approval agent: the write does not pass
	// through this process's store, as one in a replica would not.
	elsewhere := func() {
		t.Helper()
		if err := defs.Source().Retire(ctx, tenant, platform.BuiltinApprover, "replica"); err != nil {
			t.Fatal(err)
		}
	}

	// The first read writes the built-ins, so the next checks again and is trusted.
	read()
	read()
	if !has(platform.BuiltinApprover) {
		t.Fatal("the first read did not install the approval agent")
	}

	// Reads within BuiltinsRecheck do not check: the agent retired elsewhere stays gone.
	elsewhere()
	for range 5 {
		later(platform.BuiltinsRecheck / 10)
		read()
	}
	if has(platform.BuiltinApprover) {
		t.Fatal("a read within the interval checked the built-ins again")
	}

	// Once the interval has passed, a read checks and puts it back.
	later(platform.BuiltinsRecheck)
	read()
	if !has(platform.BuiltinApprover) {
		t.Fatal("a read after the interval did not put the approval agent back")
	}

	// A deletion through this process is seen by the very next read.
	read()
	approver, err := p.Catalog().Get(ctx, tenant, platform.BuiltinApprover, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Agents.Delete(ctx, tenant, platform.BuiltinApprover, approver.Rev); err != nil {
		t.Fatal(err)
	}
	if has(platform.BuiltinApprover) {
		t.Fatal("the deletion did not take")
	}
	read()
	if !has(platform.BuiltinApprover) {
		t.Fatal("the read after a deletion did not put the built-in back")
	}

	// Another workspace is checked on its own: its first read installs its built-ins.
	if err := p.EnsureBuiltinsOnRead(ctx, "other"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Catalog().Get(ctx, "other", platform.BuiltinApprover, 0); err != nil {
		t.Fatalf("another workspace was trusted on this one's check: %v", err)
	}
}
