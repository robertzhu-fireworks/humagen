package httpapi

import (
	"net/http"
	"testing"
	"time"
)

// A schedule is read in a time zone: the one it names, else the zone its
// creator saved, else UTC. Its next fires are that zone's hours, said in
// UTC. A change that names no zone keeps the schedule's, and a name that is
// not a zone is refused before anything changes.
func TestAScheduleIsReadInItsCreatorsZone(t *testing.T) {
	f := newFixture(t)
	ana := f.person(t, "acme", "00u-ana", "Ana", "humagen-admins")
	machine := f.machine(t, "acme", everything...)
	want(t, f, ana, "POST", "/api/agents", helperSpec, http.StatusCreated)
	if _, err := f.p.Prefs.SetBrowserTimezone("acme", "00u-ana", "Asia/Tokyo"); err != nil {
		t.Fatal(err)
	}
	hourIn := func(sc map[string]any, zone string) (int, time.Weekday) {
		t.Helper()
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		next, _ := sc["next"].([]any)
		if len(next) == 0 {
			t.Fatalf("no next fires: %v", sc)
		}
		at, err := time.Parse(time.RFC3339, next[0].(string))
		if err != nil || at.Location() != time.UTC {
			t.Fatalf("next fire %v is not said in UTC: %v", next[0], err)
		}
		return at.In(loc).Hour(), at.In(loc).Weekday()
	}

	standup := want(t, f, ana, "POST", "/api/schedules", `{"name":"standup","expression":"0 9 * * 1-5","agent":"helper","text":"report"}`, http.StatusCreated)
	if h, d := hourIn(standup, "Asia/Tokyo"); standup["timezone"] != "Asia/Tokyo" || h != 9 || d == time.Saturday || d == time.Sunday {
		t.Fatalf("a schedule naming no zone is not read in its creator's: %v (09:00 is %d on %s)", standup, h, d)
	}
	closing := want(t, f, ana, "POST", "/api/schedules", `{"name":"close","expression":"0 17 * * *","agent":"helper","text":"report","timezone":"Europe/Paris"}`, http.StatusCreated)
	if h, _ := hourIn(closing, "Europe/Paris"); closing["timezone"] != "Europe/Paris" || h != 17 {
		t.Fatalf("a schedule naming a zone: %v", closing)
	}
	// A credential saves no zone: its schedules are read in UTC.
	nightly := want(t, f, machine, "POST", "/api/schedules", `{"name":"nightly","expression":"0 2 * * *","agent":"helper","text":"report"}`, http.StatusCreated)
	if h, _ := hourIn(nightly, "UTC"); nightly["timezone"] != "UTC" || h != 2 {
		t.Fatalf("a credential's schedule: %v", nightly)
	}

	for _, body := range []string{
		`{"name":"mars","expression":"0 9 * * *","agent":"helper","text":"r","timezone":"Mars/Olympus"}`,
		`{"name":"local","expression":"0 9 * * *","agent":"helper","text":"r","timezone":"Local"}`,
	} {
		want(t, f, ana, "POST", "/api/schedules", body, http.StatusBadRequest)
	}
	want(t, f, ana, "PUT", "/api/schedules/standup", `{"expression":"0 9 * * 1-5","agent":"helper","text":"r","timezone":"Mars/Olympus"}`, http.StatusBadRequest)

	// An edit that names no zone keeps Tokyo, and one that names a zone
	// moves the schedule there.
	kept := want(t, f, machine, "PUT", "/api/schedules/standup", `{"expression":"30 8 * * 1-5","agent":"helper","text":"report"}`, http.StatusOK)
	if h, _ := hourIn(kept, "Asia/Tokyo"); kept["timezone"] != "Asia/Tokyo" || h != 8 {
		t.Fatalf("an edit naming no zone: %v", kept)
	}
	moved := want(t, f, ana, "PUT", "/api/schedules/standup", `{"expression":"30 8 * * 1-5","agent":"helper","text":"report","timezone":"America/New_York"}`, http.StatusOK)
	if h, _ := hourIn(moved, "America/New_York"); moved["timezone"] != "America/New_York" || h != 8 {
		t.Fatalf("an edit naming a zone: %v", moved)
	}
	list := want(t, f, ana, "GET", "/api/schedules", "", http.StatusOK)["schedules"].([]any)
	for _, sc := range list {
		if sc.(map[string]any)["timezone"] == nil {
			t.Fatalf("a listed schedule does not say its zone: %v", sc)
		}
	}
}
