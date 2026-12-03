package drive

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/urmzd/humagen/pkg/state"
)

// WorkingActivity names a recorded turn segment and the attempt whose files
// it produced. A retry uses the same key and a different attempt.
type WorkingActivity struct {
	Tenant, Thread, Run, Key string
	Attempt                  int
}

// WorkingOutcome is the result of publishing one recorded activity. A
// refused change retains its content hash for an authorized reader.
type WorkingOutcome struct {
	Version    int64           `json:"version"`
	Applied    []Change        `json:"applied,omitempty"`
	Refused    []RefusedChange `json:"refused,omitempty"`
	Checkpoint bool            `json:"checkpoint,omitempty"`
}

type RefusedChange struct {
	Change Change `json:"change"`
	Reason string `json:"reason"`
}

func workingPinPrefix(tree Tree) string { return tree.Key() + "#pin/" }

func (a WorkingActivity) valid() error {
	if a.Tenant == "" || a.Run == "" || a.Key == "" || a.Attempt < 1 {
		return fmt.Errorf("%w: a working activity needs a tenant, run, key and attempt", ErrInvalid)
	}
	return Files(a.Thread).Valid()
}

func (a WorkingActivity) keys() (pin, stage, result string) {
	tree := Files(a.Thread)
	id := hashOf([]byte(a.Run)) + "/" + hashOf([]byte(a.Key))
	return workingPinPrefix(tree) + id, tree.Key() + "#stage/" + id + "/" + strconv.Itoa(a.Attempt), workingOutcomePrefix(a.Thread, a.Run) + hashOf([]byte(a.Key))
}

func closedWorkingRunKey(tree Tree, run string) string {
	return tree.Key() + "#finished/" + hashOf([]byte(run))
}

// InstallWorkingActivity installs the durable base the first attempt pinned.
// It can outlive the version history while an activity can still retry.
func (s *Store) InstallWorkingActivity(ctx context.Context, a WorkingActivity, target Target) error {
	installed, err := s.pinWorkingActivity(ctx, a)
	if err != nil {
		return err
	}
	return s.install(ctx, installed, target, nil)
}

// PinWorkingActivity keeps the starting version before a lazy lease. A turn
// that never requests an instance can stage an empty change set.
func (s *Store) PinWorkingActivity(ctx context.Context, a WorkingActivity) error {
	_, err := s.pinWorkingActivity(ctx, a)
	return err
}

func (s *Store) pinWorkingActivity(ctx context.Context, a WorkingActivity) (Installed, error) {
	if err := a.valid(); err != nil {
		return Installed{}, err
	}
	tree := Files(a.Thread)
	pin, _, published := a.keys()
	closed := closedWorkingRunKey(tree, a.Run)
	var installed Installed
	err := state.Retry(func() error {
		if _, err := s.st.Lookup(ctx, nsTrees, a.Tenant, closed); !errors.Is(err, state.ErrNotFound) {
			if err == nil {
				return fmt.Errorf("%w: the run's working activity ended", ErrInvalid)
			}
			return err
		}
		if err := s.workingRecord(ctx, a.Tenant, pin, &installed); !errors.Is(err, state.ErrNotFound) {
			return err
		}
		if _, err := s.st.Lookup(ctx, nsTrees, a.Tenant, published); !errors.Is(err, state.ErrNotFound) {
			if err == nil {
				return fmt.Errorf("%w: working activity already published", ErrInvalid)
			}
			return err
		}
		h, rev, err := s.head(ctx, a.Tenant, tree)
		if err != nil {
			return err
		}
		v, err := s.version(ctx, a.Tenant, h, h.Version)
		if err != nil {
			return err
		}
		installed = Installed{Tenant: a.Tenant, Mount: Mount{Tree: tree, Dir: tree.Mount()}, Version: v.N, Entries: v.Entries}
		raw, _ := json.Marshal(installed)
		if rev == state.Missing {
			h.Indexed, h.Gen = true, rand.Text()
		}
		h.Touched = s.now().UTC()
		head, _ := json.Marshal(h)
		if err := s.mark(ctx, a.Tenant, tree); err != nil {
			return err
		}
		return s.st.Write(ctx, nsTrees,
			state.Create(a.Tenant, closed, []byte("{}")), state.Delete(a.Tenant, closed),
			state.Create(a.Tenant, published, []byte("{}")), state.Delete(a.Tenant, published),
			state.Create(a.Tenant, pin, raw), state.PutAt(a.Tenant, headKey(tree), head, rev))
	})
	return installed, err
}

