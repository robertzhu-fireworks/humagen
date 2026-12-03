package spec

import "testing"

func TestA2ABindingRequiresAnExplicitSecureTarget(t *testing.T) {
	good := A2A{Tenant: "acme", MachineSubject: "svc-a2a", Agent: "helper", Project: "Partner Work"}
	const origin = "https://agents.example.com"
	if err := (A2A{}).Check("", "dev"); err != nil {
		t.Fatalf("disabled A2A: %v", err)
	}
	if err := good.Check(origin, "oidc"); err != nil {
		t.Fatalf("valid A2A binding: %v", err)
	}
	for _, tc := range []struct {
		name, url, auth string
		binding         A2A
	}{
		{"insecure", "http://agents.example.com", "oidc", good},
		{"credentialed", "https://user@agents.example.com", "oidc", good},
		{"path", origin + "/some/path", "oidc", good},
		{"query", origin + "?", "oidc", good},
		{"dev auth", origin, "dev", good},
		{"no tenant", origin, "oidc", A2A{MachineSubject: good.MachineSubject, Agent: good.Agent, Project: good.Project}},
		{"no machine", origin, "oidc", A2A{Tenant: good.Tenant, Agent: good.Agent, Project: good.Project}},
		{"any agent", origin, "oidc", A2A{Tenant: good.Tenant, MachineSubject: good.MachineSubject, Agent: "*", Project: good.Project}},
		{"workspace root", origin, "oidc", A2A{Tenant: good.Tenant, MachineSubject: good.MachineSubject, Agent: good.Agent, Project: "~"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.binding.Check(tc.url, tc.auth); err == nil {
				t.Fatal("invalid A2A binding accepted")
			}
		})
	}
}
