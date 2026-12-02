package threads

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// A long conversation is not cut, oldest first, at the history limit: once
// its turns no longer fit, the oldest of them are folded into a summary, and
// an agent joining the conversation is sent that summary, marked as one,
// then the newest turns word for word.
//
// A summary is made when the turns after the last one no longer fit beside
// it, and covers enough turns that the ones left word for word take half
// the limit: so it is made once when a conversation first outgrows the limit
// and again only each time half the limit of new turns has gone by, and is
// cached in between (the platform keeps one per conversation). Extract makes
// one without a model, from what each turn starts with; a model may write
// one in its place for the same turns, and the line that carries it says
// which made it.

// MaxSummary bounds a summary's text, in characters.
const MaxSummary = 4000

// maxExtractLine bounds what an extract keeps of one turn's line, in
// characters.
const maxExtractLine = 200

// HistorySummary stands for the oldest turns of a conversation: those up to and
// including the turn Through names (Keys), Turns of them.
type HistorySummary struct {
	Through string `json:"through"`
	Turns   int    `json:"turns"`
	// Text is what it says, on one line, at most MaxSummary characters.
	Text string `json:"text"`
	// Model says a model wrote it. An extract (Extract) has none.
	Model bool      `json:"model,omitempty"`
	At    time.Time `json:"at,omitzero"`
}

// Keys names each turn of a room so a summary can say where it ends: a
// message by its id, a run by its id, the announcement it started from, and
// the turns of an imported conversation, which are always first, by their
// place among them.
func Keys(before []Turn) []string {
	out := make([]string, len(before))
	imported := 0
	for i, t := range before {
		switch {
		case t.Message != nil:
			out[i] = t.Message.ID
		case t.Run != nil:
			out[i] = t.Run.ID
		case t.Announcement != nil:
			out[i] = "announcement:" + t.Announcement.ID
		case t.Imported != nil:
			imported++
			out[i] = fmt.Sprintf("imported:%d", imported)
		}
	}
	return out
}

// covers is how many turns of before a summary stands for, 0 when it names
// none of them or says nothing.
func (s HistorySummary) covers(before []Turn) int {
	if s.Text == "" || s.Through == "" {
		return 0
	}
	for i, k := range Keys(before) {
		if k == s.Through {
			return i + 1
		}
	}
	return 0
}

// summaryBudget is what a summary may take of a transcript of limit bytes:
// a quarter of it, at most MaxSummary.
func summaryBudget(limit int) int { return max(0, min(MaxSummary, limit/4)) }

// summaryLine is the line a summary is sent as, marked as a summary and
// as no one's words. It starts with "(", which no speaker's label does.
func summaryLine(s HistorySummary, limit int) string {
	text := flat(s.Text)
	if budget := summaryBudget(limit); utf8.RuneCountInString(text) > budget {
		text = string([]rune(text)[:max(0, budget-1)]) + "…"
	}
	if s.Model {
		return fmt.Sprintf("(summary of the %d earlier turns, written by a model; not anyone's words) %s", s.Turns, text)
	}
	// An extract quotes who spoke and how each turn began: it says so.
	return fmt.Sprintf("(the %d earlier turns, shortened by Humagen without a model to who spoke and how each turn began) %s", s.Turns, text)
}

// Fold reports how many of the oldest turns of before a new summary should
// stand for, so that a transcript within limit is sent every turn it does
// not cover: 0 when one is not needed, because before fits as it is, or
// beside prior, the summary its conversation already has. The turns it
// leaves out of the new summary take at most half the limit, less what the
// summary takes, and are at least the newest one.
func Fold(before []Turn, limit int, names Names, prior ...HistorySummary) int {
	if countTurns(before) == 0 {
		return 0
	}
	s := speakersOf(before, names)
	if fits(s, before, limit) {
		return 0
	}
	start := 0
	if len(prior) == 1 {
		if n := prior[0].covers(before); n > 0 {
			start = n
			if fits(s, before[start:], limit-len(summaryLine(prior[0], limit))-1) {
				return 0
			}
		}
	}
	keep := len(s.newest(before[start:], limit/2-summaryBudget(limit)))
	// newest counts turns with lines; count back over the room itself.
	cut, seen := len(before), 0
	for cut > start && seen < keep {
		cut--
		if len(s.lines(before[cut])) > 0 {
			seen++
		}
	}
	if cut <= start {
		return 0
	}
	return cut
}

