package slackapp

import "testing"

func TestNoneEmbedded(t *testing.T) {
	if Embedded() {
		t.Skip("built with embedslack")
	}
	if d, err := Dir(); d != "" || err != nil {
		t.Fatalf("Dir() = %q, %v; want empty", d, err)
	}
}
