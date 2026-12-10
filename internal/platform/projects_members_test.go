package platform_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/projects"
)

// A new member entry may name a person as people know them, and is kept by
// their subject: by @handle, by the address the operator sends them mail
// at, or by name. An entry the project holds already, and one that names
// nobody known, is kept as written.
func TestAMemberEntryNamesAPersonAsPeopleKnowThem(t *testing.T) {
	p := startWith(t, platform.Config{Email: &platform.EmailConfig{
		Sender: &testEmailRelay{}, PublicURL: "https://humagen.example.test",
		Recipients: map[string]map[string]string{tenant: {"00u-ada": "Ada.Lovelace@corp.example"}},
	}})
	for subject, name := range map[string]string{"00u-ada": "Ada Lovelace", "00u-bo": "Bo", "00u-kim1": "Kim", "00u-kim2": "Kim"} {
		if _, err := p.People.Seen(tenant, people.Sighting{Subject: subject, Name: name, Source: people.SignIn}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	bo, err := p.People.Get(tenant, "00u-bo")
	if err != nil {
		t.Fatal(err)
	}
	entry := func(who string) []projects.Entry { return []projects.Entry{{Who: who, Role: projects.Member}} }
	for who, want := range map[string]string{
		"ada.lovelace@corp.example": "00u-ada", "ada lovelace": "00u-ada", "@" + bo.Handle: "00u-bo", bo.Handle: "00u-bo",
		"00u-bo": "00u-bo", "*": "*", "role:admin": "role:admin", "nobody@corp.example": "nobody@corp.example", " 00u-new ": "00u-new",
	} {
		got, err := p.ResolveMembers(tenant, nil, entry(who))
		if err != nil || got[0].Who != want {
			t.Errorf("%q names %v, %v; want %q", who, got, err, want)
		}
	}
	for _, who := range []string{"Kim", "@nobody"} {
		if _, err := p.ResolveMembers(tenant, nil, entry(who)); !errors.Is(err, projects.ErrInvalid) {
			t.Errorf("%q = %v, want refused", who, err)
		}
	}
	// What a project holds already is sent back as it is.
	if got, err := p.ResolveMembers(tenant, entry("Kim"), entry("Kim")); err != nil || got[0].Who != "Kim" {
		t.Errorf("an entry the project holds = %v, %v", got, err)
	}

	// A private project names its creator alone, whatever its parent.
	pr, err := p.CreateProject(t.Context(), tenant, projects.Writer{By: "00u-ada"}, platform.ProjectInput{Name: "Launch", Visibility: projects.Private})
	if err != nil || !slices.Equal(pr.Members, []projects.Entry{{Who: "00u-ada", Role: projects.Owner}}) || projects.VisibilityOf(pr) != projects.Private {
		t.Fatalf("a private project = %+v, %v", pr, err)
	}
	if _, err := p.CreateProject(t.Context(), tenant, projects.Writer{By: "00u-ada"}, platform.ProjectInput{Name: "Plans", Members: entry("Kim")}); !errors.Is(err, projects.ErrInvalid) {
		t.Fatalf("a project whose member is a name two people go by = %v", err)
	}
	if p.HasProject(tenant, "Plans") {
		t.Fatal("a refused project was made")
	}
}
