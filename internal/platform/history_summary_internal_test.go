package platform

import (
	"fmt"
	"testing"

	"github.com/urmzd/humagen/pkg/threads"
)

// Each branch of a conversation is answered with its own summary: one kept
// for another branch, whose turns this branch does not hold, is not used, so
// answering two branches in turn does not make either again.
func TestEachBranchKeepsItsOwnSummary(t *testing.T) {
	turn := func(id string) threads.Turn { return threads.MessageTurn(threads.Message{ID: id, Text: id}) }
	var trunk []threads.Turn
	for i := 1; i <= 4; i++ {
		trunk = append(trunk, turn(fmt.Sprintf("m-%d", i)))
	}
	a := append(append([]threads.Turn{}, trunk...), turn("m-5"), turn("m-6"))
	b := append(append([]threads.Turn{}, trunk...), turn("m-7"), turn("m-8"))
	rec := historyRecord{Branches: []branchSummary{
		{HistorySummary: threads.HistorySummary{Through: "m-6", Turns: 6, Text: "branch a"}},
		{HistorySummary: threads.HistorySummary{Through: "m-8", Turns: 6, Text: "branch b"}},
		{HistorySummary: threads.HistorySummary{Through: "m-2", Turns: 2, Text: "the trunk"}},
	}}
	if got := rec.bestFor(append(a, turn("m-9"))); got.Text != "branch a" {
		t.Fatalf("branch a is answered with %q", got.Text)
	}
	if got := rec.bestFor(append(b, turn("m-10"))); got.Text != "branch b" {
		t.Fatalf("branch b is answered with %q", got.Text)
	}
	if got := rec.bestFor(trunk); got.Text != "the trunk" {
		t.Fatalf("the trunk is answered with %q", got.Text)
	}
}
