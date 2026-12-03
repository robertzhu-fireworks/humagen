package telemetry

import (
	"net/http"
	"strings"

	"github.com/felixge/httpsnoop"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// HTTP traces a listener's response by registered route. It starts a trace
// locally, independent of incoming trace context, baggage and sampling flags.
func (p *Pipelines) HTTP(next http.Handler) http.Handler {
	if next == nil || p.server == nil {
		return next
	}
	tracer := p.server.Tracer("humagen/http")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method := knownMethod(r.Method)
		ctx, span := tracer.Start(r.Context(), method,
			trace.WithNewRoot(), trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		if !span.IsRecording() {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		r = r.WithContext(ctx)
		status := 0
		w = httpsnoop.Wrap(w, httpsnoop.Hooks{
			WriteHeader: func(next httpsnoop.WriteHeaderFunc) httpsnoop.WriteHeaderFunc {
				return func(code int) {
					if status == 0 && (code >= 200 || code == http.StatusSwitchingProtocols) {
						status = code
					}
					next(code)
				}
			},
			Write: func(next httpsnoop.WriteFunc) httpsnoop.WriteFunc {
				return func(data []byte) (int, error) {
					if status == 0 {
						status = http.StatusOK
					}
					return next(data)
				}
			},
		})
		next.ServeHTTP(w, r)
		if status == 0 {
			status = http.StatusOK
		}
		// The mux may leave Pattern empty for unmatched or rejected requests.
		// Strip the method from a method-qualified pattern.
		if r.Pattern != "" {
			route := strings.TrimPrefix(r.Pattern, r.Method+" ")
			if strings.HasPrefix(route, "GET ") {
				route = strings.TrimPrefix(route, "GET ") // HEAD matched GET.
			}
			span.SetName(method + " " + route)
			span.SetAttributes(attribute.String("http.route", route))
		}
		span.SetAttributes(attribute.String("http.request.method", method), attribute.Int("http.response.status_code", status))
		if status >= 500 {
			span.SetStatus(codes.Error, "")
		}
	})
}

func knownMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "_OTHER"
	}
}
