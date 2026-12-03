package spec

import (
	"fmt"
	"math"
	"net"
	"net/url"
	"strings"

	"github.com/urmzd/humagen/pkg/credref"
)

// Telemetry is deployment-owned export configuration. Neither pipeline
// exports anything unless it names a collector.
type Telemetry struct {
	Server TraceExport      `json:"server,omitzero"`
	Agents AgentTraceExport `json:"agents,omitzero"`
}

// TraceExport configures one OTLP/HTTP trace provider.
type TraceExport struct {
	Endpoint              string   `json:"endpoint,omitempty"`
	BearerToken           *Ref     `json:"bearer_token,omitempty"`
	SampleRatio           *float64 `json:"sample_ratio,omitempty"`
	AllowInsecureLoopback bool     `json:"allow_insecure_loopback,omitempty"`
}

type AgentTraceExport struct {
	TraceExport
	// Tenants restricts tracing to these exact tenant identifiers. An empty
	// list includes all tenants once a collector is configured.
	Tenants []string `json:"tenants,omitempty"`
	// Names further restricts tracing to these exact pinned agent names.
	Names []string `json:"names,omitempty"`
	// RunEvents includes selected event types without their payloads.
	RunEvents bool `json:"run_events,omitempty"`
	// RunIDs includes Humagen's opaque run identifier for journal lookup.
	RunIDs bool `json:"run_ids,omitempty"`
}

// Check validates the two collectors before startup.
func (t Telemetry) Check() error {
	if err := t.Server.check("telemetry.server"); err != nil {
		return err
	}
	if err := t.Agents.TraceExport.check("telemetry.agents"); err != nil {
		return err
	}
	if t.Agents.Endpoint == "" && (t.Agents.RunEvents || t.Agents.RunIDs || len(t.Agents.Tenants) > 0 || len(t.Agents.Names) > 0) {
		return fmt.Errorf("telemetry.agents: endpoint is required with agent trace options")
	}
	for _, field := range []struct {
		name   string
		values []string
	}{{"tenants", t.Agents.Tenants}, {"names", t.Agents.Names}} {
		for _, value := range field.values {
			if value == "" || strings.TrimSpace(value) != value {
				return fmt.Errorf("telemetry.agents: %s must be nonempty identifiers without surrounding whitespace", field.name)
			}
		}
	}
	return nil
}

func (t TraceExport) check(where string) error {
	if t.Endpoint == "" {
		if t.BearerToken != nil || t.SampleRatio != nil || t.AllowInsecureLoopback {
			return fmt.Errorf("%s: endpoint is required with export options", where)
		}
		return nil
	}
	u, err := url.Parse(t.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.ForceQuery || u.RawQuery != "" || strings.Contains(t.Endpoint, "#") {
		return fmt.Errorf("%s: endpoint must be an absolute collector URL without credentials, a query or a fragment", where)
	}
	if u.Scheme != "https" {
		ip := net.ParseIP(u.Hostname())
		if u.Scheme != "http" || !t.AllowInsecureLoopback || ip == nil || !ip.IsLoopback() || t.BearerToken != nil {
			return fmt.Errorf("%s: endpoint must use HTTPS, or explicitly allow HTTP to a loopback IP without a bearer token", where)
		}
	}
	if t.BearerToken != nil {
		if _, err := credref.Parse(t.BearerToken.Ref); err != nil {
			return fmt.Errorf("%s: bearer_token must name a credential reference", where)
		}
	}
	if v := t.SampleRatio; v != nil && (math.IsNaN(*v) || *v < 0 || *v > 1) {
		return fmt.Errorf("%s: sample_ratio must be between 0 and 1", where)
	}
	return nil
}
