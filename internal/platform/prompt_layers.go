package platform

import (
	"encoding/json"
	"maps"
	"unicode/utf8"

	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/prompts"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/saige/flow/event"
	"github.com/urmzd/saige/flow/runtime"
)

func (p *Platform) promptLayers(tenant, project string) (prompts.Snapshot, error) {
	settings, err := p.settings.get(tenant)
	if err != nil {
		return prompts.Snapshot{}, err
	}
	tree := p.Projects.Tree(tenant)
	var layers []prompts.Layer
	for _, l := range instructionLayers(tree.Chain(project), settings.WorkspaceName) {
		kind := "project"
		if l.From == "" {
			kind = "workspace"
		}
		layers = append(layers, prompts.NewLayer(kind, l.From, l.Text))
	}
	return prompts.Compose(settings.Prompts, layers)
}

// pinPromptLayers replaces caller-supplied pins at the admission boundary.
// It stamps the run with the time it was accepted, so the model knows today's
// date. The zone is the asking person's only where they alone read the answer
// (personalReaches), as with their briefing; elsewhere it is UTC, so a shared
// room is not told where one person lives. An eval's pinned prefix gets no
// time, which keeps its runs deterministic.
func (p *Platform) pinPromptLayers(tag event.Envelope, project, person string) (event.Envelope, error) {
	snapshot, err := p.promptLayers(tag.Tenant, project)
	// A run its GitHub client raised on a repository is also given the
	// repository's instructions, last, so they are the nearest to the work.
	if l, ok := p.repositoryLayer(tag); ok && err == nil {
		snapshot.Layers = append(snapshot.Layers, l)
		err = snapshot.Validate()
	}
	if wire.Origin(tag) == OriginEval && wire.Meta(tag)[metaEvalPrefix] != "" {
		snapshot = prompts.Snapshot{}
		err = json.Unmarshal([]byte(wire.Meta(tag)[metaEvalPrefix]), &snapshot)
		if err == nil {
			err = snapshot.Validate()
		}
	} else if err == nil {
		zone := "UTC"
		if p.personalReaches(tag.Tenant, project, wire.Meta(tag)[runs.MetaThread], person) {
			zone = p.personTimezone(tag.Tenant, person)
		}
		snapshot.Stamp(p.now(), zone)
	}
	if err != nil {
		return tag, err
	}
	wire.EditMeta(&tag, func(meta map[string]string) { err = snapshot.Pin(meta); delete(meta, metaEvalPrefix) })
	return tag, err
}

// personTimezone is the zone a person set in their preferences, or UTC.
func (p *Platform) personTimezone(tenant, person string) string {
	if person == "" || p.Prefs == nil {
		return "UTC"
	}
	pref, err := p.Prefs.Get(tenant, person)
	if err != nil {
		return "UTC"
	}
	return pref.Personal.Timezone
}

func withPromptLayers(req runtime.Request) (runtime.Request, error) {
	snapshot, ok, err := prompts.Read(req.Meta)
	if err != nil || !ok {
		return req, err
	}
	req.Definition.Spec.SystemPrompt = snapshot.System(req.Definition.Spec.SystemPrompt)
	// The run's time goes ahead of the request for this turn only: after
	// every prompt cache breakpoint, and never into the transcript.
	if today := snapshot.Today(); today != "" {
		if req.Ephemeral != "" {
			today += "\n\n" + req.Ephemeral
		}
		req.Ephemeral = today
	}
	// Private pins are provenance, not additional text for the model.
	req.Meta = maps.Clone(req.Meta)
	delete(req.Meta, prompts.MetaSnapshot)
	return req, nil
}

func promptPreview(l prompts.Layer) ContextLayer {
	return ContextLayer{Kind: l.Kind + "_instructions", From: l.From, Text: l.Text, Version: l.Version, Budget: prompts.MaxLayerChars, Used: utf8.RuneCountInString(l.Text), Sent: true, Unit: "characters"}
}
