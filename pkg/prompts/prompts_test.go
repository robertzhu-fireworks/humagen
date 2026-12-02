package prompts

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSharedPrefixIsPinnedAndTamperingFailsClosed(t *testing.T) {
	c := Config{Workspace: "Use Acme terminology."}
	s, err := Compose(c, []Layer{NewLayer("project", "docs", "Prefer examples.")})
	if err != nil {
		t.Fatal(err)
	}
	meta := map[string]string{}
	if err := s.Pin(meta); err != nil {
		t.Fatal(err)
	}
	c.Workspace = "Changed while a run was waiting."
	stored, ok, err := Read(meta)
	if err != nil || !ok || stored.System("Write docs.") != s.System("Write docs.") {
		t.Fatalf("pin changed: %+v %v", stored, err)
	}
	if !strings.HasPrefix(stored.System("Write docs."), Platform+"\n\nUse Acme terminology.\n\nPrefer examples.") {
		t.Fatal("unstable prefix order")
	}
	meta[MetaSnapshot] = strings.Replace(meta[MetaSnapshot], "Acme", "Evil", 1)
	if _, _, err := Read(meta); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tampered layer accepted: %v", err)
	}
}

func TestSharedInstructionsAreBoundedAndUnicodeAware(t *testing.T) {
	if _, err := Compose(Config{Workspace: strings.Repeat("界", MaxLayerChars)}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Compose(Config{Workspace: strings.Repeat("界", MaxLayerChars+1)}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("oversize accepted: %v", err)
	}
	if _, err := Compose(Config{SlackWords: -1}, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("negative word budget: %v", err)
	}
	l := NewLayer("project", "p", "unchanged")
	if l.Version != NewLayer("project", "p", " unchanged ").Version || l.Version == NewLayer("project", "q", "unchanged").Version {
		t.Fatal("version does not identify layer content and origin")
	}
}

func TestLayerLabelsAndEncodedSnapshotsAreBounded(t *testing.T) {
	for _, field := range []string{"kind", "from"} {
		for _, value := range []string{strings.Repeat("x", 600000), strings.Repeat("界", MaxLayerLabelChars+1), "invalid\xff", "nul\x00label"} {
			t.Run(field+"/"+strings.ReplaceAll(value[:min(len(value), 12)], "\x00", "nul"), func(t *testing.T) {
				kind, from := "project", "docs"
				if field == "kind" {
					kind = value
				} else {
					from = value
				}
				if _, err := Compose(Config{}, []Layer{NewLayer(kind, from, "small")}); !errors.Is(err, ErrInvalid) {
					t.Fatalf("invalid %s accepted: %v", field, err)
				}
			})
		}
	}
	// Text and labels can independently fit their character limits while JSON
	// escaping makes their aggregate exceed the persisted-reader byte limit.
	escaped := strings.Repeat("\x01", MaxLayerChars)
	projects := []Layer{NewLayer("project", "one", escaped), NewLayer("project", "two", escaped)}
	for len(projects) < 62 {
		label := strings.Repeat("\x01", MaxLayerLabelChars)
		projects = append(projects, NewLayer(label, label, ""))
	}
	if _, err := Compose(Config{Platform: escaped, Workspace: escaped}, projects); !errors.Is(err, ErrInvalid) {
		t.Fatalf("encoded snapshot overflow accepted: %v", err)
	}
	if _, err := Compose(Config{}, []Layer{NewLayer("project", "docs", "nul\x00text")}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("project NUL text accepted: %v", err)
	}
}

func TestBoundedSnapshotsAlwaysRoundtripIncludingEmptyWorkspaceOrigin(t *testing.T) {
	escaped := strings.Repeat("\x01", MaxLayerChars)
	label := strings.Repeat("界", MaxLayerLabelChars)
	s, err := Compose(Config{Platform: escaped, Workspace: escaped}, []Layer{
		NewLayer(label, label, escaped), NewLayer("workspace", "", escaped),
	})
	if err != nil {
		t.Fatal(err)
	}
	meta := map[string]string{}
	if err := s.Pin(meta); err != nil {
		t.Fatal(err)
	}
	got, found, err := Read(meta)
	if err != nil || !found || got.System("agent") != s.System("agent") {
		t.Fatalf("accepted snapshot failed roundtrip: found=%t error=%v", found, err)
	}
}

// The platform layer keeps a model from calling what it does not have: it
// reads another session by an id it was given, never "current", and says
// what it cannot do instead of guessing a tool's name.
func TestPlatformTellsTheModelNotToGuess(t *testing.T) {
	for _, want := range []string{"You already have this conversation", "Never guess a tool's name", "Settings > Connections"} {
		if !strings.Contains(Platform, want) {
			t.Errorf("the platform layer does not say %q", want)
		}
	}
}

func TestTheRunsDateIsPinnedButKeptOutOfTheSystemPrompt(t *testing.T) {
	s, err := Compose(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a, b := s, s
	a.Stamp(time.Date(2026, 12, 2, 18, 2, 45, 0, time.UTC), "America/Chicago")
	b.Stamp(time.Date(2026, 12, 2, 18, 3, 45, 0, time.UTC), "America/Chicago")
	// A prompt cache ends at the system prompt: two runs a minute apart must
	// send the same one.
	if a.System("Write docs.") != b.System("Write docs.") || strings.Contains(a.System("Write docs."), "2026") {
		t.Fatalf("the time is in the system prompt: %q", a.System("Write docs."))
	}
	meta := map[string]string{}
	if err := a.Pin(meta); err != nil {
		t.Fatal(err)
	}
	stored, ok, err := Read(meta)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if want := "This request was made on Wednesday, 2 December 2026 at 12:02 (America/Chicago, UTC-06:00)."; stored.Today() != want {
		t.Fatalf("got %q, want %q", stored.Today(), want)
	}
	a.Stamp(time.Date(2026, 12, 2, 18, 2, 45, 0, time.UTC), "Not/AZone")
	if a.Zone != "UTC" || !strings.Contains(a.Today(), "18:02 (UTC, UTC+00:00)") {
		t.Fatalf("bad zone not UTC: %q", a.Today())
	}
	a.Now = "yesterday"
	if err := a.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("malformed time accepted: %v", err)
	}
	if (Snapshot{Layers: s.Layers, SlackWords: 1}).Today() != "" {
		t.Fatal("a snapshot with no time invented one")
	}
}
