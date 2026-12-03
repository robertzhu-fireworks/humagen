package telemetry

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// privateExporter is the final export boundary. SDK upgrades may introduce
// new attributes or events, which need an explicit decision before leaving
// the deployment. Error messages from the collector are withheld as well.
type privateExporter struct {
	sdktrace.SpanExporter
	service   *resource.Resource
	agent     bool
	transport *http.Transport
}

func (p privateExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	safe := make([]sdktrace.ReadOnlySpan, len(spans))
	for i, span := range spans {
		safe[i] = privateSpan{ReadOnlySpan: span, service: p.service, agent: p.agent}
	}
	if err := p.SpanExporter.ExportSpans(ctx, safe); err != nil {
		return fmt.Errorf("%s: OTLP trace export failed", p.service.String())
	}
	return nil
}

func (p privateExporter) Shutdown(ctx context.Context) error {
	defer p.transport.CloseIdleConnections()
	return p.SpanExporter.Shutdown(ctx)
}

type privateSpan struct {
	sdktrace.ReadOnlySpan
	service *resource.Resource
	agent   bool
}

// Resource replaces the SDK resource, which also includes environment data.
func (s privateSpan) Resource() *resource.Resource { return s.service }

func (s privateSpan) Name() string {
	if !s.agent {
		return s.ReadOnlySpan.Name()
	}
	operation, _, _ := strings.Cut(s.ReadOnlySpan.Name(), " ")
	switch operation {
	case "agent.turn", "invoke_agent", "chat", "execute_tool":
		return operation
	default:
		return "agent.operation"
	}
}

func (s privateSpan) Attributes() []attribute.KeyValue {
	var safe []attribute.KeyValue
	for _, item := range s.ReadOnlySpan.Attributes() {
		key := string(item.Key)
		if !s.agent {
			switch key {
			case "http.route", "http.request.method", "http.response.status_code":
				safe = append(safe, item)
			}
			continue
		}
		switch key {
		case "gen_ai.operation.name":
			switch item.Value.AsString() {
			case "invoke_agent", "chat", "execute_tool":
				safe = append(safe, item)
			}
		case "humagen.run.id":
			if opaqueRunID.MatchString(item.Value.AsString()) {
				safe = append(safe, item)
			}
		case "humagen.turn.outcome":
			switch item.Value.AsString() {
			case "returned", "error", "parked", "stopped", "step_limit":
				safe = append(safe, item)
			}
		case "error.type":
			switch item.Value.AsString() {
			case "canceled", "timeout", "panic", "tool_error", "transient", "permanent", "context_length",
				"content_filter", "auth", "rate_limit", "unavailable", "invalid_request", "truncated":
				safe = append(safe, item)
			}
		case "gen_ai.usage.input_tokens", "gen_ai.usage.output_tokens",
			"gen_ai.usage.cache_read.input_tokens", "gen_ai.usage.cache_creation.input_tokens":
			if item.Value.Type() == attribute.INT64 {
				safe = append(safe, item)
			}
		case "gen_ai.response.time_to_first_chunk":
			if item.Value.Type() == attribute.FLOAT64 {
				safe = append(safe, item)
			}
		}
	}
	return safe
}

func (s privateSpan) Events() []sdktrace.Event {
	if !s.agent {
		return nil
	}
	var safe []sdktrace.Event
	for _, event := range s.ReadOnlySpan.Events() {
		if exportableEvent(event.Name) {
			safe = append(safe, sdktrace.Event{Name: event.Name, Time: event.Time})
		}
	}
	return safe
}

func (s privateSpan) Links() []sdktrace.Link { return nil }

func (s privateSpan) Status() sdktrace.Status {
	return sdktrace.Status{Code: s.ReadOnlySpan.Status().Code}
}
