package drive

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/urmzd/humagen/pkg/state"
)

func workingPublicationKey(tree Tree) string { return tree.Key() + "#publication" }

const workingPublicationTimeout = 5 * time.Minute

type workingPublisher struct {
	ID            string    `json:"id"`
	ThreadVersion int       `json:"thread_version"`
	StartedAt     time.Time `json:"started_at"`
}

// WorkingPublicationVersion is the durable audience change fence. A restore
// reads it before checking its caller's access to the conversation.
func (s *Store) WorkingPublicationVersion(ctx context.Context, tenant, thread string) (int64, error) {
	tree := Files(thread)
	if err := tree.Valid(); err != nil {
		return 0, err
	}
	rec, err := s.st.Lookup(ctx, nsTrees, tenant, workingPublicationKey(tree))
	if errors.Is(err, state.ErrNotFound) {
		return 0, nil
	}
	return rec.Version, err
}

// BeginWorkingPublication prevents a stale restore from putting retired bytes
// into the current head after its owner has reviewed the publication preview.
// A second publisher holds its own fence. Ordinary file access remains
// available while a publication is in flight. The id remains fenced after an
// interrupted publisher until its release runs. A fresh share can still proceed.
func (s *Store) BeginWorkingPublication(tenant, thread string, version int) (func() error, error) {
	tree := Files(thread)
	if err := tree.Valid(); err != nil {
		return nil, err
	}
	table := state.NewTable[[]workingPublisher](s.st, nsTrees)
	key := workingPublicationKey(tree)
	publisher := workingPublisher{ID: rand.Text(), ThreadVersion: version, StartedAt: s.now().UTC()}
	if _, err := table.Update(tenant, key, func(held []workingPublisher, _ bool) ([]workingPublisher, error) {
		return append(held, publisher), nil
	}); err != nil {
		return nil, fmt.Errorf("drive: fence working file history publication: %w", err)
	}
	return func() error {
		_, err := table.Update(tenant, key, func(held []workingPublisher, _ bool) ([]workingPublisher, error) {
			i := slices.IndexFunc(held, func(p workingPublisher) bool { return p.ID == publisher.ID })
			if i < 0 {
				return nil, state.ErrUnchanged
			}
			return slices.Delete(held, i, i+1), nil
		})
		return err
	}, nil
}

// StaleWorkingPublication reports whether a publisher can be recovered.
// An expired timestamp alone never authorizes a restore.
func (s *Store) StaleWorkingPublication(ctx context.Context, tenant, thread string, threadVersion int) (bool, error) {
	tree := Files(thread)
	rec, err := s.st.Lookup(ctx, nsTrees, tenant, workingPublicationKey(tree))
	if errors.Is(err, state.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var held []workingPublisher
	if err := json.Unmarshal(rec.Value, &held); err != nil {
		return false, err
	}
	before := s.now().Add(-workingPublicationTimeout)
	return slices.ContainsFunc(held, func(p workingPublisher) bool {
		return p.ThreadVersion < threadVersion || p.StartedAt.Before(before)
	}), nil
}

// ClearFencedWorkingPublications releases only publishers whose expected
// thread revision can no longer commit. The host advances it first.
func (s *Store) ClearFencedWorkingPublications(tenant, thread string, threadVersion int) error {
	table := state.NewTable[[]workingPublisher](s.st, nsTrees)
	_, err := table.Update(tenant, workingPublicationKey(Files(thread)), func(held []workingPublisher, _ bool) ([]workingPublisher, error) {
		remaining := slices.DeleteFunc(held, func(p workingPublisher) bool { return p.ThreadVersion < threadVersion })
		if len(remaining) == len(held) {
			return nil, state.ErrUnchanged
		}
		return remaining, nil
	})
	return err
}
