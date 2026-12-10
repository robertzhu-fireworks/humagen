package platform

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/urmzd/humagen-sdk/orchestration/connectors/cron"
	"github.com/urmzd/humagen-sdk/orchestration/event"

	"github.com/urmzd/humagen/pkg/prefs"
	"github.com/urmzd/humagen/pkg/state"
)

// clockRig is the schedule clock on a time the test moves, driven one tick
// at a time, with what it published.
type clockRig struct {
	t         *testing.T
	run       *clockRun
	ctx       context.Context
	mu        sync.Mutex
	now       time.Time
	published chan event.Envelope
}

func newClockRig(t *testing.T, store *Schedules, at time.Time) *clockRig {
	t.Helper()
	tc := &clockRig{t: t, now: at, published: make(chan event.Envelope, 32)}
	clock := newScheduleClock(store, nil)
	clock.now = func() time.Time {
		tc.mu.Lock()
		defer tc.mu.Unlock()
		return tc.now
	}
	ctx, cancel := context.WithCancel(t.Context())
	tc.ctx = ctx
	tc.run = clock.begin(ctx, func(_ context.Context, e event.Envelope) error {
		tc.published <- e
		return nil
	})
	t.Cleanup(func() {
		cancel()
		tc.run.end()
	})
	return tc
}

// settle ticks until every zone the schedules name has a connector that
// ingests, then once more, which notes where each new schedule starts.
func (tc *clockRig) settle() {
	tc.t.Helper()
	tc.tick()
	for start := time.Now(); ; time.Sleep(time.Millisecond) {
		ready := true
		for _, z := range tc.run.zones {
			ready = ready && z.conn.Ingesting()
		}
		if ready {
			break
		}
		if time.Since(start) > 10*time.Second {
			tc.t.Fatal("a zone's connector never began ingesting")
		}
	}
	tc.tick()
}

func (tc *clockRig) tick() {
	tc.t.Helper()
	if err := tc.run.tick(tc.ctx); err != nil {
		tc.t.Fatal(err)
	}
}

// at moves the clock to a time and ticks, and answers each schedule's
// occurrence published, by schedule.
func (tc *clockRig) at(now time.Time) map[string]time.Time {
	tc.t.Helper()
	tc.mu.Lock()
	tc.now = now
	tc.mu.Unlock()
	tc.tick()
	out := map[string]time.Time{}
	for {
		select {
		case e := <-tc.published:
			tick, ok := e.Data.(event.CronTick)
			if !ok {
				tc.t.Fatalf("the clock published %T", e.Data)
			}
			if _, twice := out[tick.Schedule]; twice {
				tc.t.Fatalf("%s fired twice by %s", tick.Schedule, now)
			}
			out[tick.Schedule] = tick.Occurrence
		default:
			return out
		}
	}
}