// DiscardWorkingRun removes pins and staged changes from a terminal run.
// The caller must check the durable run ledger before calling. Receipts still
// retain the outcome and refused copies of activities that were published.
func (s *Store) DiscardWorkingRun(ctx context.Context, tenant, thread, run string) error {
	tree := Files(thread)
	if err := tree.Valid(); err != nil {
		return err
	}
	if tenant == "" || run == "" {
		return fmt.Errorf("%w: discarding working files needs a tenant and run", ErrInvalid)
	}
	if err := s.st.Write(ctx, nsTrees, state.Put(tenant, closedWorkingRunKey(tree, run), []byte("true"))); err != nil {
		return err
	}
	id := hashOf([]byte(run)) + "/"
	for _, prefix := range []string{workingPinPrefix(tree) + id, tree.Key() + "#stage/" + id, tree.Key() + "#checkpoint/" + id} {
		for {
			records, next, err := s.st.List(ctx, nsTrees, tenant, state.Query{Prefix: prefix, Limit: MaxPage})
			if err != nil {
				return err
			}
			ops := make([]state.Op, 0, len(records))
			for _, rec := range records {
				ops = append(ops, state.Delete(tenant, rec.Key))
			}
			if len(ops) > 0 {
				if err := s.st.Write(ctx, nsTrees, ops...); err != nil {
					return err
				}
			}
			if next == "" {
				break
			}
		}
	}
	return nil
}

// StageWorkingActivity captures a successful attempt's changes while its
// working copy is still available. Stage errors must fail the model activity
// before it records an outcome. An empty change set is still staged.
func (s *Store) StageWorkingActivity(ctx context.Context, a WorkingActivity, target Target) error {
	_, stage, _ := a.keys()
	return s.saveWorkingSnapshot(ctx, a, stage, target, false)
}

// StageRecoveredWorkingActivity captures the final copy after the attempt
// resumed from durable files in a replacement instance.
func (s *Store) StageRecoveredWorkingActivity(ctx context.Context, a WorkingActivity, target Target) error {
	_, stage, _ := a.keys()
	return s.saveWorkingSnapshot(ctx, a, stage, target, true)
}

// StageUnchangedWorkingActivity records that the turn never requested a
// working directory. An existing pin is still required.
func (s *Store) StageUnchangedWorkingActivity(ctx context.Context, a WorkingActivity) error {
	_, stage, _ := a.keys()
	return s.saveWorkingSnapshot(ctx, a, stage, nil, false)
}

func (s *Store) saveWorkingSnapshot(ctx context.Context, a WorkingActivity, key string, target Target, recovered bool) error {
	if err := a.valid(); err != nil {
		return err
	}
	pin, _, _ := a.keys()
	rec, err := s.st.Lookup(ctx, nsTrees, a.Tenant, pin)
	if err != nil {
		return err
	}
	var installed Installed
	if err := json.Unmarshal(rec.Value, &installed); err != nil {
		return err
	}
	var changes []Change
	if target != nil {
		changes, err = Diff(installed, target)
		if err != nil {
			return err
		}
	}
	if len(changes) > 0 {
		changes, err = s.upload(ctx, a.Tenant, installed.Mount.Tree, changes)
		if err != nil {
			return err
		}
	}
	raw, _ := json.Marshal(changes)
	if recovered {
		raw, err = json.Marshal(stagedCheckpoint{Changes: raw})
		if err != nil {
			return err
		}
	}
	return state.Retry(func() error {
		latest, err := s.st.Lookup(ctx, nsTrees, a.Tenant, pin)
		if err != nil {
			return err
		}
		return s.st.Write(ctx, nsTrees, state.PutAt(a.Tenant, pin, latest.Value, latest.Version), state.Put(a.Tenant, key, raw))
	})
}

