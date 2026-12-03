package spec

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/urmzd/humagen/pkg/projects"
)

// A2A binds a public Agent Card and its authenticated RPC endpoint to one
// agent, project and machine principal. Its zero value leaves both disabled.
type A2A struct {
	Tenant         string `json:"tenant"`
	MachineSubject string `json:"machine_subject"`
	Agent          string `json:"agent"`
	Project        string `json:"project"`
}

// Check validates the binding and the effective server flags.
func (a A2A) Check(publicURL, authKind string) error {
	if a == (A2A{}) {
		return nil
	}
	if authKind != "oidc" && authKind != "okta" {
		return fmt.Errorf("server.a2a requires OIDC machine authentication")
	}
	u, err := url.Parse(publicURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || u.Opaque != "" ||
		(u.Path != "" && u.Path != "/") {
		return fmt.Errorf("server.a2a requires an HTTPS origin in server.public_url")
	}
	if !a2aIdentity(a.Tenant) || !a2aIdentity(a.MachineSubject) ||
		!projects.ValidAgent(a.Agent) || !projects.ValidName(a.Project) || strings.TrimSpace(a.Project) != a.Project {
		return fmt.Errorf("server.a2a requires tenant, machine_subject, a canonical agent and a named project")
	}
	return nil
}

func a2aIdentity(value string) bool {
	return value != "" && len(value) <= 256 && value == strings.TrimSpace(value) && !strings.ContainsAny(value, "\r\n\t")
}
