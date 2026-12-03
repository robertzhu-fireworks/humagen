package orchestration

import "testing"

func TestValidateRejectsWorkflowsThatWouldEscapeTheirBounds(t *testing.T) {
	tests := []struct {
		name string
		plan Workflow
	}{
		{"cycle", Workflow{Graph: []Node{
			{ID: "collect", Agent: "first", Brief: "Collect", After: []string{"summarize"}},
			{ID: "summarize", Agent: "second", Brief: "Summarize", After: []string{"collect"}},
		}}},
		{"condition on non-dependency", Workflow{Graph: []Node{
			{ID: "collect", Agent: "first", Brief: "Collect"},
			{ID: "summarize", Agent: "second", Brief: "Summarize", When: &Condition{Node: "collect", Equals: "ready"}},
		}}},
		{"ungranted worker", Workflow{Graph: []Node{{ID: "collect", Agent: "outside", Brief: "Collect"}}}},
		{"ungranted swarm member", Workflow{Swarm: &Swarm{Members: []string{"first", "outside"}, Entry: "first", MaxSteps: 2}}},
		{"self routing", Workflow{Swarm: &Swarm{Members: []string{"lead"}, Entry: "lead", MaxSteps: 2}}},
		{"unbounded swarm", Workflow{Swarm: &Swarm{Members: []string{"first"}, Entry: "first"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.plan.Name = "brief"
			if err := Validate([]Workflow{tt.plan}, "lead", []string{"first", "second", "lead"}); err == nil {
				t.Fatalf("accepted %+v", tt.plan)
			}
		})
	}
}
