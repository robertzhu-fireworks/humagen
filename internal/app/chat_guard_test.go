package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/dataguard"
	"github.com/urmzd/humagen/internal/egressscope"
	"github.com/urmzd/humagen/pkg/credref"
	"github.com/urmzd/humagen/pkg/spec"
	"github.com/urmzd/saige/agent/provider/fallback"
	saigetypes "github.com/urmzd/saige/agent/types"
	"github.com/urmzd/saige/flow/turn/native"
)

func TestGuardedFactoriesRequireGuardBeforeReadingKeys(t *testing.T) {
	watch := &modelWatch{guardRequired: true}
	for _, kind := range []string{"openai", "anthropic", "google", "groq"} {
		build := watch.workspaceModel(kind, kind, spec.ModelBlock{}, func(context.Context) (string, error) {
			t.Fatal("read a key before guard configuration")
			return "", nil
		})
		if p, err := build(native.Spec{Model: "m"}); err == nil || p != nil {
			t.Fatalf("%s built an unguarded provider", kind)
		}
	}
}

func TestChatGuardOnSDKRequests(t *testing.T) {
	python, model := os.Getenv("HUMAGEN_TEST_GUARD_PYTHON"), os.Getenv("HUMAGEN_TEST_GUARD_MODEL")
	if python == "" || model == "" {
		t.Skip("requires the pinned offline detector")
	}
	var calls, restrictedCalls atomic.Int32
	peer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if strings.HasPrefix(r.URL.Path, "/restricted/") {
			restrictedCalls.Add(1)
		}
		// No retry; the test observes delivery, not completion quality.
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer peer.Close()
	orig := http.DefaultTransport
	http.DefaultTransport = peer.Client().Transport
	defer func() { http.DefaultTransport = orig }()
	t.Setenv("GOOGLE_GEMINI_BASE_URL", peer.URL)
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), python, filepath.Join("..", "..", "deploy", "data-guard", "test_server.py"), dir, model, peer.URL+"/restricted/v1/chat/completions", peer.URL+"/v1/chat/completions", peer.URL+"/v1/messages", peer.URL+"/v1/responses", peer.URL+"/v1beta/models/gemini-2.5-flash:streamGenerateContent")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	var origin string
	if _, err := fmt.Fscanln(pipe, &origin); err != nil {
		t.Fatal(err)
	}
	client, err := dataguard.NewClient(origin, dir)
	if err != nil {
		t.Fatal(err)
	}
	watch := &modelWatch{guardRequired: true, guard: client, scope: egressscope.For}
	keys := credref.Resolver{LookupEnv: func(string) (string, bool) { return "dummy", true }}
	for _, tc := range []struct{ kind, model, base string }{
		{"openai", "gpt-4o-mini", peer.URL + "/v1"},
		{"openai", "gpt-6.2-sol", peer.URL + "/v1"},
		{"anthropic", "claude-sonnet-4-6", peer.URL},
		{"google", "gemini-2.5-flash", ""},
	} {
		t.Run(tc.kind+"/"+tc.model, func(t *testing.T) {
			build := watch.modelProvider(tc.kind, tc.kind, spec.ModelBlock{BaseURL: tc.base, Key: &spec.Ref{Ref: "env:TEST"}}, keys)
			provider, err := build(native.Spec{Name: "test", Model: tc.model})
			if err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct {
				text    string
				allowed bool
			}{{"The sky is blue.", true}, {"Send to mira@example.invalid.", false}} {
				before := calls.Load()
				ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
				out, _ := provider.Stream(egressscope.Stored(ctx, "test", "weather"), saigetypes.Request{Messages: saigetypes.ForModel([]saigetypes.Message{saigetypes.UserMsg(saigetypes.TextPart{Text: tc.text})})})
				if out != nil {
					for range out {
					}
				}
				cancel()
				want := int32(0)
				if tc.allowed {
					want = 1
				}
				if got := calls.Load() - before; got != want {
					audit, _ := os.ReadFile(filepath.Join(dir, "audit"))
					t.Fatalf("allowed=%t provider calls=%d want %d; category audit %s", tc.allowed, got, want, strings.TrimSpace(string(audit)))
				}
			}
		})
	}
	build := func(base string) saigetypes.Provider {
		p, err := watch.modelProvider("openai", "openai", spec.ModelBlock{BaseURL: peer.URL + base, Key: &spec.Ref{Ref: "env:TEST"}}, keys)(native.Spec{Name: "routing", Model: "gpt-4o-mini"})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	chain, err := fallback.Of(build("/v1"), build("/restricted/v1"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text, project     string
		total, restricted int32
	}{
		{"The cirrus layer is visible.", "weather", 1, 1},
		{"A high tide is expected.", "weather", 1, 0},
		{"The cirrus layer is visible at high tide.", "weather", 0, 0},
		{"The cirrus layer is visible to mira@example.invalid.", "weather", 0, 0},
		{"The cirrus layer is visible.", "different-project", 0, 0},
	} {
		before, restricted := calls.Load(), restrictedCalls.Load()
		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
		stream, _ := chain.Stream(egressscope.Stored(ctx, "test", tc.project), saigetypes.Request{Messages: saigetypes.ForModel([]saigetypes.Message{saigetypes.UserMsg(saigetypes.TextPart{Text: tc.text})})})
		if stream != nil {
			for range stream {
			}
		}
		cancel()
		if calls.Load()-before != tc.total || restrictedCalls.Load()-restricted != tc.restricted {
			t.Fatalf("fallback reached %d peers (%d restricted), want %d (%d restricted)", calls.Load()-before, restrictedCalls.Load()-restricted, tc.total, tc.restricted)
		}
	}

}
