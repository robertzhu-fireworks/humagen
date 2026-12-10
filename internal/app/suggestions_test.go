package app

import (
	"slices"
	"testing"

	"github.com/urmzd/humagen/pkg/spec"
)

// workspace.suggestions is applied to the workspace's settings at every
// start: enabled left out is on, and a file that leaves the field out leaves
// the setting as the console left it.
func TestTheFileSetsWhichSuggestionsAreRaised(t *testing.T) {
	p := newProjectsPlatform(t)
	doc := func(w spec.Workspace) spec.Config {
		return spec.Config{Platforms: []spec.Platform{{Metadata: spec.Metadata{Name: "acme"}, Spec: spec.PlatformSpec{Workspace: w}}}}
	}
	if s := p.Settings("acme").Suggestions; s == nil || !s.Enabled || len(s.Off) != 0 {
		t.Fatalf("a new workspace's suggestions = %+v", s)
	}
	if err := applyPlatforms(t.Context(), p, doc(spec.Workspace{Suggestions: &spec.Suggestions{Off: []string{spec.SuggestionFlagged}}}), nil); err != nil {
		t.Fatal(err)
	}
	if s := p.Settings("acme").Suggestions; !s.Enabled || !slices.Equal(s.Off, []string{spec.SuggestionFlagged}) {
		t.Fatalf("the file's suggestions = %+v", s)
	}
	off := false
	if err := applyPlatforms(t.Context(), p, doc(spec.Workspace{Suggestions: &spec.Suggestions{Enabled: &off}}), nil); err != nil {
		t.Fatal(err)
	}
	if s := p.Settings("acme").Suggestions; s.Enabled || len(s.Off) != 0 {
		t.Fatalf("suggestions turned off in the file = %+v", s)
	}
	if err := applyPlatforms(t.Context(), p, doc(spec.Workspace{}), nil); err != nil {
		t.Fatal(err)
	}
	if s := p.Settings("acme").Suggestions; s.Enabled {
		t.Fatalf("a file that leaves suggestions out changed them to %+v", s)
	}
}
