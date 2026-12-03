package drive

import (
	"context"
	"errors"
	"fmt"

	"github.com/urmzd/humagen/pkg/state"
)

func workingFilesImportedKey(tree Tree) string { return tree.Key() + "#imported" }

func (s *Store) workingFilesImported(ctx context.Context, tenant string, tree Tree) (bool, error) {
	_, err := s.st.Lookup(ctx, nsTrees, tenant, workingFilesImportedKey(tree))
	if errors.Is(err, state.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// ImportWorkingFiles copies the regular files from the root of an old scratch
// directory into a conversation's working tree. An empty source does not claim
// the import, so a process with an existing local copy can still perform it.
// Once a durable writer or importer starts the tree, old copies cannot change
// it, even after Drop removes the files and history. The caller owns access
// checks and must supply a source that is no longer being written.
func (s *Store) ImportWorkingFiles(ctx context.Context, tenant, thread string, source Target) (bool, error) {
	tree := Files(thread)
	if err := tree.Valid(); err != nil {
		return false, err
	}
	if tenant == "" {
		return false, fmt.Errorf("%w: importing working files requires a tenant", ErrInvalid)
	}
	if imported, err := s.workingFilesImported(ctx, tenant, tree); imported || err != nil {
		return false, err
	}
	changes, err := Diff(Installed{Mount: Mount{Tree: tree, Dir: "."}}, source)
	if err != nil || len(changes) == 0 {
		return false, err
	}
	changes, err = s.upload(ctx, tenant, tree, changes)
	if err != nil {
		return false, err
	}
	r, err := s.mutate(ctx, tenant, tree, func(t treeState) (change, error) {
		if t.head.Version != 0 {
			return change{}, nil
		}
		if imported, err := s.workingFilesImported(ctx, tenant, tree); imported || err != nil {
			return change{}, err
		}
		return change{entries: applyChanges(nil, changes), meta: Version{Origin: "scratch import"}, importingFiles: true}, nil
	})
	if err != nil || !r.wrote {
		return false, err
	}
	s.notify(Event{Tenant: tenant, Tree: tree, Version: r.version.N, Origin: r.version.Origin})
	return true, nil
}
