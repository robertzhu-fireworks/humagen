package projects_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/state"
)

func chMembers(ms ...string) *[]string {
	out := append([]string{}, ms...)
	return &out
}

// A channel's members are absent (it inherits), empty (it is closed) or a
// list of subjects and roles, and the three stay distinct through every write
// and through state.
func TestAChannelsMembersKeepAbsentEmptyAndListedApart(t *testing.T) {
	db := state.NewMemory()
	s, err := projects.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, s, "acme", team("Field", ""), ada)
	for name, ms := range map[string]*[]string{"open": nil, "closed": chMembers(), "deals": chMembers("ana", "role:sales")} {
		c := channel("Field", name)
		c.Members = ms
		if _, err := s.CreateChannel("acme", c, ada, t0); err != nil {
			t.Fatalf("creating #%s: %v", name, err)
		}
	}
	reopened, err := projects.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"open": "null", "closed": "[]", "deals": `["ana","role:sales"]`} {
		c, err := reopened.Channel("acme", "Field", name)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := json.Marshal(c.Members)
		if string(got) != want || c.Restricted() != (want != "null") {
			t.Errorf("#%s reads members %s, want %s", name, got, want)
		}
	}
	ana := projects.Reader{Subject: "ana"}
	seller := projects.Reader{Subject: "bo", Roles: []string{"sales"}}
	machineSeller := projects.Reader{Subject: "svc", Roles: []string{"sales"}, Machine: true}
	stranger := projects.Reader{Subject: "cy"}
	deals, _ := reopened.Channel("acme", "Field", "deals")
	closed, _ := reopened.Channel("acme", "Field", "closed")
	open, _ := reopened.Channel("acme", "Field", "open")
	for _, c := range []struct {
		ch   projects.Channel
		r    projects.Reader
		want bool
	}{
		{deals, ana, true}, {deals, seller, true}, {deals, machineSeller, false}, {deals, stranger, false},
		{closed, ana, false}, {open, stranger, true},
	} {
		if got := c.ch.Admits(c.r); got != c.want {
			t.Errorf("#%s admits %+v = %v", c.ch.Name, c.r, got)
		}
	}

	// An update changes members as a whole, and back to inheriting.
	got, err := reopened.UpdateChannel("acme", "Field", "deals", deals.Version, ada, t0, func(c *projects.Channel) error { c.Members = nil; return nil })
	if err != nil || got.Members != nil {
		t.Fatalf("restoring inheritance = %+v, %v", got, err)
	}
}

// A restricted channel's members are well formed, general always inherits,
// and a channel bound to Slack is not restricted.
func TestAChannelsMembersAreCheckedWhenWritten(t *testing.T) {
	s := projects.NewStore()
	mustCreate(t, s, "acme", team("Field", ""), ada)
	many := make([]string, projects.MaxChannelMembers+1)
	for i := range many {
		many[i] = "p" + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	for name, ms := range map[string]*[]string{
		"star": chMembers("*"), "blank": chMembers(""), "twice": chMembers("ana", "ana"), "role": chMembers("role:"), "many": &many,
	} {
		c := channel("Field", name)
		c.Members = ms
		if _, err := s.CreateChannel("acme", c, ada, t0); !errors.Is(err, projects.ErrInvalid) {
			t.Errorf("#%s with members %v = %v, want ErrInvalid", name, *ms, err)
		}
	}
	if _, err := s.UpdateChannel("acme", "Field", projects.General, 0, ada, t0, func(c *projects.Channel) error { c.Members = chMembers("ana"); return nil }); !errors.Is(err, projects.ErrInvalid) {
		t.Errorf("restricting general = %v", err)
	}
	c := channel("Field", "bound")
	c.Members = chMembers("ana")
	c.Slack = &projects.SlackBinding{Client: "slack", Channel: "C0123ABCD"}
	if _, err := s.CreateChannel("acme", c, ada, t0); !errors.Is(err, projects.ErrInUse) {
		t.Errorf("a restricted channel bound to Slack = %v, want ErrInUse", err)
	}
}

// The file owns the members it declares: it sets them, and when it stops
// declaring them the channel inherits again. A file that never declared them
// keeps what the API set.
func TestTheFileOwnsTheMembersItDeclares(t *testing.T) {
	s := projects.NewStore()
	mustCreate(t, s, "acme", team("Field", ""), ada)
	api := channel("Field", "deals")
	api.Members = chMembers("ana")
	if _, err := s.CreateChannel("acme", api, ada, t0); err != nil {
		t.Fatal(err)
	}
	adopted, err := s.UpsertChannel("acme", channel("Field", "deals"), "file", t0)
	if err != nil || adopted.Members == nil || (*adopted.Members)[0] != "ana" {
		t.Fatalf("the file that declares no members took the API's away: %+v, %v", adopted, err)
	}
	declared := channel("Field", "deals")
	declared.Members = chMembers("role:sales")
	got, err := s.UpsertChannel("acme", declared, "file", t0)
	if err != nil || got.Members == nil || (*got.Members)[0] != "role:sales" || !got.MembersFile {
		t.Fatalf("the file's members = %+v, %v", got, err)
	}
	got, err = s.UpsertChannel("acme", channel("Field", "deals"), "file", t0)
	if err != nil || got.Members != nil || got.MembersFile {
		t.Fatalf("the file stopped declaring members, and they are %+v, %v", got.Members, err)
	}
	if _, err := s.UpdateChannel("acme", "Field", "deals", got.Version, ada, t0, func(c *projects.Channel) error { c.Members = chMembers("cy"); return nil }); !errors.Is(err, projects.ErrManaged) {
		t.Fatalf("the API changed a managed channel's members: %v", err)
	}
}

// A restricted channel's members are kept apart from its record, so a write
// of the record that knows nothing of them (an older binary's) keeps them.
func TestAChannelsMembersOutliveAWriteThatDoesNotKnowThem(t *testing.T) {
	db := state.NewMemory()
	s, err := projects.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, s, "acme", team("Field", ""), ada)
	c := channel("Field", "deals")
	c.Members = chMembers("ana")
	if _, err := s.CreateChannel("acme", c, ada, t0); err != nil {
		t.Fatal(err)
	}
	// What an older binary writes: the channel's record, rewritten whole,
	// with no members in it.
	raw, err := db.Get(t.Context(), "projects", "acme", "c:Field/deals")
	if err != nil {
		t.Fatal(err)
	}
	var old map[string]any
	if err := json.Unmarshal(raw, &old); err != nil {
		t.Fatal(err)
	}
	if _, kept := old["members"]; kept {
		t.Fatalf("the channel's record carries its members: %s", raw)
	}
	old["purpose"] = "rewritten"
	rewritten, _ := json.Marshal(old)
	if err := db.Write(t.Context(), "projects", state.Put("acme", "c:Field/deals", rewritten)); err != nil {
		t.Fatal(err)
	}
	reopened, err := projects.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Channel("acme", "Field", "deals")
	if err != nil || got.Purpose != "rewritten" || got.Members == nil || len(*got.Members) != 1 {
		t.Fatalf("after a write that knows nothing of members: %+v, %v", got, err)
	}
}
