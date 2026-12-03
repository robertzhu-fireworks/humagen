package spec

import "testing"

func TestA2APeerConfigurationRequiresAnExplicitPublicEndpoint(t *testing.T) {
	valid := A2APeer{Tenant: "acme", Project: "Partner Work", Agent: "dispatcher", Endpoint: "https://agent.example.com/a2a", Credential: Ref{Ref: "env:A2A_TOKEN"}}
	if err := CheckA2APeers(map[string]A2APeer{"partner": valid}); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{
		"http://agent.example.com/a2a", "https://127.0.0.1/a2a", "https://[::1]/a2a", "https://10.0.0.5/a2a",
		"https://user@agent.example.com/a2a", "https://agent.example.com/a2a?credential=secret",
		"https://agent.example.com/a2a#fragment", "https://agent.example.com:8443/a2a",
	} {
		peer := valid
		peer.Endpoint = endpoint
		if err := CheckA2APeers(map[string]A2APeer{"partner": peer}); err == nil {
			t.Errorf("endpoint %q was accepted", endpoint)
		}
	}
}
