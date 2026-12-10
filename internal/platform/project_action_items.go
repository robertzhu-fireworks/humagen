package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/operations"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/runs"
)

// ProjectActionItems pages through the project's source threads, most recently
// active first. The assignment ledger holds each dispatched item's state.
type ProjectActionItems struct {
	Items []ProjectActionItem `json:"items"`
	Next  string              `json:"next"`
}

type ProjectActionItem struct {
	ID        string               `json:"id"`
	SourceRun string               `json:"source_run"`
	Thread    string               `json:"thread"`
	Title     string               `json:"title"`
	Text      string               `json:"text"`
	Agent     string               `json:"agent,omitempty"`
	State     operations.WorkState `json:"state,omitempty"`
	RunStatus runs.Status          `json:"run_status,omitempty"`
	CanStart  bool                 `json:"can_start"`
	// Proposed says the agent proposed it among further follow-ups
	// (next_actions), beside the one next action it recorded.
	Proposed bool `json:"proposed,omitempty"`
}

// actionsOf are the action items a run recorded: its next action first, then
// the further follow-ups it proposed (at most runs.MaxNextActions), each once.
func actionsOf(run runs.Run) []ProjectActionItem {
	if run.Status != runs.Completed || run.Outcome == nil || IsEvaluation(run) ||
		run.Origin == runs.OriginSystem || wire.Meta(run.Tag())[metaAssignment] != "" {
		return nil
	}
	var out []ProjectActionItem
	seen := map[string]bool{}
	add := func(text string, proposed bool) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		// Repeating the same next action in a thread keeps its assignment.
		sum := sha256.Sum256([]byte(run.Project + "\x00" + run.Thread + "\x00" + strings.Join(strings.Fields(text), " ")))
		id := "project-action-" + hex.EncodeToString(sum[:16])
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, ProjectActionItem{ID: id, Text: text, Thread: run.Thread, SourceRun: run.ID, Proposed: proposed})
	}
	add(run.Outcome.NextAction, false)
	for i, text := range run.Outcome.NextActions {
		if i == runs.MaxNextActions {
			break
		}
		add(text, true)
	}
	return out
}

func (p *Platform) ProjectActions(who auth.Principal, project, before string) (ProjectActionItems, error) {
	project = projects.NameOf(project)
	seer := p.Seer(who).Snapshot()
	if !who.Can(auth.ProjectsRead) || !who.Can(auth.RunsRead) || !p.HasProject(who.Tenant, project) || !seer.Project(project) {
		return ProjectActionItems{}, projects.ErrNotFound
	}
	recs, next, err := p.threadPage(who.Tenant, runs.ThreadQuery{Projects: []string{project}, Before: before, Limit: 24}, seer, nil)
	if err != nil {
		return ProjectActionItems{}, err
	}
	ids := make([]string, len(recs))
	for i, th := range recs {
		ids[i] = th.ID
	}
	turns, err := p.Runs.Conversations(who.Tenant, ids)
	if err != nil {
		return ProjectActionItems{}, err
	}
	out := ProjectActionItems{Items: []ProjectActionItem{}, Next: next}
	for _, th := range recs {
		canPost := who.Can(auth.RunsWrite) && p.MayPost(who, Place{Project: project, Thread: th.ID}) == nil
		list := turns[th.ID]
		seen := map[string]bool{}
		for i := len(list) - 1; i >= 0; i-- {
			run := list[i]
			if !seer.Run(run) {
				continue
			}
			shown := p.ShownRun(who.Tenant, run)
			for _, item := range actionsOf(shown) {
				if seen[item.ID] {
					continue
				}
				seen[item.ID] = true
				item.Title = th.Title
				if item.Title == "" {
					item.Title = shown.Text
				}
				item.CanStart = canPost
				if assigned, ok, err := p.Operations.Assignment(who.Tenant, item.ID); err != nil {
					return ProjectActionItems{}, err
				} else if ok {
					item = p.projectActionStatus(who, item, assigned)
				}
				out.Items = append(out.Items, item)
			}
		}
	}
	return out, nil
}

