package wire

import (
	saigetypes "github.com/urmzd/saige/agent/types"
	"github.com/urmzd/saige/flow/event"
	saigejournal "github.com/urmzd/saige/flow/journal"
)

// RepositoryContextOf reads a run's repository guidance from either journal
// format. The typed record must be an internal system message of this run.
func RepositoryContextOf(e event.Envelope) (event.ContextLoaded, bool, error) {
	switch b := e.Data.(type) {
	case event.ContextLoaded:
		return b, true, nil
	case event.Message:
		if len(b.Parent) != 0 || !b.Internal() || b.Role != string(saigetypes.RoleSystem) {
			break
		}
		m, err := saigejournal.DecodeMessage(b)
		if err != nil {
			return event.ContextLoaded{}, false, err
		}
		for _, c := range saigetypes.Each[saigetypes.RepositoryContextPart](m) {
			out := event.ContextLoaded{
				Repository: c.Repository, Ref: c.Ref, Digest: c.Digest, OfferedSkills: c.OfferedSkills,
				Files: make([]event.ContextFile, 0, len(c.Files)),
			}
			for _, f := range c.Files {
				out.Files = append(out.Files, event.ContextFile(f))
			}
			return out, true, nil
		}
	}
	return event.ContextLoaded{}, false, nil
}
