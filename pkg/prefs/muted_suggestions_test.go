package prefs

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// A kind is muted once, turned on again with the time it was, and the list
// is bounded and named by kinds alone.
func TestMutedSuggestions(t *testing.T) {
	s := NewStore()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	if got, _ := s.Get("acme", "ada"); got.MutedSuggestions == nil || len(got.MutedSuggestions) != 0 {
		t.Fatalf("a new person's muted kinds = %#v", got.MutedSuggestions)
	}
	if muted, err := s.MuteSuggestion("acme", "ada", "agent.unused"); err != nil || !muted {
		t.Fatalf("muting = %v, %v", muted, err)
	}
	if muted, err := s.MuteSuggestion("acme", "ada", "agent.unused"); err != nil || muted {
		t.Fatalf("muting twice = %v, %v", muted, err)
	}
	got, err := s.SetMutedSuggestions("acme", "ada", []string{}, now)
	if err != nil || len(got.MutedSuggestions) != 0 || !got.SuggestionsOn["agent.unused"].Equal(now) {
		t.Fatalf("turning it on = %+v, %v", got, err)
	}
	for _, bad := range [][]string{{"Agent Unused"}, {""}, {"x/y"}} {
		if _, err := s.SetMutedSuggestions("acme", "ada", bad, now); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q = %v", bad, err)
		}
	}
	many := make([]string, MaxMutedSuggestions+1)
	for i := range many {
		many[i] = "kind." + string(rune('a'+i))
	}
	if _, err := s.SetMutedSuggestions("acme", "ada", many, now); !errors.Is(err, ErrInvalid) {
		t.Fatalf("%d kinds = %v", len(many), err)
	}
	got, _ = s.SetMutedSuggestions("acme", "ada", []string{"agent.flagged", "agent.flagged"}, now)
	if !slices.Equal(got.MutedSuggestions, []string{"agent.flagged"}) {
		t.Fatalf("repeats kept: %v", got.MutedSuggestions)
	}
}
