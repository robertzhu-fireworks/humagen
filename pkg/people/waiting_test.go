package people_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/state/statetest"
)

func waitingSubjects(t *testing.T, s *people.Store, tenant string, now time.Time) []string {
	t.Helper()
	list, err := s.Waiting(tenant, now)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(list))
	for i, w := range list {
		out[i] = w.Subject
	}
	return out
}

// Someone who signs in holding no role waits, newest first, and takes no
// place in the directory: no handle, nothing to tag.
func TestSomeoneWithNoRoleWaitsOutsideTheDirectory(t *testing.T) {
	statetest.Each(t, func(t *testing.T, open func(*testing.T) state.Store) {
		s, err := people.Open(open(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Wait("acme", "person:fox", "Fox Mulder", t0); err != nil {
			t.Fatal(err)
		}
		if err := s.Wait("acme", "person:dana", "dana@example.com", t0.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		if got := waitingSubjects(t, s, "acme", t0.Add(time.Hour)); fmt.Sprint(got) != "[person:dana person:fox]" {
			t.Fatalf("waiting = %v", got)
		}
		list, _ := s.Waiting("acme", t0.Add(time.Hour))
		if list[0].Name != "" || list[1].Name != "Fox Mulder" || !list[1].FirstSeen.Equal(t0) {
			t.Fatalf("an address was kept as a name, or the times are wrong: %+v", list)
		}
		if _, err := s.Get("acme", "person:fox"); !errors.Is(err, people.ErrNotFound) {
			t.Fatalf("someone waiting is in the directory: %v", err)
		}
		if page, _, _ := s.List("acme", people.Query{}); len(page) != 0 {
			t.Fatalf("the directory lists someone waiting: %+v", page)
		}
		if got := waitingSubjects(t, s, "globex", t0.Add(time.Hour)); len(got) != 0 {
			t.Fatalf("another workspace sees acme's people waiting: %v", got)
		}
	})
}

// A later sign-in moves when they were last seen, and not when they first
// were; one within the hour that changes nothing writes nothing.
func TestSigningInAgainMovesOnlyWhenTheyWereLastSeen(t *testing.T) {
	s := people.NewStore()
	for _, at := range []time.Duration{0, 10 * time.Minute, 2 * time.Hour} {
		if err := s.Wait("acme", "person:fox", "Fox", t0.Add(at)); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := s.Waiting("acme", t0.Add(3*time.Hour))
	if len(list) != 1 || !list[0].FirstSeen.Equal(t0) || !list[0].SeenAt.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("waiting = %+v", list)
	}
}

// Granted a role and seen holding it, they leave the list; someone whose
// role was taken away and who signs in again with none waits again.
func TestARoleTakesSomeoneOffTheList(t *testing.T) {
	s := people.NewStore()
	if err := s.Wait("acme", "person:fox", "Fox", t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Seen("acme", signIn("person:fox", "Fox", "viewer"), t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := waitingSubjects(t, s, "acme", t0.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("someone holding a role still waits: %v", got)
	}
	if err := s.Wait("acme", "person:fox", "Fox", t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := waitingSubjects(t, s, "acme", t0.Add(3*time.Hour)); fmt.Sprint(got) != "[person:fox]" {
		t.Fatalf("someone whose role was taken away = %v", got)
	}
}

// The list is bounded: past MaxWaiting, whoever signed in longest ago makes
// room, and nobody stays listed past WaitingFor.
func TestPeopleWaitingAreBoundedAndExpire(t *testing.T) {
	s := people.NewStore()
	for i := range people.MaxWaiting + 5 {
		if err := s.Wait("acme", fmt.Sprintf("person:%03d", i), "", t0.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	got := waitingSubjects(t, s, "acme", t0.Add(24*time.Hour))
	if len(got) != people.MaxWaiting || got[0] != fmt.Sprintf("person:%03d", people.MaxWaiting+4) || got[len(got)-1] != "person:005" {
		t.Fatalf("waiting = %d, from %s to %s", len(got), got[0], got[len(got)-1])
	}
	if got := waitingSubjects(t, s, "acme", t0.Add(people.WaitingFor+2*time.Hour)); len(got) != 0 {
		t.Fatalf("people seen over %s ago still wait: %d", people.WaitingFor, len(got))
	}
	if err := s.Wait("acme", "", "", t0); !errors.Is(err, people.ErrInvalid) {
		t.Fatalf("no subject = %v", err)
	}
}

// A person asks the admins at most once in a period: a second ask within it
// stands on the first, one after it is new, and each person and workspace is
// counted alone.
func TestAPersonAsksTheAdminsAtMostOnceADay(t *testing.T) {
	statetest.Each(t, func(t *testing.T, open func(*testing.T) state.Store) {
		s, err := people.Open(open(t))
		if err != nil {
			t.Fatal(err)
		}
		day := 24 * time.Hour
		for _, step := range []struct {
			tenant, subject string
			at              time.Duration
			want            time.Duration
			fresh           bool
		}{
			{"acme", "ana", 0, 0, true},
			{"acme", "ana", time.Hour, 0, false},
			{"acme", "bo", time.Hour, time.Hour, true},
			{"globex", "ana", time.Hour, time.Hour, true},
			{"acme", "ana", day, day, true},
		} {
			at, fresh, err := s.AskAdmins(step.tenant, step.subject, t0.Add(step.at), day)
			if err != nil || !at.Equal(t0.Add(step.want)) || fresh != step.fresh {
				t.Fatalf("%s/%s at +%s = %s %v %v, want +%s %v", step.tenant, step.subject, step.at, at.Sub(t0), fresh, err, step.want, step.fresh)
			}
		}
	})
}
