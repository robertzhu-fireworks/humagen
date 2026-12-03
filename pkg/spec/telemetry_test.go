package spec

import "testing"

func TestTelemetryRejectsUnsafeCollectorConfiguration(t *testing.T) {
	badRatio := 1.5
	for name, cfg := range map[string]Telemetry{
		"remote HTTP":          {Server: TraceExport{Endpoint: "http://10.0.0.1:4318", AllowInsecureLoopback: true}},
		"implicit loopback":    {Server: TraceExport{Endpoint: "http://127.0.0.1:4318"}},
		"ambiguous loopback":   {Server: TraceExport{Endpoint: "http://localhost:4318", AllowInsecureLoopback: true}},
		"embedded password":    {Server: TraceExport{Endpoint: "https://user:pass@collector.example.com"}},
		"query credential":     {Server: TraceExport{Endpoint: "https://collector.example.com?secret=token"}},
		"fragment":             {Server: TraceExport{Endpoint: "https://collector.example.com#private"}},
		"cleartext credential": {Server: TraceExport{Endpoint: "http://127.0.0.1:4318", AllowInsecureLoopback: true, BearerToken: &Ref{Ref: "env:TOKEN"}}},
		"sample ratio":         {Server: TraceExport{Endpoint: "https://collector.example.com", SampleRatio: &badRatio}},
		"agent events alone":   {Agents: AgentTraceExport{RunEvents: true}},
		"agent names alone":    {Agents: AgentTraceExport{Names: []string{"assistant"}}},
		"blank agent name":     {Agents: AgentTraceExport{TraceExport: TraceExport{Endpoint: "https://collector.example.com"}, Names: []string{""}}},
		"blank tenant":         {Agents: AgentTraceExport{TraceExport: TraceExport{Endpoint: "https://collector.example.com"}, Tenants: []string{" "}}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := cfg.Check(); err == nil {
				t.Fatal("unsafe telemetry configuration was accepted")
			}
		})
	}
}
