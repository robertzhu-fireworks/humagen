package drive_test

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/blob"
	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

func TestWorkingActivityUsesPinnedBaseAndPublishesOnlyRecordedAttempt(t *testing.T) {
	statetest.Processes(t, func(t *testing.T, a, b state.Store) {
		ctx := context.Background()
		one, two := openOn(t, a), openOn(t, b)
		tree := drive.Files("room")
		write := func(name, content string) {
			t.Helper()
			if _, err := two.Commit(ctx, "acme", drive.System, tree, drive.CommitInput{
				Base: drive.Head, Changes: []drive.Change{put(name, content)},
			}); err != nil {
				t.Fatal(err)
			}
		}
		write("plan.md", "original")
		activity := drive.WorkingActivity{Tenant: "acme", Thread: "room", Run: "run", Key: "run:agent#1", Attempt: 1}
		first := workingTarget(t)
		if err := one.InstallWorkingActivity(ctx, activity, first); err != nil {
			t.Fatal(err)
		}
		if err := first.WriteFile("work/abandoned.md", []byte("lost attempt")); err != nil {
			t.Fatal(err)
		}
		if err := one.StageWorkingActivity(ctx, activity, first); err != nil {
			t.Fatal(err)
		}
		if _, _, err := two.ReadFile(ctx, "acme", drive.System, tree, 0, "abandoned.md"); !errors.Is(err, drive.ErrNotFound) {
			t.Fatalf("staging made files visible: %v", err)
		}
		if err := two.Drop(ctx, "acme", tree, "retention"); !errors.Is(err, drive.ErrConflict) {
			t.Fatalf("active base allowed retention: %v", err)
		}
		write("plan.md", "concurrent revision")
		activity.Attempt++
		if _, err := two.PublishWorkingActivity(ctx, activity); !errors.Is(err, state.ErrNotFound) {
			t.Fatalf("missing stage was treated as success: %v", err)
		}
		second := workingTarget(t)
		if err := two.InstallWorkingActivity(ctx, activity, second); err != nil {
			t.Fatal(err)
		}
		if data, err := second.ReadFile("work/plan.md"); err != nil || string(data) != "original" {
			t.Fatalf("retry opened %q, %v; expected the pinned base", data, err)
		}
		for name, content := range map[string]string{"work/plan.md": "conflicting change", "work/result.md": "keep this"} {
			if err := second.WriteFile(name, []byte(content)); err != nil {
				t.Fatal(err)
			}
		}
		if err := two.StageWorkingActivity(ctx, activity, second); err != nil {
			t.Fatal(err)
		}
		fresh := openOn(t, a)
		out, err := fresh.PublishWorkingActivity(ctx, activity)
		if err != nil || len(out.Applied) != 1 || out.Applied[0].Path != "result.md" || len(out.Refused) != 1 || out.Refused[0].Change.Path != "plan.md" {
			t.Fatalf("publication = %+v, %v", out, err)
		}
		refused, err := fresh.Content(ctx, "acme", out.Refused[0].Change.Hash)
		if err != nil || string(refused) != "conflicting change" {
			t.Fatalf("conflicting bytes = %q, %v", refused, err)
		}
		if got := read(t, fresh, "acme", drive.System, tree, 0, "plan.md"); got != "concurrent revision" {
			t.Fatalf("plan.md = %q", got)
		}
		if got := read(t, fresh, "acme", drive.System, tree, 0, "result.md"); got != "keep this" {
			t.Fatalf("result.md = %q", got)
		}
		if _, _, err := two.ReadFile(ctx, "acme", drive.System, tree, 0, "abandoned.md"); !errors.Is(err, drive.ErrNotFound) {
			t.Fatalf("the losing attempt became readable: %v", err)
		}
		write("result.md", "post-commit revision")
		if replay, err := two.PublishWorkingActivity(ctx, activity); err != nil || !reflect.DeepEqual(replay, out) {
			t.Fatalf("publication replay = %+v, %v; wanted %+v", replay, err, out)
		}
		if got := read(t, two, "acme", drive.System, tree, 0, "result.md"); got != "post-commit revision" {
			t.Fatalf("publication replay overwrote result.md: %q", got)
		}
	})
}

