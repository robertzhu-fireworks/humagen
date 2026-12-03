package threads

import (
	"fmt"
	"time"
)

// FenceWorkingPublication invalidates an interrupted publication without
// changing the conversation's audience or activity.
func (s *Store) FenceWorkingPublication(tenant, id string, version int, at time.Time) (Thread, error) {
	h, err := s.edit(tenant, id, func(next *head, _ *write) error {
		if next.Version != version || next.Visibility != Private {
			return fmt.Errorf("%w: the conversation changed during publication", ErrVersion)
		}
		next.Version++
		return nil
	})
	if err != nil {
		return Thread{}, err
	}
	s.tell(tenant, Notice{ID: id, At: at})
	return h.Thread, nil
}