// PublishWorkingActivity publishes only the attempt named in a recorded
// runtime outcome. The manifest and its receipt commit together; replay
// returns the same receipt even if the file head has since moved.
func (s *Store) PublishWorkingActivity(ctx context.Context, a WorkingActivity) (WorkingOutcome, error) {
	if err := a.valid(); err != nil {
		return WorkingOutcome{}, err
	}
	tree := Files(a.Thread)
	pin, stage, published := a.keys()
	closed := closedWorkingRunKey(tree, a.Run)
	var out WorkingOutcome
	mutated, err := s.mutate(ctx, a.Tenant, tree, func(t treeState) (change, error) {
		if err := s.workingRecord(ctx, a.Tenant, published, &out); !errors.Is(err, state.ErrNotFound) {
			return change{}, err
		}
		if _, err := s.st.Lookup(ctx, nsTrees, a.Tenant, closed); !errors.Is(err, state.ErrNotFound) {
			if err == nil {
				return change{}, fmt.Errorf("%w: the run's working activity ended", ErrInvalid)
			}
			return change{}, err
		}
		base, err := s.st.Lookup(ctx, nsTrees, a.Tenant, pin)
		if err != nil {
			return change{}, fmt.Errorf("drive: missing working activity base: %w", err)
		}
		var installed Installed
		if err := json.Unmarshal(base.Value, &installed); err != nil {
			return change{}, err
		}
		staged, err := s.st.Lookup(ctx, nsTrees, a.Tenant, stage)
		if err != nil {
			return change{}, fmt.Errorf("drive: missing staged working files: %w", err)
		}
		changes, fromCheckpoint, err := decodeStagedChanges(staged.Value)
		if err != nil {
			return change{}, err
		}
		entries, applied, refused := rebaseWorkingFiles(tree, installed.Entries, t.cur, changes)
		out = WorkingOutcome{Applied: applied, Refused: refused, Checkpoint: fromCheckpoint}
		return change{entries: entries, meta: Version{Origin: "working files"}, workingOps: func(v Version) []state.Op {
			out.Version = v.N
			raw, _ := json.Marshal(out)
			return []state.Op{
				state.Create(a.Tenant, closed, []byte("{}")), state.Delete(a.Tenant, closed),
				state.Create(a.Tenant, published, raw), state.DeleteAt(a.Tenant, stage, staged.Version), state.DeleteAt(a.Tenant, pin, base.Version),
				state.Delete(a.Tenant, a.checkpointKey()),
			}
		}}, nil
	})
	if err != nil {
		return WorkingOutcome{}, err
	}
	if mutated.wrote {
		s.notify(Event{Tenant: a.Tenant, Tree: tree, Version: mutated.version.N, Origin: "working files"})
	}
	return out, nil
}

func (s *Store) workingRecord(ctx context.Context, tenant, key string, out any) error {
	raw, err := s.st.Get(ctx, nsTrees, tenant, key)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func rebaseWorkingFiles(tree Tree, base []Entry, current Version, changes []Change) ([]Entry, []Change, []RefusedChange) {
	var applicable []Change
	var refused []RefusedChange
	for _, c := range changes {
		was, _ := (Version{Entries: base}).Lookup(c.Path)
		now, _ := current.Lookup(c.Path)
		if was != now {
			refused = append(refused, RefusedChange{Change: c, Reason: "the file changed after the run opened it"})
			continue
		}
		applicable = append(applicable, c)
	}
	entries := applyChanges(current.Entries, applicable)
	if validateManifest(tree, entries) == nil {
		return entries, applicable, refused
	}
	// Rebase disjoint changes even if unrelated concurrent writes made a
	// path or the full manifest exceed its bounds. Deletions free capacity.
	entries = current.Entries
	slices.SortStableFunc(applicable, func(a, b Change) int {
		if a.Delete == b.Delete {
			return 0
		}
		if a.Delete {
			return -1
		}
		return 1
	})
	var applied []Change
	for _, c := range applicable {
		next := applyChanges(entries, []Change{c})
		if err := validateManifest(tree, next); err != nil {
			refused = append(refused, RefusedChange{Change: c, Reason: err.Error()})
			continue
		}
		entries = next
		applied = append(applied, c)
	}
	return entries, applied, refused
}
