package platform

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/join"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/threads"
)

// Skill suggestions. A message that names no skill may still fit one. A
// person who turned suggestions on (prefs.Personal.SuggestSkills, off by
// default) is offered the published skills that match what they are typing,
// at most MaxSkillSuggestions, found as join.Search finds agents: BM25 over
// each skill's name, description and instructions. A suggestion is only
// offered: the console writes the skill into the message when the person
// picks it, and nothing is pinned on a run unless the message names it.
//
// An agent that may load skills (use_skill and skills.loadable) answering
// such a person's message that names no skill is told the same shortlist,
// narrowed to the skills it may load, as hints ahead of the message. It
// loads one only by calling use_skill, which checks the load as it checks
// any other.

// MaxSkillSuggestions bounds the skills suggested for one message.
const MaxSkillSuggestions = join.Shortlist

// MaxSuggestText bounds the draft skills are suggested for, in characters.
const MaxSuggestText = 4000

// SkillSuggestions is what a person is offered for a draft: whether they
// turned suggestions on, and the skills that may fit it, best first.
type SkillSuggestions struct {
	Enabled bool                `json:"enabled"`
	Skills  []projects.SkillRef `json:"skills"`
}

// SuggestSkills is the skills who may name in a message posted in project
// that match text, when who turned suggestions on: none when text already
// names a skill, and none for anyone but a person.
func (p *Platform) SuggestSkills(who auth.Principal, project, text string) (SkillSuggestions, error) {
	out := SkillSuggestions{Skills: []projects.SkillRef{}}
	if utf8.RuneCountInString(text) > MaxSuggestText {
		return out, fmt.Errorf("%w: a draft is searched for skills up to %d characters", threads.ErrInvalid, MaxSuggestText)
	}
	person := humanSubject(who)
	if person == "" || !p.suggestsSkills(who.Tenant, person) {
		return out, nil
	}
	out.Enabled = true
	for _, m := range p.skillMatches(who.Tenant, project, person, text, nil) {
		out.Skills = append(out.Skills, projects.SkillRef{Name: m.Name, Description: m.Description, From: m.from})
	}
	return out, nil
}

// suggestsSkills reports whether person turned skill suggestions on.
func (p *Platform) suggestsSkills(tenant, person string) bool {
	pref, err := p.Prefs.Get(tenant, person)
	return err == nil && pref.Personal.SuggestSkills
}

// skillMatch is a skill search found for a message.
type skillMatch struct {
	join.Match
	from string
}

// skillMatches is the skills of project's chain and person's own that match
// text, best first, at most MaxSkillSuggestions, each a strong match
// (join.Match.Strong): a word of its name or description, or two words.
// allow, when given, keeps only the skills it allows. A text that names a
// skill already, or does not read, matches none.
func (p *Platform) skillMatches(tenant, project, person, text string, allow func(string) bool) []skillMatch {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	named, err := threads.ParseSkills(text, tagLookup{p: p, tenant: tenant, tree: p.Projects.Tree(tenant), project: project, person: person, console: true})
	if err != nil || slices.ContainsFunc(named, func(m threads.Mention) bool { return m.Kind == threads.Skill }) {
		return nil
	}
	var cs []join.Candidate
	from := map[string]string{}
	for _, ref := range p.AvailableSkills(tenant, project, person) {
		if allow != nil && !allow(ref.Name) {
			continue
		}
		skill, ok := p.librarySkill(tenant, project, person, ref.Name)
		if !ok {
			continue
		}
		cs = append(cs, join.Candidate{Name: skill.Name, Description: skill.Description, Prompt: skill.Instructions})
		from[skill.Name] = ref.From
	}
	var out []skillMatch
	for _, m := range join.Search(cs, text, MaxSkillSuggestions) {
		if m.Strong {
			out = append(out, skillMatch{Match: m, from: from[m.Name]})
		}
	}
	return out
}

// skillHintsFor is what an agent answering a message that names no skill is
// told of the skills that may fit it: the ones it may load, for a person
// who turned suggestions on. "" for an agent that loads no skill, a message
// that names one, and anyone else.
func (p *Platform) skillHintsFor(ctx context.Context, tenant, project, agent, person, text string, named bool) string {
	if named || person == "" || !p.suggestsSkills(tenant, person) {
		return ""
	}
	rev, err := p.Catalog().Get(ctx, tenant, agent, 0)
	if err != nil || rev.Spec.Skills == nil || !slices.Contains(rev.Spec.Tools, ToolUseSkill) {
		return ""
	}
	found := p.skillMatches(tenant, project, person, text, rev.Spec.Loads)
	if len(found) == 0 {
		return ""
	}
	return skillHints(found)
}

// skillHints is the skills block an agent is given with a message.
func skillHints(found []skillMatch) string {
	var b strings.Builder
	b.WriteString("<skills>\nSkills that may fit this message, best first. Load one with " + ToolUseSkill + " only when it helps; none is loaded unless you call it:\n")
	for _, m := range found {
		line := "- " + m.Name
		if d := strings.Join(strings.Fields(m.Description), " "); d != "" {
			line += ": " + clip(d, maxSkillLine)
		}
		fmt.Fprintf(&b, "%s (matched %s)\n", line, strings.Join(m.Terms, ", "))
	}
	b.WriteString("</skills>")
	return b.String()
}
