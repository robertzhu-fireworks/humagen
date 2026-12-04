package dataguard

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen/pkg/dense"
)

func fakeProvider(t *testing.T) (*dense.HTTP, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || !strings.Contains(string(body), "Clouds form") {
			t.Error("provider received unexpected text")
		}
		calls.Add(1)
		_, _ = io.WriteString(w, `{"data":[{"index":0,"embedding":[1,0]}]}`)
	}))
	t.Cleanup(s.Close)
	target, err := dense.NewHTTP(dense.HTTPConfig{BaseURL: s.URL, Model: "test", Dimensions: 2, Client: s.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return target, &calls
}

func TestOnlyExplicitGuardApprovalReachesTheProvider(t *testing.T) {
	target, calls := fakeProvider(t)
	var status atomic.Int32
	guard := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status.Load() == 0 {
			w.Header().Set("Humagen-Guard-Decision", "allow-v1")
			w.WriteHeader(204)
			return
		}
		w.WriteHeader(int(status.Load()))
	}))
	t.Cleanup(guard.Close)
	e := embedding{target: target, client: guard.Client(), endpoint: guard.URL}
	for _, code := range []int32{204, 200, 403, 500} {
		status.Store(code)
		if _, err := e.Embed(t.Context(), []string{"private fixture"}); err == nil {
			t.Fatalf("accepted status %d", code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("provider was called without guard approval")
	}
	status.Store(0)
	if _, err := e.Embed(t.Context(), []string{"Clouds form."}); err != nil {
		t.Fatal(err)
	}
	guard.Close()
	if _, err := e.Embed(t.Context(), []string{"private during outage"}); !errors.Is(err, errUnavailable) || calls.Load() != 1 {
		t.Fatal("guard outage released a request")
	}
}

func TestOfflinePrivacyFilterWithMutualTLS(t *testing.T) {
	python, model := os.Getenv("HUMAGEN_TEST_GUARD_PYTHON"), os.Getenv("HUMAGEN_TEST_GUARD_MODEL")
	if python == "" || model == "" {
		t.Skip("set HUMAGEN_TEST_GUARD_PYTHON and HUMAGEN_TEST_GUARD_MODEL to run the pinned offline model")
	}
	target, calls := fakeProvider(t)
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), python, filepath.Join("..", "..", "deploy", "data-guard", "test_server.py"), dir, model, target.Destination())
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	finished := false
	defer func() {
		if !finished {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	// The launcher writes its listening origin only after the worker passes its recall gate.
	var origin string
	if _, err := fmt.Fscanln(pipe, &origin); err != nil {
		t.Fatal("local detector did not start", err)
	}
	e, err := ProtectEmbedding(target, origin, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"My name is Mira Chen.", "Send to mira@example.invalid.", "Example 4111 1111 1111 1111."} {
		if _, err := e.Embed(t.Context(), []string{text}); !errors.Is(err, dense.ErrWithheld) {
			t.Fatal("seeded private input was released")
		}
	}
	if _, err := e.Embed(t.Context(), []string{"Clouds form when water vapor cools."}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("provider calls = %d", calls.Load())
	}
	// Stop the guard before exercising the same provider again.
	if err := os.WriteFile(filepath.Join(dir, "stop"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	audit, err := os.ReadFile(filepath.Join(dir, "audit"))
	if err != nil || !strings.Contains(string(audit), "private_email") || strings.Contains(string(audit), "mira@") || strings.Contains(string(audit), "Mira") || strings.Contains(string(audit), "4111") || strings.Contains(string(audit), "Clouds form") {
		t.Fatal("guard audit must include category counts only")
	}
	finished = true
	if _, err := e.Embed(context.Background(), []string{"Clouds form."}); !errors.Is(err, errUnavailable) || calls.Load() != 1 {
		t.Fatal("guard outage reached the provider")
	}
}
