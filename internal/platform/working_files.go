package platform

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/saige/flow/event"
	"github.com/urmzd/saige/flow/runtime"
	"github.com/urmzd/saige/flow/turn"
)

func (p *Platform) sharedWorkingFiles() bool {
	return p.cfg.Backends.Shared != nil && !p.cfg.Sandbox.Isolated()
}

func (p *Platform) importScratch(ctx context.Context, tenant, thread string) error {
	p.workspaceMu.Lock()
	defer p.workspaceMu.Unlock()
	root, err := os.OpenRoot(p.sandboxDir(tenant, thread))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	_, err = p.Drive.ImportWorkingFiles(ctx, tenant, thread, drive.RootTarget(root))
	return err
}

type workingRunKey struct {
	tenant, run string
	attempt     int
}

type workingRunArea struct {
	root *os.Root
	mu   sync.Mutex
}

func (a *workingRunArea) files() (fileArea, error) {
	a.mu.Lock()
	root, err := a.root.OpenRoot("work")
	if err != nil {
		a.mu.Unlock()
		return nil, err
	}
	return lockedWorkspaceArea{fileArea: rootArea{root}, unlock: a.mu.Unlock}, nil
}

func (p *Platform) workingActivity(ref runtime.TurnActivity) (drive.WorkingActivity, error) {
	r, err := p.runRecordOf(ref.Tenant, ref.RunID)
	if err != nil {
		return drive.WorkingActivity{}, err
	}
	thread := r.Thread
	if thread == "" {
		thread = r.ID
	}
	return drive.WorkingActivity{Tenant: ref.Tenant, Thread: thread, Key: ref.Key, Attempt: ref.Attempt}, nil
}

func (p *Platform) withWorkingFiles(inner turn.Runtime) turn.Runtime {
	return turn.Func(func(ctx context.Context, def turn.Pinned, in turn.Input, emit func(context.Context, event.Body) error) (turn.Result, error) {
		ref, ok := runtime.ActivityFrom(ctx)
		if !ok {
			return inner.Turn(ctx, def, in, emit)
		}
		activity, err := p.workingActivity(ref)
		if err != nil {
			return turn.Result{}, fmt.Errorf("workspace files: find the run's conversation: %w", err)
		}
		if err := p.importScratch(ctx, ref.Tenant, activity.Thread); err != nil {
			return turn.Result{}, fmt.Errorf("workspace files: import scratch: %w", err)
		}
		attempts := filepath.Join(p.dir, "working-attempts")
		if err := os.MkdirAll(attempts, 0o700); err != nil {
			return turn.Result{}, err
		}
		dir, err := os.MkdirTemp(attempts, "turn-")
		if err != nil {
			return turn.Result{}, err
		}
		defer os.RemoveAll(dir)
		root, err := os.OpenRoot(dir)
		if err != nil {
			return turn.Result{}, err
		}
		area := &workingRunArea{root: root}
		defer func() {
			area.mu.Lock()
			defer area.mu.Unlock()
			_ = root.Close()
		}()
		if err := root.Mkdir("work", 0o700); err != nil {
			return turn.Result{}, err
		}
		target := drive.RootTarget(root)
		if err := p.Drive.InstallWorkingActivity(ctx, activity, target); err != nil {
			return turn.Result{}, fmt.Errorf("workspace files: install the pinned base: %w", err)
		}
		key := workingRunKey{ref.Tenant, ref.RunID, ref.Attempt}
		if _, loaded := p.workingRuns.LoadOrStore(key, area); loaded {
			return turn.Result{}, fmt.Errorf("workspace files: attempt %d is already open", ref.Attempt)
		}
		defer p.workingRuns.Delete(key)
		result, err := inner.Turn(ctx, def, in, emit)
		if err != nil || result.Stopped != nil {
			return result, err
		}
		area.mu.Lock()
		defer area.mu.Unlock()
		if err := p.Drive.StageWorkingActivity(ctx, activity, target); err != nil {
			return result, fmt.Errorf("workspace files: stage the completed attempt: %w", err)
		}
		return result, nil
	})
}

func (p *Platform) publishWorkingActivity(ctx context.Context, ref runtime.TurnActivity) error {
	activity, err := p.workingActivity(ref)
	if err != nil {
		return err
	}
	out, err := p.Drive.PublishWorkingActivity(ctx, activity)
	if err != nil {
		return err
	}
	files := make([]runs.SandboxFile, 0, len(out.Applied))
	for _, c := range out.Applied {
		files = append(files, runs.SandboxFile{Path: c.Path, Revision: c.Hash, Size: c.Size, Removed: c.Delete})
	}
	conflicts := make([]string, 0, len(out.Refused))
	for _, r := range out.Refused {
		conflicts = append(conflicts, fmt.Sprintf("%s: %s", r.Change.Path, r.Reason))
	}
	return p.Runs.RecordSandbox(ref.Tenant, ref.RunID, false, files, conflicts)
}

type workingTreeArea struct {
	store  *drive.Store
	tenant string
	head   drive.Version
}

func (p *Platform) workingTreeArea(ctx context.Context, tenant, thread string) (workingTreeArea, error) {
	if err := p.importScratch(ctx, tenant, thread); err != nil {
		return workingTreeArea{}, err
	}
	head, err := p.Drive.Head(ctx, tenant, drive.System, drive.Files(thread))
	return workingTreeArea{store: p.Drive, tenant: tenant, head: head}, err
}

func (a workingTreeArea) close() error { return nil }

func (a workingTreeArea) list(context.Context) ([]sandboxFile, error) {
	out := make([]sandboxFile, 0, len(a.head.Entries))
	for _, e := range a.head.Entries {
		out = append(out, sandboxFile{Path: e.Path, Size: e.Size})
	}
	return out, nil
}

func (a workingTreeArea) read(ctx context.Context, name string) ([]byte, error) {
	e, ok := a.head.Lookup(name)
	if !ok {
		return nil, fmt.Errorf("%w: there is no file at %q", ErrSandbox, name)
	}
	return a.store.Content(ctx, a.tenant, e.Hash)
}

func (a workingTreeArea) write(ctx context.Context, name, content string) error {
	e, _ := a.head.Lookup(name)
	return a.commit(ctx, drive.Change{Path: name, Data: []byte(content), Executable: e.Executable})
}

func (a workingTreeArea) remove(ctx context.Context, name string) error {
	return a.commit(ctx, drive.Change{Path: name, Delete: true})
}

func (a workingTreeArea) commit(ctx context.Context, change drive.Change) error {
	_, err := a.store.Commit(ctx, a.tenant, drive.System, a.head.Tree, drive.CommitInput{Base: a.head.N, Changes: []drive.Change{change}, Origin: "working files"})
	switch {
	case errors.Is(err, drive.ErrConflict):
		return fmt.Errorf("%w: %v", ErrWorkspaceConflict, err)
	case errors.Is(err, drive.ErrInvalid), errors.Is(err, drive.ErrTooLarge):
		return fmt.Errorf("%w: %v", ErrSandbox, err)
	default:
		return err
	}
}
