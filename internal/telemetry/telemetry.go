// Package telemetry manages Humagen's separate, opt-in OTLP trace exporters.
package telemetry

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/urmzd/humagen/pkg/credref"
	"github.com/urmzd/humagen/pkg/spec"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const exportTimeout = 4 * time.Second

// Pipelines owns per-process providers. It never installs globals.
type Pipelines struct {
	server *sdktrace.TracerProvider
	agent  *sdktrace.TracerProvider
	Agents *Agents
}

// Open provisions only the pipelines appropriate to this process's role.
func Open(ctx context.Context, cfg spec.Telemetry, keys credref.Resolver, serve, execute bool) (*Pipelines, error) {
	if err := cfg.Check(); err != nil {
		return nil, err
	}
	p := &Pipelines{}
	var err error
	if serve && cfg.Server.Endpoint != "" {
		p.server, err = openProvider(ctx, cfg.Server, keys, "humagen-server", false)
		if err != nil {
			return nil, fmt.Errorf("telemetry.server: %w", err)
		}
	}
	if execute && cfg.Agents.Endpoint != "" {
		p.agent, err = openProvider(ctx, cfg.Agents.TraceExport, keys, "humagen-agents", true)
		if err != nil {
			_ = p.Close()
			return nil, fmt.Errorf("telemetry.agents: %w", err)
		}
		p.Agents = newAgents(p.agent, cfg.Agents)
	}
	return p, nil
}

// Close flushes each exporter within a bounded shutdown interval.
func (p *Pipelines) Close() error {
	return errors.Join(closeProvider(p.server), closeProvider(p.agent))
}

func closeProvider(provider *sdktrace.TracerProvider) error {
	if provider == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), exportTimeout)
	defer cancel()
	return provider.Shutdown(ctx)
}

var bearerToken = regexp.MustCompile(`^[A-Za-z0-9._~+/-]+=*$`)

func openProvider(ctx context.Context, cfg spec.TraceExport, keys credref.Resolver, name string, agent bool) (*sdktrace.TracerProvider, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, errors.New("invalid collector endpoint")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = "/v1/traces"
	}
	headers := map[string]string{}
	if cfg.BearerToken != nil {
		token, err := keys.Resolve(ctx, cfg.BearerToken.Ref)
		if err != nil {
			return nil, errors.New("cannot resolve exporter bearer_token")
		}
		if !bearerToken.MatchString(token) {
			return nil, errors.New("exporter bearer_token is not a valid bearer token")
		}
		headers["Authorization"] = "Bearer " + token
	}
	// Keep the operator's transport settings independent of global OTLP
	// environment variables, proxies and collector redirects.
	transport := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: exportTimeout}).DialContext,
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: exportTimeout,
		IdleConnTimeout:     30 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	client := &http.Client{
		Transport:     transport,
		Timeout:       exportTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	exporter, err := otlptracehttp.New(ctx,
		otlptracehttp.WithEndpointURL(u.String()),
		otlptracehttp.WithHTTPClient(client),
		otlptracehttp.WithHeaders(headers),
		otlptracehttp.WithCompression(otlptracehttp.GzipCompression),
		otlptracehttp.WithMaxResponseSize(64<<10),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: false}),
	)
	if err != nil {
		return nil, errors.New("cannot initialize OTLP exporter")
	}
	identity := resource.NewSchemaless(attribute.String("service.name", name))
	sink := privateExporter{SpanExporter: exporter, service: identity, agent: agent, transport: transport}
	ratio := 1.0
	if cfg.SampleRatio != nil {
		ratio = *cfg.SampleRatio
	}
	limits := sdktrace.NewSpanLimits()
	limits.EventCountLimit = 64
	limits.AttributePerEventCountLimit = 0
	limits.AttributeCountLimit = 64
	limits.AttributeValueLengthLimit = 256
	limits.LinkCountLimit = 0
	return sdktrace.NewTracerProvider(
		sdktrace.WithResource(identity),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
		sdktrace.WithRawSpanLimits(limits),
		sdktrace.WithBatcher(sink,
			sdktrace.WithMaxQueueSize(1024),
			sdktrace.WithMaxExportBatchSize(128),
			sdktrace.WithExportTimeout(exportTimeout),
			sdktrace.WithBatchTimeout(time.Second)),
	), nil
}
