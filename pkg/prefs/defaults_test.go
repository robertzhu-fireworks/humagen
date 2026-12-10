package prefs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

// A new person is reached when something waits on them: Urgent at once,
// Normal in a digest, Low not at all, and approvals and questions at once.
func TestANewPersonIsReachedWhenSomethingWaitsOnThem(t *testing.T) {
	p := get(t, NewStore(), "acme", "ada").Personal
	noon := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	for kind, want := range map[string]Delivery{
		"urgent": Immediate, "normal": Digest, "low": Off,
		"approval": Immediate, "clarification": Immediate,
		"mention": Off, "result": Off, "artifact": Off,
	} {
		if got := p.NotificationDelivery(kind, noon); got != want {
			t.Errorf("%s = %s, want %s", kind, got, want)
		}
	}
	if p.Timezone != "UTC" || p.Email {
		t.Fatalf("defaults = %+v", p)
	}
	// The defaults are a choice like any other: they pass the same check.
	if _, err := CleanPersonal(DefaultPersonal()); err != nil {
		t.Fatal(err)
	}
	// Each call is its own map, so one person's change is nobody else's.
	DefaultPersonal().Notifications["urgent"] = Off
	if DefaultPersonal().Notifications["urgent"] != Immediate {
		t.Fatal("the defaults are shared")
	}
}

// The browser's zone is saved once, at first sign-in, and only while the
// person has not set one: a zone they saved, or an earlier browser's, stays.
func TestTheBrowsersZoneIsSavedOnceAndOnlyWhenUnset(t *testing.T) {
	statetest.Each(t, func(t *testing.T, open func(*testing.T) state.Store) {
		s, err := Open(open(t))
		if err != nil {
			t.Fatal(err)
		}
		if get(t, s, "acme", "ada").TimezoneSet {
			t.Fatal("a new person's zone reads as set")
		}
		got, err := s.SetBrowserTimezone("acme", "ada", "America/Vancouver")
		if err != nil || got.Personal.Timezone != "America/Vancouver" || !got.TimezoneSet {
			t.Fatalf("first sign-in = %+v, %v", got.Personal, err)
		}
		// A second browser, in another zone, changes nothing.
		got, err = s.SetBrowserTimezone("acme", "ada", "Europe/Paris")
		if err != nil || got.Personal.Timezone != "America/Vancouver" {
			t.Fatalf("second browser = %+v, %v", got.Personal, err)
		}
		// Notifications were kept as the defaults while the zone was saved.
		if got.Personal.Notifications["urgent"] != Immediate {
			t.Fatalf("saving the zone changed the notifications: %+v", got.Personal)
		}

		// A zone the person saved themselves is never replaced, UTC included.
		mine := DefaultPersonal()
		if _, err := s.SetPersonal("acme", "bo", mine); err != nil {
			t.Fatal(err)
		}
		if got, _ := s.SetBrowserTimezone("acme", "bo", "Asia/Tokyo"); got.Personal.Timezone != "UTC" || !got.TimezoneSet {
			t.Fatalf("a saved UTC was replaced: %+v", got)
		}
		// Another tenant's person of the same subject is someone else.
		if got, _ := s.SetBrowserTimezone("globex", "bo", "Asia/Tokyo"); got.Personal.Timezone != "Asia/Tokyo" {
			t.Fatalf("another workspace's person = %+v", got.Personal)
		}

		for _, bad := range []string{"", "Mars/Olympus", string(make([]byte, 200))} {
			if _, err := s.SetBrowserTimezone("acme", "cy", bad); !errors.Is(err, ErrInvalid) {
				t.Errorf("%q = %v", bad, err)
			}
		}
		if get(t, s, "acme", "cy").TimezoneSet {
			t.Fatal("a refused zone was kept")
		}
	})
}

// A zone a release before the mark kept, other than UTC, was chosen.
func TestAnOlderRecordsChosenZoneReadsAsSet(t *testing.T) {
	st := state.NewMemory()
	for subject, zone := range map[string]string{"ada": "America/Toronto", "bo": "UTC"} {
		old := []byte(`{"theme":"dark","accent":"teal","personal":{"notifications":{},"timezone":"` + zone + `"}}`)
		if err := st.Write(context.Background(), "prefs", state.Create("acme", subject, old)); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(st)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.SetBrowserTimezone("acme", "ada", "Europe/Paris"); got.Personal.Timezone != "America/Toronto" {
		t.Fatalf("a chosen zone was replaced: %+v", got.Personal)
	}
	if got, _ := s.SetBrowserTimezone("acme", "bo", "Europe/Paris"); got.Personal.Timezone != "Europe/Paris" {
		t.Fatalf("an unset zone was not saved: %+v", got.Personal)
	}
}