func workingTarget(t *testing.T) drive.Target {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return drive.RootTarget(root)
}

func TestTerminalRunReleasesAbandonedWorkingFilesForExpiry(t *testing.T) {
	ctx := t.Context()
	now := at
	d, err := drive.Open(state.NewMemory(), blob.NewMemory(), drive.WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	tree := drive.Files("room")
	if _, err := d.Commit(ctx, "acme", drive.System, tree, drive.CommitInput{Base: 0, Changes: []drive.Change{put("file", "old")}}); err != nil {
		t.Fatal(err)
	}
	activity := drive.WorkingActivity{Tenant: "acme", Thread: "room", Run: "stopped", Key: "stopped:agent", Attempt: 1}
	target := workingTarget(t)
	if err := d.InstallWorkingActivity(ctx, activity, target); err != nil {
		t.Fatal(err)
	}
	if err := target.WriteFile("work/rejected", []byte("stopped")); err != nil {
		t.Fatal(err)
	}
	if err := d.StageWorkingActivity(ctx, activity, target); err != nil {
		t.Fatal(err)
	}
	now = now.Add(8 * 24 * time.Hour)
	v, err := d.OpenWorkingFiles(ctx, "acme", "room", now.Add(-7*24*time.Hour))
	if err != nil || len(v.Entries) != 1 || v.Entries[0].Path != "file" {
		t.Fatalf("file disappeared while an attempt needed its base: %+v, %v", v, err)
	}
	if err := d.DiscardWorkingRun(ctx, "acme", "room", "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := d.InstallWorkingActivity(ctx, activity, workingTarget(t)); !errors.Is(err, drive.ErrInvalid) {
		t.Fatalf("terminal run opened another working copy: %v", err)
	}
	now = now.Add(8 * 24 * time.Hour)
	v, err = d.OpenWorkingFiles(ctx, "acme", "room", now.Add(-7*24*time.Hour))
	if err != nil || len(v.Entries) != 0 {
		t.Fatalf("files after expiry = %+v, %v", v, err)
	}
}

type pausedWorkingPublication struct {
	state.Store
	before, resume chan struct{}
	once           sync.Once
}

func (s *pausedWorkingPublication) Write(ctx context.Context, namespace string, ops ...state.Op) error {
	for _, op := range ops {
		if strings.Contains(op.Key, "#published/") && strings.HasPrefix(string(op.Value), `{"version":`) {
			s.once.Do(func() {
				close(s.before)
				<-s.resume
			})
			break
		}
	}
	return s.Store.Write(ctx, namespace, ops...)
}

func TestWorkingActivityCannotPublishAfterTerminalCleanup(t *testing.T) {
	statetest.Processes(t, func(t *testing.T, a, b state.Store) {
		ctx := t.Context()
		paused := &pausedWorkingPublication{Store: a, before: make(chan struct{}), resume: make(chan struct{})}
		one, two := openOn(t, paused), openOn(t, b)
		tree := drive.Files("room")
		activity := drive.WorkingActivity{Tenant: "acme", Thread: "room", Run: "stopped", Key: "stopped:agent", Attempt: 1}
		target := workingTarget(t)
		if err := one.InstallWorkingActivity(ctx, activity, target); err != nil {
			t.Fatal(err)
		}
		if err := target.WriteFile("work/late.md", []byte("must stay unpublished")); err != nil {
			t.Fatal(err)
		}
		if err := one.StageWorkingActivity(ctx, activity, target); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			_, err := one.PublishWorkingActivity(ctx, activity)
			done <- err
		}()
		select {
		case <-paused.before:
		case err := <-done:
			t.Fatalf("publisher did not reach the paused write: %v", err)
		}
		cleanupErr := two.DiscardWorkingRun(ctx, "acme", "room", "stopped")
		close(paused.resume)
		if err := <-done; cleanupErr != nil || !errors.Is(err, drive.ErrInvalid) {
			t.Fatalf("cleanup = %v, stale publication = %v", cleanupErr, err)
		}
		if _, _, err := two.ReadFile(ctx, "acme", drive.System, tree, 0, "late.md"); !errors.Is(err, drive.ErrNotFound) {
			t.Fatalf("a stale publication became readable: %v", err)
		}
	})
}
