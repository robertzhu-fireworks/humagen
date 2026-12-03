// Package orchestration describes bounded workflows stored with an agent revision.
package orchestration

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	ToolName = "run_workflow"

	MaxWorkflows = 8
	MaxNodes     = 8
	MaxMembers   = 8
	MaxSteps     = 8
	MaxName      = 48
	MaxBrief     = 2000
	MaxInput     = 8000
	MaxAnswer    = 4000
)

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// Workflow has either a graph or a swarm. Its members still need ordinary
// spawn grants and must admit calls from the agent that owns it.
type Workflow struct {
	Name  string `json:"name"`
	Graph []Node `json:"graph,omitempty"`
	Swarm *Swarm `json:"swarm,omitempty"`
}

// Node asks one agent to complete one step. After names the nodes whose
// available answers it receives. When optionally gates the node on one of them.
type Node struct {
	ID    string     `json:"id"`
	Agent string     `json:"agent"`
	Brief string     `json:"brief"`
	After []string   `json:"after,omitempty"`
	When  *Condition `json:"when,omitempty"`
}

// Condition compares the trimmed plain text returned by a predecessor.
type Condition struct {
	Node   string `json:"node"`
	Equals string `json:"equals"`
}

// Swarm starts at Entry. A member may finish or nominate another member.
// The host decides whether to honor the nomination.
type Swarm struct {
	Members  []string `json:"members"`
	Entry    string   `json:"entry"`
	MaxSteps int      `json:"max_steps"`
}

// Clone keeps the nested fields of a pinned definition independent of callers.
func Clone(in []Workflow) []Workflow {
	out := slices.Clone(in)
	for i := range out {
		w := &out[i]
		w.Graph = slices.Clone(w.Graph)
		for j := range w.Graph {
			n := &w.Graph[j]
			n.After = slices.Clone(n.After)
			if n.When != nil {
				c := *n.When
				n.When = &c
			}
		}
		if w.Swarm != nil {
			s := *w.Swarm
			s.Members = slices.Clone(s.Members)
			w.Swarm = &s
		}
	}
	return out
}

func validName(name string) bool { return len(name) <= MaxName && namePattern.MatchString(name) }

// Validate checks definitions against the owning agent and its pinned spawn list.
func Validate(workflows []Workflow, owner string, spawn []string) error {
	if len(workflows) > MaxWorkflows {
		return fmt.Errorf("at most %d workflows may be defined", MaxWorkflows)
	}
	seen := make(map[string]bool, len(workflows))
	granted := func(agent string) bool { return agent != "" && agent != owner && slices.Contains(spawn, agent) }
	for _, w := range workflows {
		if !validName(w.Name) || seen[w.Name] {
			return fmt.Errorf("invalid or repeated workflow name %q", w.Name)
		}
		seen[w.Name] = true
		var err error
		switch {
		case (w.Graph == nil) == (w.Swarm == nil):
			err = fmt.Errorf("define exactly one graph or swarm")
		case w.Swarm != nil:
			err = w.Swarm.validate(granted)
		default:
			_, err = Waves(w.Graph)
			if err == nil {
				for _, n := range w.Graph {
					if !granted(n.Agent) {
						err = fmt.Errorf("node %q names an agent outside the permitted spawn list", n.ID)
						break
					}
				}
			}
		}
		if err != nil {
			return fmt.Errorf("workflow %q: %w", w.Name, err)
		}
	}
	return nil
}

func (s Swarm) validate(granted func(string) bool) error {
	if len(s.Members) == 0 || len(s.Members) > MaxMembers || !slices.Contains(s.Members, s.Entry) {
		return fmt.Errorf("a swarm needs 1 to %d members and an entry in the list", MaxMembers)
	}
	if s.MaxSteps < 1 || s.MaxSteps > MaxSteps {
		return fmt.Errorf("swarm max_steps must be 1 to %d", MaxSteps)
	}
	seen := make(map[string]bool, len(s.Members))
	for _, agent := range s.Members {
		if !granted(agent) || seen[agent] {
			return fmt.Errorf("invalid, ungranted or repeated swarm member %q", agent)
		}
		seen[agent] = true
	}
	return nil
}

// Waves orders a graph into groups that can start concurrently, preserving
// declaration order within a wave so replay starts children in the same order.
func Waves(nodes []Node) ([][]Node, error) {
	if len(nodes) == 0 || len(nodes) > MaxNodes {
		return nil, fmt.Errorf("a graph needs 1 to %d nodes", MaxNodes)
	}
	known := make(map[string]bool, len(nodes))
	for _, n := range nodes {
		if !validName(n.ID) || known[n.ID] {
			return nil, fmt.Errorf("invalid or repeated graph node id %q", n.ID)
		}
		if strings.TrimSpace(n.Brief) == "" || len(n.Brief) > MaxBrief {
			return nil, fmt.Errorf("node %q needs a brief up to %d bytes", n.ID, MaxBrief)
		}
		known[n.ID] = true
	}
	for _, n := range nodes {
		if len(n.After) >= len(nodes) {
			return nil, fmt.Errorf("node %q has too many dependencies", n.ID)
		}
		seen := make(map[string]bool, len(n.After))
		for _, id := range n.After {
			if !known[id] || id == n.ID || seen[id] {
				return nil, fmt.Errorf("node %q has invalid dependency %q", n.ID, id)
			}
			seen[id] = true
		}
		if n.When != nil && (!seen[n.When.Node] || len(n.When.Equals) > MaxAnswer) {
			return nil, fmt.Errorf("node %q needs a bounded condition on a direct dependency", n.ID)
		}
	}
	picked := make(map[string]bool, len(nodes))
	var waves [][]Node
	for len(picked) < len(nodes) {
		var ready []Node
		for _, n := range nodes {
			if !picked[n.ID] && !slices.ContainsFunc(n.After, func(id string) bool { return !picked[id] }) {
				ready = append(ready, n)
			}
		}
		if len(ready) == 0 {
			return nil, fmt.Errorf("graph dependencies contain a cycle")
		}
		for _, n := range ready {
			picked[n.ID] = true
		}
		waves = append(waves, ready)
	}
	return waves, nil
}