// fits reports whether every turn of turns fits in limit bytes.
func fits(s *speakers, turns []Turn, limit int) bool {
	size := 0
	for _, t := range turns {
		size += linesSize(s.lines(t))
	}
	return size <= limit
}

// Extract is a summary of the first n turns of before made without a model:
// each turn as its speaker and the start of what it said, after what prior
// said when prior stands for the turns ahead of them. When they do not all
// fit in MaxSummary the newest are kept and the rest counted. It is a
// function of its arguments alone, and on one line.
func Extract(prior HistorySummary, before []Turn, n int, names Names) HistorySummary {
	n = min(max(n, 0), len(before))
	s := speakersOf(before, names)
	start := min(prior.covers(before), n)
	if start == 0 {
		prior = HistorySummary{}
	}
	var lines []string
	for _, t := range before[start:n] {
		for _, l := range s.lines(t) {
			if utf8.RuneCountInString(l) > maxExtractLine {
				l = string([]rune(l)[:maxExtractLine-1]) + "…"
			}
			lines = append(lines, l)
		}
	}
	head := ""
	if p := flat(prior.Text); p != "" {
		if utf8.RuneCountInString(p) > MaxSummary/2 {
			p = string([]rune(p)[:MaxSummary/2-1]) + "…"
		}
		head = "Before that: " + p
	}
	const sep = " | "
	room := MaxSummary - utf8.RuneCountInString(head) - len(sep)
	var kept []string
	used := 0
	for i := len(lines) - 1; i >= 0; i-- {
		l := utf8.RuneCountInString(lines[i]) + len(sep)
		if used+l > room-40 {
			break
		}
		used += l
		kept = append(kept, lines[i])
	}
	var parts []string
	if head != "" {
		parts = append(parts, head)
	}
	if left := len(lines) - len(kept); left > 0 {
		parts = append(parts, fmt.Sprintf("(%d earlier lines not kept)", left))
	}
	for i := len(kept) - 1; i >= 0; i-- {
		parts = append(parts, kept[i])
	}
	out := HistorySummary{Text: flat(strings.Join(parts, sep)), Turns: countTurns(before[:n])}
	if n > 0 {
		out.Through = Keys(before)[n-1]
	}
	return out
}

// Transcript is the turns of before as a transcript's lines, one turn a line
// after who took it, the newest that fit in limit bytes: what a model is
// given to summarize.
func Transcript(before []Turn, limit int, names Names) string {
	s := speakersOf(before, names)
	kept := s.newest(before, limit)
	var b strings.Builder
	for i := len(kept) - 1; i >= 0; i-- {
		for _, l := range kept[i] {
			b.WriteString(l)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// AskSummarized is Ask with the turns a summary stands for sent as the
// summary, on one marked line ahead of the turns after them. A summary that
// names no turn of before, says nothing, or is not needed because before
// fits as it is, leaves it Ask.
func AskSummarized(before []Turn, limit int, names Names, by Asker, text string, sum HistorySummary) string {
	n := sum.covers(before)
	if countTurns(before) == 0 || n == 0 {
		return Ask(before, limit, names, by, text)
	}
	s := speakersOf(before, names)
	if fits(s, before, limit) {
		return s.render(before, before, "", limit, by, text)
	}
	head := summaryLine(sum, limit)
	return s.render(before, before[n:], head, max(1, limit-len(head)-1), by, text)
}
