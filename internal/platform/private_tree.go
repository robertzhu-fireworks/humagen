package platform

import (
	"errors"
	"fmt"
	"slices"

	saigetypes "github.com/urmzd/saige/agent/types"
	"github.com/urmzd/saige/flow/runtime"

	"github.com/urmzd/humagen/internal/legacy"
	"github.com/urmzd/humagen/pkg/operations"
	"github.com/urmzd/humagen/pkg/runs"
)

// What a run read with a person's own account (their plugins, a source
// searched as them) stays with that person. Nothing stops a prompt injected
// into what was read from asking the agent to send it on, so once a run, an
// earlier turn of its conversation or a run that called it has used such a
// tool (UsesPrivateContext), every tool that sends what it is given out of
// the run waits for that person, who sees the call's arguments. A tool that
// also needs someone else's approval is refused instead, since asking them
// would show them what was read. A run such a tree calls carries the mark
// from admission, so its own outbound tools, its answers, memory and
// deliveries are held the same way.

// leavesAlways are the tools that send what they are given out of the run
// whatever their category: the public web, the shell (which may reach the
// network), and saving an agent, whose instructions others read.
var leavesAlways = []string{ToolWebSearch, ToolWebFetch, ToolShell, ToolSaveAgent}

// staysInTheRun are the tools outside reads and file writes that keep what
// they are given inside the run, or give it only to the person: they read,
// record the run's own outcome, or tell or ask the person.
var staysInTheRun = []string{ToolMemorySearch, ToolBackgroundList, ToolReadEvals, ToolProjectChanges, ToolOutcome, ToolConnections, ToolNotify, toolAskPerson}

// leavesTheRun reports whether a call of the tool may carry what it is given
// out of the run: to another agent, the web, a message, a publication, the
// shell, new background work or a schedule, an agent's or the workspace's
// instructions, or a tool the registry does not know, such as a tool
// provider's. The person's own plugin does not count: its writes already
// wait for that person.
func (t *operationTool) leavesTheRun() bool {
	if t.ActsForPerson() {
		return false
	}
	name := t.decl.Name
	if name == "" {
		name = t.Definition().Name
	}
	name = legacy.ToolName(name)
	switch {
	case slices.Contains(leavesAlways, name):
		return true
	case slices.Contains(staysInTheRun, name):
		return false
	}
	switch t.decl.Category {
	case operations.ReadContext, operations.WriteFiles:
		return false
	}
	return true
}

// privateTree reports whether a run carries a person's private context:
// it, any turn whose words it is sent (turnsBefore), or a run that called
// it, used a tool acting with a person's own account. person is whom the
// tree acts for, its root's person, who alone may let anything out. What
// cannot be read counts as private, for nobody, except a run the index does
// not hold at all: it read nothing with anyone's account, since a tool that
// acts with one marks its run first and is refused when that run cannot be
// found (MarkPrivateContext).
func (p *Platform) privateTree(tenant, runID string) (person string, private bool) {
	run, err := p.Runs.Get(tenant, runID)
	if errors.Is(err, runs.ErrNotFound) {
		return "", false
	}
	if err != nil {
		return nobody, true
	}
	cur := run
	for range run.Depth + 1 {
		if !private {
			if cur.UsesPrivateContext() {
				private = true
			} else if path, known, err := p.turnsBefore(cur); err != nil || !known {
				private = true
			} else if slices.ContainsFunc(path, runs.Run.UsesPrivateContext) {
				private = true
			}
		}
		if cur.Parent == "" {
			break
		}
		parent, err := p.Runs.Get(tenant, cur.Parent)
		if err != nil {
			return nobody, true
		}
		cur = parent
	}
	if !private {
		return "", false
	}
	if cur.Parent != "" {
		return nobody, true
	}
	if person = personOf(cur.Actor); person == "" {
		return nobody, true
	}
	return person, true
}

// privatePrompt asks the person to let a call out of a run that read with
// their account, naming the agent it would brief when it is a call.
func privatePrompt(req runtime.Request, tool string, c saigetypes.ToolCallPart) string {
	if legacy.ToolName(tool) == ToolAgent {
		if callee, _ := c.Arguments["agent"].(string); callee != "" {
			return fmt.Sprintf("This conversation read your own accounts. Allow %s to send this brief to %s?", req.Agent(), callee)
		}
	}
	return fmt.Sprintf("This conversation read your own accounts. Allow %s to use %s with it?", req.Agent(), tool)
}

// privateRefusal is what the model is told when a call out of a private
// tree was not let through.
func privateRefusal(name string) string {
	return fmt.Sprintf("this conversation read %s's own accounts, so a call that sends anything out of it needs %s's approval, and one that needs anyone else's is refused; tell %s, who can start a conversation that has not used their accounts", name, name, name)
}
