package dataguard

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	anthropicoption "github.com/anthropics/anthropic-sdk-go/option"
	openaioption "github.com/openai/openai-go/v3/option"
	"github.com/urmzd/humagen-sdk/agent/provider/anthropic"
	"github.com/urmzd/humagen-sdk/agent/provider/openai"
	"github.com/urmzd/humagen-sdk/agent/provider/workload"
	"github.com/urmzd/humagen-sdk/agent/types"
	"github.com/urmzd/humagen/internal/egressscope"
)

const fixtureIdentityToken = "fixture-assertion"

type fixtureTokenSource struct{}

func (fixtureTokenSource) Token(context.Context) (string, error) { return fixtureIdentityToken, nil }
func (fixtureTokenSource) Kind() workload.Kind                   { return workload.IDToken }

type exchangeTransport func(*http.Request) (*http.Response, error)

func (f exchangeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWorkloadIdentityKeepsSDKModelRequestsGuarded(t *testing.T) {
	for _, kind := range []string{"anthropic", "openai"} {
		t.Run(kind, func(t *testing.T) {
			var authCalls, guardCalls, modelCalls atomic.Int32
			guard := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				guardCalls.Add(1)
				if r.URL.Path != "/v2/chat" || strings.Contains(string(body), fixtureIdentityToken) {
					t.Errorf("guard received a request other than a model check")
				}
				if strings.Contains(string(body), "withheld text") {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				w.Header().Set("Humagen-Guard-Decision", "chat-allow-v2")
				w.WriteHeader(http.StatusNoContent)
			}))
			defer guard.Close()
			id := &workload.Identity{Source: fixtureTokenSource{}, ServiceAccount: "sa_fixture"}
			if kind == "anthropic" {
				id.FederationRule, id.Organization, id.ServiceAccount = "fdrl_fixture", "fixture-org", "svac_fixture"
			} else {
				id.IdentityProvider = "idp_fixture"
			}
			x := NewWorkloadExchange(kind, id)
			id.Source = x
			next := exchangeTransport(func(r *http.Request) (*http.Response, error) {
				defer r.Body.Close()
				h := http.Header{"Content-Type": {"application/json"}}
				if r.URL.String() == x.endpoint {
					authCalls.Add(1)
					var body map[string]string
					if json.NewDecoder(r.Body).Decode(&body) != nil || body[x.tokenField] != fixtureIdentityToken {
						t.Error("provider did not receive the trusted assertion")
					}
					return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(strings.NewReader(
						`{"access_token":"fixture-access","token_type":"Bearer","expires_in":3600}`))}, nil
				}
				modelCalls.Add(1)
				body, _ := io.ReadAll(r.Body)
				if r.Header.Get("Authorization") != "Bearer fixture-access" ||
					!strings.Contains(string(body), "ordinary model text") ||
					strings.Contains(string(body), "withheld text") {
					t.Error("provider received an unapproved or unauthenticated model request")
				}
				return &http.Response{StatusCode: http.StatusBadRequest, Header: h, Body: io.NopCloser(strings.NewReader(
					`{"error":{"type":"invalid_request_error","message":"test stops after delivery"}}`))}, nil
			})
			httpClient := &http.Client{Transport: chatTransport{
				guard: &Client{client: guard.Client(), endpoint: guard.URL},
				next:  next, scope: egressscope.For, workload: x,
			}}
			var p types.Provider
			var err error
			if kind == "anthropic" {
				p, err = anthropic.New(anthropic.Config{Identity: id, Model: "claude-sonnet-5-5"},
					anthropic.WithRequestOptions(anthropicoption.WithHTTPClient(httpClient)))
			} else {
				p, err = openai.NewResponses(openai.Config{Identity: id, Model: "gpt-6.2-sol"},
					openai.WithRequestOptions(openaioption.WithHTTPClient(httpClient)))
			}
			if err != nil {
				t.Fatal(err)
			}
			ctx := egressscope.Stored(t.Context(), "tester", "project")
			for _, msg := range []string{"ordinary model text", "withheld text"} {
				deltas, _ := p.Stream(ctx, types.Request{
					Messages: types.ForModel([]types.Message{types.UserMsg(types.Text(msg))}),
				})
				if deltas != nil {
					for range deltas {
					}
				}
			}
			if authCalls.Load() != 1 || guardCalls.Load() != 2 || modelCalls.Load() != 1 {
				t.Fatalf("auth calls=%d, guard checks=%d, model calls=%d; want 1, 2, 1",
					authCalls.Load(), guardCalls.Load(), modelCalls.Load())
			}
		})
	}
}

func TestWorkloadExchangeRequiresExactProviderAndUnusedAssertion(t *testing.T) {
	id := &workload.Identity{Source: fixtureTokenSource{}, IdentityProvider: "idp_fixture", ServiceAccount: "sa_fixture"}
	x := NewWorkloadExchange("openai", id)
	var calls int
	next := exchangeTransport(func(r *http.Request) (*http.Response, error) {
		_ = r.Body.Close()
		calls++
		if r.Header.Get("Cookie") != "" || r.URL.String() != x.endpoint {
			t.Error("untrusted request metadata was forwarded")
		}
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})
	tr := chatTransport{next: next, scope: egressscope.For, workload: x}
	attempt := func(destination string, fields map[string]string) error {
		data, _ := json.Marshal(fields)
		r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, destination, strings.NewReader(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Cookie", "local=do-not-forward")
		_, err = tr.RoundTrip(r)
		return err
	}
	body := map[string]string{
		"grant_type":         "urn:ietf:params:oauth:grant-type:token-exchange",
		"subject_token_type": "urn:ietf:params:oauth:token-type:id_token",
		"subject_token":      fixtureIdentityToken, "identity_provider_id": "idp_fixture", "service_account_id": "sa_fixture",
	}
	if err := attempt(x.endpoint, body); !errors.Is(err, errDenied) {
		t.Fatalf("unissued assertion: %v", err)
	}
	if _, err := x.Token(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := attempt("https://different.example/oauth/token", body); !errors.Is(err, errDenied) {
		t.Fatalf("wrong origin: %v", err)
	}
	body["input"] = "model text does not belong in a token exchange"
	if err := attempt(x.endpoint, body); !errors.Is(err, errDenied) {
		t.Fatalf("unexpected body field: %v", err)
	}
	delete(body, "input")
	if err := attempt(x.endpoint, body); err != nil {
		t.Fatal(err)
	}
	if err := attempt(x.endpoint, body); !errors.Is(err, errDenied) || calls != 1 {
		t.Fatalf("assertion reuse: %v; provider calls=%d", err, calls)
	}
}
