package dataguard

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/urmzd/humagen/internal/egressscope"
)

// ChatHTTPClient checks the final SDK request on each attempt. Redirects must
// never forward either the request or its provider credentials to another host.
func (c *Client) ChatHTTPClient(scope func(context.Context) egressscope.Scope, exchange *WorkloadExchange) *http.Client {
	return &http.Client{
		Transport:     chatTransport{guard: c, next: http.DefaultTransport, scope: scope, workload: exchange},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

type chatTransport struct {
	guard    *Client
	next     http.RoundTripper
	scope    func(context.Context) egressscope.Scope
	workload *WorkloadExchange
}

func (t chatTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.scope == nil || r.Body == nil {
		return nil, errDenied
	}
	defer r.Body.Close()
	u := r.URL
	content, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || content != "application/json" || r.Header.Get("Content-Encoding") != "" || r.Method != http.MethodPost || u.Scheme != "https" || u.Host == "" || (r.Host != "" && r.Host != u.Host) || u.User != nil || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" || u.ForceQuery {
		return nil, errDenied
	}
	streamQuery := u.RawQuery == "alt=sse" && strings.HasSuffix(u.Path, ":streamGenerateContent")
	if u.RawQuery != "" && !streamQuery {
		return nil, errDenied
	}
	const limit = 65536
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil || len(body) > limit || !utf8.Valid(body) || !json.Valid(body) {
		return nil, errDenied
	}
	if tokenExchangePath(u) {
		return t.workload.exchange(r, body, t.next)
	}
	// Keep the wire document as a string: the guard detects duplicate fields
	// and parses exactly the bytes the vendor will receive, including escapes.
	scope := t.scope(r.Context())
	if scope.Tenant == "" || scope.Project == "" {
		return nil, errDenied
	}
	raw, err := json.Marshal(struct {
		Scope       egressscope.Scope `json:"scope"`
		Destination string            `json:"destination"`
		Document    string            `json:"document"`
	}{scope, u.Scheme + "://" + u.Host + u.Path, string(body)})
	if err != nil {
		return nil, errUnavailable
	}
	if err := t.guard.decide(r.Context(), "/v2/chat", "chat-allow-v2", raw); err != nil {
		return nil, err
	}
	if t.scope(r.Context()) != scope {
		return nil, errDenied
	}
	send := r.Clone(r.Context())
	send.Body = io.NopCloser(bytes.NewReader(body))
	send.GetBody = nil
	send.ContentLength = int64(len(body))
	return t.next.RoundTrip(send)
}
