package platform

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/memory"
)

// A person's own notes, sent apart from the turn's text, keep the fence that
// marks notes as remembered data, and share the turn's notes budget with
// every other layer: spent last, after the agent's.
func TestPersonalNotesSentApartAreFencedAndFitTheTurnsBudget(t *testing.T) {
	p, err := New(Config{Workspace: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	who := auth.Principal{Kind: auth.User, Tenant: "acme", Subject: "ada", Roles: []auth.Role{auth.Admin}}
	own, err := p.PersonalProject(who)
	if err != nil {
		t.Fatal(err)
	}
	const each = 12
	for i := range each {
		filler := strings.Repeat("steady ", 120)
		if _, err := p.Memory.Add("acme", "a", fmt.Sprintf("AGENT-%02d deploys go out %s", i, filler), memory.Person, memory.Approved, "ada", time.Now()); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Memory.Add("acme", memory.PersonalOwner("ada"), fmt.Sprintf("PERSONAL-%02d reviews go out %s", i, filler), memory.Person, memory.Approved, "ada", time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	meta := map[string]string{}
	_, text, personal := p.turnContext("acme", own.Name, "", "a", "ada", "Hello", meta)
	if !strings.Contains(personal, notesHeading) || !strings.Contains(personal, notesOpen) || !strings.Contains(personal, notesClose) {
		t.Fatalf("the person's notes were sent without their fence:\n%.300s", personal)
	}
	if strings.Index(personal, notesOpen) > strings.Index(personal, notesHeading) || strings.Index(personal, notesHeading) > strings.Index(personal, notesClose) {
		t.Fatal("the person's notes are not inside their fence")
	}
	if strings.Contains(text, "PERSONAL-") || strings.Contains(personal, "AGENT-") {
		t.Fatal("a layer was sent on the wrong side of the turn")
	}
	agent, mine := strings.Count(text, "AGENT-"), strings.Count(personal, "PERSONAL-")
	if agent != each || mine == 0 || mine >= each {
		t.Fatalf("the turn was sent %d of the agent's notes and %d of the person's, want all %d of the agent's and some of the person's", agent, mine, each)
	}
	if n := len([]rune(text)) + len([]rune(personal)); n > memory.MaxTurnNotes+4000 {
		t.Fatalf("the turn's notes came to %d characters, past the budget of %d", n, memory.MaxTurnNotes)
	}
	if meta[MetaPersonalMemoryContext] != "true" {
		t.Fatal("a turn sent the person's notes was not marked")
	}
}
