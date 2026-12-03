package telemetry

import (
	"bufio"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/urmzd/humagen/pkg/metrics"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestHTTPTracingPreservesStreamingAndUpgrade(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	p := Pipelines{server: sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))}
	t.Cleanup(func() { _ = p.Close() })
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: streamed\n\n"))
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Error(err)
		}
	})
	mux.HandleFunc("GET /voice", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusSwitchingProtocols)
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("hijack through tracing and metrics: %v", err)
		} else {
			_ = conn.Close()
		}
	})
	handler := p.HTTP(metrics.New().HTTP(nil, mux))
	stream := httptest.NewRecorder()
	handler.ServeHTTP(stream, httptest.NewRequest(http.MethodGet, "/events", nil))
	if !stream.Flushed || !strings.Contains(stream.Body.String(), "streamed") {
		t.Fatal("trace wrapper swallowed the stream")
	}
	upgrade := &hijackRecorder{ResponseRecorder: httptest.NewRecorder()}
	handler.ServeHTTP(upgrade, httptest.NewRequest(http.MethodGet, "/voice", nil))
	if !upgrade.hijacked {
		t.Fatal("trace wrapper swallowed the upgrade")
	}
	ended := spans.Ended()
	if len(ended) != 2 || ended[1].Name() != "GET /voice" ||
		!containsAttr(ended[1].Attributes(), attribute.Int("http.response.status_code", http.StatusSwitchingProtocols)) {
		t.Fatalf("unexpected upgrade trace: %v", ended)
	}
}

func containsAttr(attrs []attribute.KeyValue, value attribute.KeyValue) bool {
	for _, attr := range attrs {
		if attr == value {
			return true
		}
	}
	return false
}

type hijackRecorder struct {
	*httptest.ResponseRecorder
	hijacked bool
}

func (r *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	r.hijacked = true
	client, server := net.Pipe()
	_ = client.Close()
	return server, nil, nil
}
