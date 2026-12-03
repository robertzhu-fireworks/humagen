package drive

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/urmzd/humagen/pkg/state"
)

// WorkingRevision identifies the content and executable mode of a working
// file. An empty hash is the revision of a path with no file.
type WorkingRevision struct {
	Hash       string `json:"hash"`
	Executable bool   `json:"executable"`
}

// WorkingRevision returns the content and mode of the entry.
func (e Entry) WorkingRevision() WorkingRevision {
	return WorkingRevision{Hash: e.Hash, Executable: e.Executable}
}

// WorkingRestore names one earlier version and the file revisions the caller
// read. Checking both in the head update prevents a concurrent edit or a
// dropped and recreated history from restoring different content.
type WorkingRestore struct {
	Path    string          `json:"path"`
	Version int64           `json:"version"`
	Source  WorkingRevision `json:"source"`
	Current WorkingRevision `json:"current"`
	// Publication is read by the host before authorizing this restore.
	Publication int64 `json:"-"`
}

func (r WorkingRevision) hasHash() bool {
	if len(r.Hash) != 64 {
		return false
	}
	_, err := hex.DecodeString(r.Hash)
	return err == nil
}

// RestoreWorkingFile creates a version with the one saved path restored.
func (s *Store) RestoreWorkingFile(ctx context.Context, tenant string, who Actor, thread string, in WorkingRestore, by string, at time.Time) (Version, error) {
	tree := Files(thread)
	if err := s.check(who, tree, func(g Grant) bool { return g.Write }); err != nil {
		return Version{}, err
	}
	file, err := tree.cleanFilePath(in.Path)
	if err != nil || in.Version <= 0 || !in.Source.hasHash() || (in.Current.Hash != "" && !in.Current.hasHash()) {
		return Version{}, fmt.Errorf("%w: provide a path, a source version and its revisions", ErrInvalid)
	}
	r, err := s.mutate(ctx, tenant, tree, func(t treeState) (change, error) {
		fence, err := s.workingRestoreFence(ctx, tenant, tree, in.Publication)
		if err != nil {
			return change{}, err
		}
		current, _ := t.cur.Lookup(file)
		if current.WorkingRevision() != in.Current {
			return change{}, fmt.Errorf("%w: %s changed", ErrConflict, file)
		}
		if in.Version < t.head.Oldest || in.Version > t.head.Version {
			return change{}, fmt.Errorf("%w: version %d of %s", ErrNotFound, in.Version, file)
		}
		old, err := s.version(ctx, tenant, t.head, in.Version)
		if err != nil {
			return change{}, err
		}
		source, ok := old.Lookup(file)
		if !ok || source.WorkingRevision() != in.Source {
			return change{}, fmt.Errorf("%w: the source version of %s changed", ErrConflict, file)
		}
		entries := applyChanges(t.cur.Entries, []Change{{Path: file, Hash: source.Hash, Size: source.Size, Executable: source.Executable}})
		return change{
			entries: entries, restored: in.Version,
			meta:       Version{By: by, At: at, Message: fmt.Sprintf("restore %s from version %d", file, in.Version), Origin: "restore"},
			workingOps: func(Version) []state.Op { return fence },
		}, nil
	})
	if err != nil {
		return Version{}, err
	}
	if r.wrote {
		s.notify(Event{Tenant: tenant, Tree: tree, Version: r.version.N, Origin: "restore"})
	}
	return r.version, nil
}

// workingRestoreFence checks that no publisher is active and makes that
// check part of the same state write as the restored manifest.
func (s *Store) workingRestoreFence(ctx context.Context, tenant string, tree Tree, version int64) ([]state.Op, error) {
	key := workingPublicationKey(tree)
	rec, err := s.st.Lookup(ctx, nsTrees, tenant, key)
	if errors.Is(err, state.ErrNotFound) {
		if version != 0 {
			return nil, fmt.Errorf("%w: the conversation audience changed", ErrConflict)
		}
		return []state.Op{state.Create(tenant, key, []byte("[]")), state.Delete(tenant, key)}, nil
	}
	if err != nil {
		return nil, err
	}
	if rec.Version != version {
		return nil, fmt.Errorf("%w: the conversation audience changed", ErrConflict)
	}
	var active []workingPublisher
	if err := json.Unmarshal(rec.Value, &active); err != nil {
		return nil, err
	}
	if len(active) > 0 {
		return nil, fmt.Errorf("%w: conversation publication is in progress", ErrConflict)
	}
	return []state.Op{state.PutAt(tenant, key, rec.Value, rec.Version)}, nil
}
