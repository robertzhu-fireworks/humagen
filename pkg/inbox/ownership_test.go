package inbox

import (
	"errors"
	"testing"
)

func TestOfflineOwnershipKeepsPrivateMessagesAndReadCounts(t *testing.T) {
	const from = "tailscale:fixture@github"
	const to = "person:ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	s := NewStore()
	m, _, err := s.Raise(acme, MentionKey("thread", "message", from), Message{
		Kind: KindApproval, To: from, Subject: "private fixture", Parts: []Part{{Type: PartApproval}},
	}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(acme, m.ID, from, true, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := ReassignOffline(t.Context(), s.st, acme, from, to); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(acme, m.ID, from); !errors.Is(err, ErrNotFound) {
		t.Fatal("the old owner can still read the private message")
	}
	if got, err := s.Get(acme, m.ID, to); err != nil || got.Unread || got.To != to {
		t.Fatalf("destination did not retain the message and read mark: %v", err)
	}
	if counts := count(s, acme, Query{Reader: to, Now: t0}); counts.Open != 1 || counts.Unread != 0 {
		t.Fatalf("inbox counts changed: %+v", counts)
	}
}
