package threads

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/urmzd/humagen/pkg/state"
)

// Reaction is a person's or agent's signal on a turn. One identity can give
// the same signal once, independent of other people or agents.
type Reaction struct {
	Emoji string `json:"emoji"`
	By    string `json:"by"`
	Agent bool   `json:"agent,omitempty"`
}

func reactionKey(thread, turn string) string { return "r:" + thread + ":" + turn }

func (s *Store) Reactions(tenant, thread string, turns []string) (map[string][]Reaction, error) {
	keys := make([]string, len(turns))
	for i, turn := range turns {
		keys[i] = reactionKey(thread, turn)
	}
	items, err := s.kept.LookupMany(tenant, keys)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]Reaction, len(items))
	for _, item := range items {
		var list []Reaction
		if err := json.Unmarshal(item.Value, &list); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(item.Key, reactionKey(thread, ""))] = list
	}
	return out, nil
}

func (s *Store) SetReaction(tenant, thread, turn string, reaction Reaction, present bool, at time.Time) error {
	if _, _, err := s.writable(tenant, thread); err != nil {
		return err
	}
	_, err := s.kept.Update(tenant, reactionKey(thread, turn), func(raw json.RawMessage, exists bool) (json.RawMessage, error) {
		var items []Reaction
		if exists {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, err
			}
		}
		i := slices.Index(items, reaction)
		if present == (i >= 0) {
			return raw, state.ErrUnchanged
		}
		if present {
			if len(items) >= 96 {
				return nil, ErrInvalid
			}
			items = append(items, reaction)
		} else {
			items = slices.Delete(items, i, i+1)
		}
		return json.Marshal(items)
	})
	if err == nil {
		s.tell(tenant, Notice{ID: thread, At: at})
	}
	return err
}
