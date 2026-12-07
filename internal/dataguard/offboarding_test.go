package dataguard

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen/internal/egressscope"
	"github.com/urmzd/humagen/pkg/dense"
	"github.com/urmzd/humagen/pkg/people"
	"github.com/urmzd/humagen/pkg/state"
)

func TestOffboardingDuringGuardInspectionStopsProviderDispatch(t *testing.T) {
	for _, kind := range []string{"chat", "embedding", "index"} {
		t.Run(kind, func(t *testing.T) {
			const tenant = "synthetic"
			st := state.NewMemory()
			dir, err := people.Open(st)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := dir.SignIn(t.Context(), tenant, "https://primary.example", "employee")
			if err != nil {
				t.Fatal(err)
			}
			resolve := func(ctx context.Context) egressscope.Scope {
				if dir.RequireActive(ctx, tenant, owner) != nil {
					return egressscope.Scope{}
				}
				return egressscope.Scope{Tenant: tenant, Project: "weather"}
			}
			ctx := egressscope.TrackRun(t.Context(), resolve)
			if kind == "index" {
				var ok bool
				ctx = egressscope.WithIndexOwnerCheck(t.Context(), dir.RequireActive)
				ctx, ok = egressscope.IndexBatch(ctx, tenant, "weather", func() bool { return true }, owner)
				if !ok {
					t.Fatal("active index owner was denied")
				}
			}
			var decisions, calls atomic.Int32
			var disable atomic.Bool
			inspection := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				decisions.Add(1)
				if disable.Load() {
					if err := people.DisableSignIn(r.Context(), st, tenant, owner); err != nil {
						t.Error(err)
					}
				}
				value := "allow-v2"
				if kind == "chat" {
					value = "chat-allow-v2"
				}
				w.Header().Set("Humagen-Guard-Decision", value)
				w.WriteHeader(http.StatusNoContent)
			}))
			defer inspection.Close()
			guard := &Client{client: inspection.Client(), endpoint: inspection.URL}
			provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				_, _ = w.Write([]byte(`{"data":[{"index":0,"embedding":[1,0]}]}`))
			}))
			defer provider.Close()
			request := func() error {
				if kind != "chat" {
					target, err := dense.NewHTTP(dense.HTTPConfig{BaseURL: provider.URL, Model: "test", Dimensions: 2, Client: provider.Client()})
					if err != nil {
						t.Fatal(err)
					}
					e := Embedding{target, guard}
					_, err = e.Embed(ctx, []string{"Clouds form."})
					return err
				}
				client := http.Client{Transport: chatTransport{guard: guard, next: provider.Client().Transport, scope: resolve}}
				req, err := http.NewRequestWithContext(ctx, http.MethodPost, provider.URL+"/v1/chat/completions", strings.NewReader(`{"messages":[{"role":"user","content":"Clouds form."}]}`))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				res, err := client.Do(req)
				if err == nil {
					res.Body.Close()
				}
				return err
			}
			if err := request(); err != nil || calls.Load() != 1 {
				t.Fatalf("active provider calls=%d: %v", calls.Load(), err)
			}
			disable.Store(true)
			want := errDenied
			if kind != "chat" {
				want = dense.ErrWithheld
			}
			for range 2 {
				if err := request(); !errors.Is(err, want) {
					t.Fatalf("disabled request = %v", err)
				}
			}
			if decisions.Load() != 2 || calls.Load() != 1 {
				t.Fatalf("guard calls=%d, provider calls=%d", decisions.Load(), calls.Load())
			}
		})
	}
}
