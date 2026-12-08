package reposettings

import (
	"fmt"
	"slices"

	"github.com/urmzd/humagen-sdk/agent/projectcontext"
)

// Modes for repository skills. The empty value also offers nothing.
const (
	SkillsOff   = "off"
	SkillsOffer = "offer"
)

// RepoContext is the repository's guidance policy. Its zero value reads no
// instructions and offers no skills. A nil Formats allows every supported
// format, and an empty, non-nil Formats allows none.
type RepoContext struct {
	Instructions bool                    `json:"instructions,omitempty"`
	Skills       string                  `json:"skills,omitempty"`
	Formats      []projectcontext.Format `json:"formats,omitzero"`
}

var contextFormats = []projectcontext.Format{
	projectcontext.FormatAgentsMD, projectcontext.FormatAgentsOverride,
	projectcontext.FormatClaudeMD, projectcontext.FormatClaudeRule, projectcontext.FormatGeminiMD,
	projectcontext.FormatCopilot, projectcontext.FormatCopilotPath,
	projectcontext.FormatCursorRule, projectcontext.FormatCursorRules,
	projectcontext.FormatAgentsSkill, projectcontext.FormatClaudeSkill, projectcontext.FormatCopilotSkill,
	projectcontext.FormatGeminiSkill, projectcontext.FormatCodexSkill,
	projectcontext.FormatClaudeCommand, projectcontext.FormatGeminiCommand,
}

// Enabled reports whether the settings turn on instructions or skills.
func (c *RepoContext) Enabled() bool {
	return c != nil && (c.Instructions || c.Skills == SkillsOffer)
}

// Clone makes an independent copy, preserving an explicitly empty allowlist.
func (c *RepoContext) Clone() *RepoContext {
	if c == nil {
		return nil
	}
	out := *c
	out.Formats = slices.Clone(c.Formats)
	return &out
}

// Validate checks the skills mode and the allowlist.
func (c *RepoContext) Validate() error {
	if c == nil {
		return nil
	}
	if c.Skills != "" && c.Skills != SkillsOff && c.Skills != SkillsOffer {
		return fmt.Errorf("repo_context.skills must be %q or %q", SkillsOff, SkillsOffer)
	}
	if len(c.Formats) > len(contextFormats) {
		return fmt.Errorf("repo_context.formats accepts at most %d formats", len(contextFormats))
	}
	for i, f := range c.Formats {
		if !slices.Contains(contextFormats, f) || slices.Contains(c.Formats[:i], f) {
			return fmt.Errorf("repo_context.formats includes an unknown or repeated format %q", f)
		}
	}
	return nil
}

// DiscoveryFormats applies the repository's format allowlist and the kinds
// of guidance it enabled. A Cursor rule may be either kind.
func (c RepoContext) DiscoveryFormats() []projectcontext.Format {
	var out []projectcontext.Format
	for _, f := range contextFormats {
		if c.Formats != nil && !slices.Contains(c.Formats, f) {
			continue
		}
		switch f {
		case projectcontext.FormatAgentsSkill, projectcontext.FormatClaudeSkill,
			projectcontext.FormatCopilotSkill, projectcontext.FormatGeminiSkill,
			projectcontext.FormatCodexSkill, projectcontext.FormatClaudeCommand, projectcontext.FormatGeminiCommand:
			if c.Skills == SkillsOffer {
				out = append(out, f)
			}
		case projectcontext.FormatCursorRule:
			if c.Enabled() {
				out = append(out, f)
			}
		default:
			if c.Instructions {
				out = append(out, f)
			}
		}
	}
	return out
}