func (p *Platform) projectActionStatus(who auth.Principal, item ProjectActionItem, a operations.Assignment) ProjectActionItem {
	item.State = a.State
	item.CanStart = item.CanStart && (a.Owner == who.Subject || who.Can(auth.ProjectsGovern)) &&
		(a.State == operations.Accepted || a.State == operations.Requested || a.State == operations.Blocked)
	if p.SeesAssignment(who, a) {
		item.Agent = a.Agent
		if run, err := p.Runs.Get(who.Tenant, a.RunID); err == nil && p.Seer(who).Run(run) {
			item.RunStatus = run.Status
		}
	} else {
		item.CanStart = false
	}
	return item
}

// StartProjectAction converts a recorded next action to a manual assignment
// in the same thread. The deterministic ID prevents duplicate assignments.
// itemID names which of the run's items; empty is its next action.
func (p *Platform) StartProjectAction(ctx context.Context, who auth.Principal, project, source, itemID, agent string) (ProjectActionItem, error) {
	project = projects.NameOf(project)
	sourceRun, err := p.Runs.Get(who.Tenant, source)
	if err != nil || !who.Can(auth.ProjectsRead) || !who.Can(auth.RunsRead) ||
		!p.Seer(who).Run(sourceRun) || !who.Can(auth.RunsWrite) {
		return ProjectActionItem{}, operations.ErrNotFound
	}
	if sourceRun.Thread == "" {
		return ProjectActionItem{}, operations.ErrNotFound
	}
	th, err := p.Threads.Get(who.Tenant, sourceRun.Thread)
	if err != nil || th.Project != project || th.Archive != nil {
		return ProjectActionItem{}, operations.ErrNotFound
	}
	shown := shownRun(sourceRun, th, nil)
	var item ProjectActionItem
	ok := false
	for _, each := range actionsOf(shown) {
		if itemID == "" && !each.Proposed || each.ID == itemID {
			item, ok = each, true
			break
		}
	}
	if !ok {
		return ProjectActionItem{}, operations.ErrNotFound
	}
	if err := p.MayPost(who, Place{Project: project, Thread: th.ID}); err != nil {
		return ProjectActionItem{}, err
	}
	item.Title = th.Title
	if item.Title == "" {
		item.Title = shown.Text
	}
	item.CanStart = true
	agent = wire.NormalizeName(agent)
	a, exists, err := p.Operations.Assignment(who.Tenant, item.ID)
	if err != nil {
		return ProjectActionItem{}, err
	}
	if !exists {
		a, err = p.SetAssignment(ctx, who, operations.Assignment{
			ID: item.ID, Agent: agent, Project: project, Thread: item.Thread, Owner: who.Subject,
			Goal: item.Text, DoneWhen: "Complete the requested next action and report the result.",
			State: operations.Requested, Trigger: operations.ManualTrigger,
		}, 0)
		if errors.Is(err, operations.ErrConflict) {
			a, err = p.Assignment(who, item.ID)
		}
		if err != nil {
			return ProjectActionItem{}, err
		}
	}
	if a.Agent != agent || a.Project != project || a.Thread != item.Thread ||
		strings.Join(strings.Fields(a.Goal), " ") != strings.Join(strings.Fields(item.Text), " ") {
		return ProjectActionItem{}, operations.ErrConflict
	}
	if !p.SeesAssignment(who, a) {
		return ProjectActionItem{}, operations.ErrNotFound
	}
	if a.State != operations.Result {
		if _, err := p.RunAssignment(ctx, who, a.ID); err != nil {
			return ProjectActionItem{}, err
		}
		a, err = p.Assignment(who, a.ID)
		if err != nil {
			return ProjectActionItem{}, err
		}
	}
	return p.projectActionStatus(who, item, a), nil
}
