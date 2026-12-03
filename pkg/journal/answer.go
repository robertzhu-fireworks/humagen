package journal

import (
	"fmt"
	"slices"
	"strings"

	saigetypes "github.com/urmzd/saige/agent/types"
	"github.com/urmzd/saige/flow/event"
	saigejournal "github.com/urmzd/saige/flow/journal"
)

// RunAnswer reads one run's own assistant text, including a turn still
// streaming. A run can resume after a deployment changes its journal format,
// so each attempt chooses its representation independently.
func (j *Journal) RunAnswer(tenant, run string) (string, error) {
	events, err := j.Events(tenant, []string{run})
	if err != nil {
		return "", err
	}
	var answer strings.Builder
	start := 0
	for end := 1; end < len(events); end++ {
		if startsAnswerAttempt(events[end]) {
			if err := appendAttemptAnswer(&answer, events[start:end]); err != nil {
				return "", err
			}
			start = end
		}
	}
	if err := appendAttemptAnswer(&answer, events[start:]); err != nil {
		return "", err
	}
	return answer.String(), nil
}

func startsAnswerAttempt(e event.Envelope) bool {
	switch e.Type {
	case event.TypeStarted, event.TypeResumed:
		return true
	case event.TypeMessage:
		if m, ok := e.Data.(event.Message); ok && len(m.Parent) == 0 {
			phase, _ := m.Status()
			return phase == "started" || phase == "resumed"
		}
	}
	return false
}

func appendAttemptAnswer(answer *strings.Builder, events []event.Envelope) error {
	modern := slices.ContainsFunc(events, func(e event.Envelope) bool {
		return e.Type == event.TypeMessage || e.Type == event.TypeMessageDelta
	})
	if !modern {
		for _, e := range events {
			if d, ok := e.Data.(event.Text); ok && len(d.Parent) == 0 {
				answer.WriteString(d.Text)
			}
		}
		return nil
	}

	var live strings.Builder
	for _, e := range events {
		switch b := e.Data.(type) {
		case event.Message:
			if len(b.Parent) != 0 || b.Role != string(saigetypes.RoleAssistant) {
				continue
			}
			// The complete assistant message replaces its streamed fragments.
			live.Reset()
			if b.Internal() {
				continue
			}
			m, err := saigejournal.DecodeMessage(b)
			if err != nil {
				return fmt.Errorf("journal: answer for %q at sequence %d: %w", e.Run, e.Seq, err)
			}
			answer.WriteString(saigetypes.TextOf(m))
		case event.MessageDelta:
			if len(b.Parent) != 0 || b.Kind != "part.delta" {
				continue
			}
			d, _, err := saigejournal.DecodeDelta(b)
			if err != nil {
				return fmt.Errorf("journal: answer for %q at sequence %d: %w", e.Run, e.Seq, err)
			}
			if fragment, ok := d.(saigetypes.PartDelta); ok {
				live.WriteString(fragment.Text)
			}
		}
	}
	answer.WriteString(live.String())
	return nil
}
