package a2apeer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen/pkg/state"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func rpcResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestA2ASendReusesReceiptAndPollsOnlyItsOwnTask(t *testing.T) {
	store := state.NewMemory()
	c := New(store)
	var methods []string
	const endpoint = "https://peer.example.com/rpc"
	c.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != endpoint || r.Method != "POST" || r.Header.Get("A2A-Version") != "1.0" || r.Header.Get("Authorization") != "Bearer credential" {
			t.Errorf("unexpected outbound request: %s %s", r.Method, r.URL)
		}
		var q struct {
			ID     string `json:"id"`
			Method string `json:"method"`
			Params struct {
				ID      string  `json:"id"`
				Message message `json:"message"`
				Config  struct {
					ReturnImmediately bool `json:"returnImmediately"`
				} `json:"configuration"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			return nil, err
		}
		methods = append(methods, q.Method)
		switch q.Method {
		case "SendMessage":
			msg := q.Params.Message
			if q.ID != "stable" || msg.MessageID != "stable" || msg.Role != "ROLE_USER" || len(msg.Parts) != 1 || msg.Parts[0].Text != "hello" || !q.Params.Config.ReturnImmediately {
				t.Errorf("send params = %+v", q.Params)
			}
			return rpcResponse(200, `{"jsonrpc":"2.0","id":"stable","result":{"task":{"id":"received","contextId":"context","status":{"state":"TASK_STATE_SUBMITTED"}}}}`), nil
		case "GetTask":
			if q.Params.ID != "received" {
				t.Errorf("queried task %q", q.Params.ID)
			}
			return rpcResponse(200, `{"jsonrpc":"2.0","id":"stable-1","result":{"id":"received","contextId":"context","status":{"state":"TASK_STATE_COMPLETED"},"artifacts":[{"parts":[{"text":"reply"},{"url":"https://unexpected.example/file"}]}]}}`), nil
		default:
			return nil, errors.New("unexpected RPC")
		}
	})
	first, err := c.Send(t.Context(), "tenant", "stable", endpoint, "credential", "hello")
	if err != nil || first.Text != "reply" || first.State != "TASK_STATE_COMPLETED" || first.TaskID != "received" {
		t.Fatalf("send = %+v, %v", first, err)
	}
	restored := New(store)
	restored.http.Transport = c.http.Transport
	again, err := restored.Send(t.Context(), "tenant", "stable", endpoint, "credential", "hello")
	if err != nil || again != first || strings.Join(methods, ",") != "SendMessage,GetTask" {
		t.Fatalf("replay = %+v, %v, requests %v", again, err, methods)
	}
	if _, err := restored.Send(t.Context(), "tenant", "stable", endpoint, "credential", "different"); !errors.Is(err, errUnknown) || len(methods) != 2 {
		t.Fatalf("changed replay = %v, requests %v", err, methods)
	}
}

func TestA2AClaimPreventsConcurrentSendAndRedirectReplay(t *testing.T) {
	c := New(nil)
	var attempts atomic.Int32
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	c.http.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		if attempts.Add(1) != 1 {
			return nil, errors.New("unexpected second request")
		}
		close(started)
		<-release
		resp := rpcResponse(http.StatusTemporaryRedirect, "")
		resp.Header.Set("Location", "https://another.example.com/rpc")
		return resp, nil
	})
	send := func(ctx context.Context) error {
		_, err := c.Send(ctx, "tenant", "same", "https://peer.example.com/rpc", "token", "message")
		return err
	}
	go func() { done <- send(t.Context()) }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("send ended before transport: %v", err)
	}
	err := send(t.Context())
	close(release)
	if !errors.Is(err, errUnknown) || !errors.Is(<-done, errUnknown) || !errors.Is(send(t.Context()), errUnknown) || attempts.Load() != 1 {
		t.Fatalf("conflicting send = %v, attempts = %d", err, attempts.Load())
	}
}