// A schedule fires at its own zone's hour, and a schedule kept before zones
// still fires at 09:00 UTC. One moved to another zone is read there from the
// edit on. Each zone's 09:00 is read from the zone database the server has,
// so the test holds whatever a government decides about its clocks.
func TestTheClockFiresEachScheduleInItsOwnZone(t *testing.T) {
	store, err := OpenSchedules(nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, zone := range map[string]string{"brief-utc": "", "brief-vancouver": "America/Vancouver"} {
		sc := cron.Schedule{Name: name, Expression: "0 9 * * *", Agent: "lead", Text: "Brief", Tenant: "acme"}
		if err := store.Add(sc, About{Timezone: zone}); err != nil {
			t.Fatal(err)
		}
	}
	nineIn := func(zone string, d int) time.Time {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		return time.Date(2026, 12, d, 9, 0, 0, 0, loc).UTC()
	}
	utc, vancouver := nineIn("UTC", 14), nineIn("America/Vancouver", 14)
	tc := newClockRig(t, store, utc.Add(-time.Hour))
	tc.settle()
	if got := len(tc.run.zones); got != 2 {
		t.Fatalf("the clock runs %d zones, want UTC and Vancouver", got)
	}

	if got := tc.at(utc.Add(30 * time.Minute)); len(got) != 1 || !got["brief-utc"].Equal(utc) {
		t.Fatalf("at 09:30 UTC the clock fired %v, want brief-utc at 09:00 UTC alone", got)
	}
	if got := tc.at(vancouver.Add(30 * time.Minute)); len(got) != 1 || !got["brief-vancouver"].Equal(vancouver) {
		t.Fatalf("at 09:30 in Vancouver the clock fired %v, want brief-vancouver at %s", got, vancouver)
	}

	sc, err := store.Entry("acme", "brief-vancouver")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Replace(sc.Schedule, About{UpdatedBy: "ada", UpdatedAt: vancouver, Timezone: "Asia/Tokyo"}); err != nil {
		t.Fatal(err)
	}
	// The edit is left out of one read, which drops Vancouver, and then
	// read in Tokyo, whose 09:00 on the 15th falls before 09:00 UTC.
	tc.tick()
	tc.settle()
	if _, ok := tc.run.zones["America/Vancouver"]; ok {
		t.Fatal("a zone no schedule names still has a connector")
	}
	tokyo := nineIn("Asia/Tokyo", 15)
	if got := tc.at(tokyo.Add(30 * time.Minute)); len(got) != 1 || !got["brief-vancouver"].Equal(tokyo) {
		t.Fatalf("at 09:30 in Tokyo the clock fired %v, want the moved schedule at %s", got, tokyo)
	}
	if got := tc.at(nineIn("America/Vancouver", 15).Add(30 * time.Minute)); len(got) != 1 || !got["brief-utc"].Equal(nineIn("UTC", 15)) {
		t.Fatalf("on the 15th the clock fired %v, want brief-utc alone: the moved schedule is no longer read in Vancouver", got)
	}
}

// A paused schedule's zone is dropped with it, and a zone the store cannot
// name is refused before anything is kept.
func TestAScheduleZoneIsAnIANAName(t *testing.T) {
	store, err := OpenSchedules(nil)
	if err != nil {
		t.Fatal(err)
	}
	sc := cron.Schedule{Name: "brief", Expression: "0 9 * * *", Agent: "lead", Text: "Brief", Tenant: "acme"}
	for _, zone := range []string{"Mars/Olympus", "Local", " UTC", string(make([]byte, maxScheduleZone+1))} {
		if err := store.Add(sc, About{Timezone: zone}); err == nil {
			t.Fatalf("the zone %q was kept", zone)
		}
	}
	if err := store.Add(sc, About{Timezone: "Europe/Paris"}); err != nil {
		t.Fatal(err)
	}
	tc := newClockRig(t, store, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC))
	tc.settle()
	if _, ok := tc.run.zones["Europe/Paris"]; !ok {
		t.Fatalf("the clock runs %v, want Europe/Paris", tc.run.zones)
	}
	if err := store.SetPaused("acme", "brief", true); err != nil {
		t.Fatal(err)
	}
	tc.tick()
	if len(tc.run.zones) != 0 {
		t.Fatalf("a paused schedule's zone still runs: %v", tc.run.zones)
	}
	// The next fires are read in the zone and said in UTC.
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Fatal(err)
	}
	if got := UpcomingIn("0 9 * * *", "Europe/Paris", time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), 2); len(got) != 2 ||
		!got[0].Equal(time.Date(2026, 12, 14, 9, 0, 0, 0, paris)) || got[0].Location() != time.UTC {
		t.Fatalf("the next fires in Paris = %v", got)
	}
}

// A person's zone that an older release saved as "Local" is read as UTC by
// a schedule, by a schedule call's question and by quiet hours alike.
func TestAnOlderLocalZoneIsReadAsUTCEverywhere(t *testing.T) {
	st := state.NewMemory()
	old := []byte(`{"timezone_set":true,"personal":{"notifications":{},"timezone":"Local"}}`)
	if err := st.Write(t.Context(), "prefs", state.Create("acme", "ada", old)); err != nil {
		t.Fatal(err)
	}
	p, err := New(Config{Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if p.Prefs, err = prefs.Open(st); err != nil {
		t.Fatal(err)
	}
	zone, err := p.ScheduleZone("acme", "ada", "")
	if err != nil || zone != "UTC" {
		t.Fatalf("a schedule reads %q, %v", zone, err)
	}
	if asked := p.personTimezone("acme", "ada"); asked != zone {
		t.Fatalf("a schedule call's question says %q, the schedule reads %q", asked, zone)
	}
	if quiet := mustRead(p.Prefs.Get("acme", "ada")).Personal.Timezone; quiet != zone {
		t.Fatalf("quiet hours read %q, the schedule reads %q", quiet, zone)
	}
}
