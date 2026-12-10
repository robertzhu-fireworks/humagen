package evals

import (
	"github.com/urmzd/humagen-sdk/orchestration/evaltrace"
	"github.com/urmzd/humagen/pkg/state"
)

type Retrieval = evaltrace.Retrieval
type ContextBlock = evaltrace.ContextBlock
type Provenance = evaltrace.Provenance

// RecordRetrieval is immutable per execution attempt and survives process
// replacement. Recording different context under the same attempt fails closed.
func (s *Store) RecordRetrieval(tenant, run string, attempt int, r Retrieval) error {
	if tenant == "" || run == "" || attempt < 1 || attempt > 100 {
		return ErrInvalid
	}
	if err := r.Validate(); err != nil {
		return err
	}
	_, err := s.retrievals.Update(tenant, run+"/"+state.Seq(int64(attempt)), func(old Retrieval, exists bool) (Retrieval, error) {
		if exists && old.Digest != r.Digest {
			return old, ErrExists
		}
		return r, nil
	})
	return err
}
func (s *Store) LastRetrieval(tenant, run string) (Retrieval, error) {
	rows, _, err := s.retrievals.List(tenant, state.Query{Prefix: run + "/", Desc: true, Limit: 1})
	if err != nil {
		return Retrieval{}, err
	}
	if len(rows) == 0 {
		return Retrieval{}, ErrNotFound
	}
	return rows[0].Value, rows[0].Value.Validate()
}
