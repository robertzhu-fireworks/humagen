package platform

import (
	"slices"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/alerts"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/operations"
	"github.com/urmzd/humagen/pkg/spec"
)

// openWith is the open alert holding key, if there is one.
func (m *maintained) openWith(key string) (alerts.Alert, bool) {
	m.t.Helper()
	for _, a := range mustRead(m.p.Alerts.Alerts(suggesting)) {
		if a.Rule == key && a.Open() {
			return a, true
		}
	}
	return alerts.Alert{}, false
}

// setClock moves the test's clock to at.
func (m *maintained) setClock(at time.Time) {
	m.clock.mu.Lock()
	defer m.clock.mu.Unlock()
	m.clock.at = at
}

// madeAt is when an agent's first revision was written.
func (m *maintained) madeAt(agent string) time.Time {
	m.t.Helper()
	r, err := m.p.Catalog().Get(m.t.Context(), suggesting, agent, 1)
	if err != nil {
		m.t.Fatal(err)
	}
	return r.CreatedAt
}

// An agent the workspace made 30 days ago or more that has not run in 30
// days is suggested to its manager, and the suggestion is done once it runs.
// The platform's own agents are never suggested.
func TestAnUnusedAgentIsSuggestedToItsManager(t *testing.T) {
	m := maintainedWorkspace(t, Config{}, "scout")
	m.person("00u-mia", "admin")
	m.manage("scout", "00u-mia")
	key := suggestionKey(spec.SuggestionUnused, "scout")
	m.setClock(m.madeAt("scout").Add(20 * 24 * time.Hour))
	m.pass()
	if a, open := m.openWith(key); open {
		t.Fatalf("an agent 20 days old is suggested: %+v", a)
	}
	m.setClock(m.madeAt("scout").Add(31 * 24 * time.Hour))
	m.pass()
	a, open := m.openWith(key)
	if !open || !slices.Equal(a.Who, []string{"00u-mia"}) || a.Title != "Scout has not run in 30 days" || a.Action != "/agents/scout" || a.Priority != alerts.Low || a.Session != "" {
		t.Fatalf("the unused suggestion = %+v (open %v)", a, open)
	}
	for _, agent := range []string{BuiltinEntry, BuiltinApprover, BuiltinHousekeeper} {
		if _, open := m.openWith(suggestionKey(spec.SuggestionUnused, agent)); open {
			t.Fatalf("the platform's %s is suggested as unused", agent)
		}
	}
	m.answer("scout", "")
	m.pass()
	if _, open := m.openWith(key); open {
		t.Fatal("an agent that ran is still suggested as unused")
	}
}

// An agent that ran 5 times in 30 days with no manager is suggested to
// admins once 2 people may change agents, and setting its manager resolves
// the suggestion at once.
func TestABusyAgentWithNoManagerIsSuggestedToAdmins(t *testing.T) {
	m := maintainedWorkspace(t, Config{}, "scout")
	m.person("00u-ana", "admin")
	key := suggestionKey(spec.SuggestionNoManager, "scout")
	for range busyRuns {
		m.answer("scout", "")
	}
	m.pass()
	if a, open := m.openWith(key); open {
		t.Fatalf("suggested with one person who may change agents: %+v", a)
	}
	m.person("00u-bob", "admin")
	m.pass()
	a, open := m.openWith(key)
	if !open || !slices.Equal(a.Who, []string{"role:admin"}) || a.Title != "Scout has no manager" || a.Body != "5 runs in 30 days." || a.Action != "/agents/scout/control" {
		t.Fatalf("the no-manager suggestion = %+v (open %v)", a, open)
	}
	ana := auth.Principal{Subject: "00u-ana", Tenant: suggesting, Kind: auth.User, Roles: []auth.Role{auth.Admin}}
	c, err := m.p.Operations.Control(suggesting, "scout")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.p.SetAgentControl(ana, "scout", operations.Control{Manager: "00u-ana"}, c.Version); err != nil {
		t.Fatal(err)
	}
	m.p.WaitMaintenance()
	if _, open := m.openWith(key); open {
		t.Fatal("the suggestion stays open once a manager is set")
	}
}
