package wire

import (
	"encoding/json"
	"fmt"

	"github.com/urmzd/humagen/internal/repoguidance"
)

const MetaRepositoryGuidance = "_humagen.repository_guidance"

// RepositoryGuidance is decided at admission. Only identity, the host's
// selection, and a blob checksum go on the trigger.
type RepositoryGuidance struct {
	Pin           repoguidance.Pin `json:"pin"`
	Instructions  bool             `json:"instructions,omitempty"`
	Skills        bool             `json:"skills,omitempty"`
	Review        bool             `json:"review,omitempty"`
	Paths         []string         `json:"paths,omitempty"`
	Policy        string           `json:"policy,omitempty"`
	SubjectCommit string           `json:"subject_commit,omitempty"`
	Unavailable   bool             `json:"unavailable,omitempty"`
}

func (g RepositoryGuidance) Encode() (string, error) {
	b, err := json.Marshal(g)
	return string(b), err
}

func DecodeRepositoryGuidance(raw string) (RepositoryGuidance, error) {
	const maxPinBytes = 256 << 10
	var guidance RepositoryGuidance
	if len(raw) > maxPinBytes {
		return guidance, fmt.Errorf("repository guidance: admission pin is too large")
	}
	if err := json.Unmarshal([]byte(raw), &guidance); err != nil {
		return guidance, fmt.Errorf("repository guidance: decode admission pin: %w", err)
	}
	return guidance, nil
}
