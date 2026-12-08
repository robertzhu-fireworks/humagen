package dataguard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen/internal/egressscope"
	"github.com/urmzd/humagen/pkg/dense"
)

func fakeProvider(t *testing.T, permitted ...string) (*dense.HTTP, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Input) != 1 || !slices.Contains(permitted, body.Input[0]) {
			t.Error("provider received unexpected text")
		}
		calls.Add(1)
		_, _ = io.WriteString(w, `{"data":[{"index":0,"embedding":[1,0]}]}`)
	}))
	t.Cleanup(s.Close)
	target, err := dense.NewHTTP(dense.HTTPConfig{BaseURL: s.URL, Model: "test", Dimensions: 2, BatchSize: 1, Client: s.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return target, &calls
}

func TestOnlyExplicitGuardApprovalReachesTheProvider(t *testing.T) {
	ctx := egressscope.Stored(t.Context(), "test", "weather")
	target, calls := fakeProvider(t, "Clouds form.")
	var status atomic.Int32
	guard := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status.Load() == 0 {
			w.Header().Set("Humagen-Guard-Decision", "allow-v2")
			w.WriteHeader(204)
			return
		}
		w.WriteHeader(int(status.Load()))
	}))
	t.Cleanup(guard.Close)
	e := Embedding{target, &Client{client: guard.Client(), endpoint: guard.URL}}
	for _, code := range []int32{204, 200, 403, 500} {
		status.Store(code)
		if _, err := e.Embed(ctx, []string{"private fixture"}); err == nil {
			t.Fatalf("accepted status %d", code)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("provider was called without guard approval")
	}
	status.Store(0)
	if _, err := e.Embed(ctx, []string{"Clouds form."}); err != nil {
		t.Fatal(err)
	}
	guard.Close()
	if _, err := e.Embed(ctx, []string{"private during outage"}); !errors.Is(err, errUnavailable) || calls.Load() != 1 {
		t.Fatal("guard outage released a request")
	}
}

func TestEmbeddingRechecksWholeInputAndStopsAfterGuardOutage(t *testing.T) {
	ctx := egressscope.Stored(t.Context(), "test", "weather")
	texts := []string{"Clouds form.", "Wind moves."}
	target, calls := fakeProvider(t, texts...)
	var checks atomic.Int32
	var available atomic.Bool
	guard := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch struct {
			Texts []string `json:"texts"`
		}
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil || !slices.Equal(batch.Texts, texts) {
			t.Error("guard did not receive the whole input")
		}
		checks.Add(1)
		if calls.Load() != 0 && !available.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Humagen-Guard-Decision", "allow-v2")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(guard.Close)
	e := Embedding{target, &Client{client: guard.Client(), endpoint: guard.URL}}

	got, err := e.Embed(ctx, texts)
	if !errors.Is(err, errUnavailable) || got != nil || checks.Load() != 2 || calls.Load() != 1 {
		t.Fatalf("vectors %v, error %v, guard checks %d, provider calls %d", got, err, checks.Load(), calls.Load())
	}
	// The caller can retry once the guard returns. Both provider calls need a fresh decision.
	available.Store(true)
	got, err = e.Embed(ctx, texts)
	if err != nil || len(got) != 2 || checks.Load() != 4 || calls.Load() != 3 {
		t.Fatalf("retry vectors %v, error %v, guard checks %d, provider calls %d", got, err, checks.Load(), calls.Load())
	}
}

func TestOfflinePrivacyFilterWithMutualTLS(t *testing.T) {
	python, model := os.Getenv("HUMAGEN_TEST_GUARD_PYTHON"), os.Getenv("HUMAGEN_TEST_GUARD_MODEL")
	if python == "" || model == "" {
		t.Skip("set HUMAGEN_TEST_GUARD_PYTHON and HUMAGEN_TEST_GUARD_MODEL to run the pinned offline model")
	}
	ctx := egressscope.Stored(t.Context(), "test", "weather")
	target, calls := fakeProvider(t, "Clouds form when water vapor cools.", "A high tide is expected.")
	chatCalls := 0
	chatPeer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { chatCalls++; w.WriteHeader(200) }))
	defer chatPeer.Close()
	chatURL := chatPeer.URL + "/v1/chat/completions"
	dir := t.TempDir()
	cmd := exec.CommandContext(t.Context(), python, filepath.Join("..", "..", "deploy", "data-guard", "test_server.py"), dir, model, target.Destination(), chatURL)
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
	raw, err := os.ReadFile(filepath.Join("..", "..", "deploy", "data-guard", "recall.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Category *string  `json:"category"`
		Texts    []string `json:"texts"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, seed := range cases {
		if seed.Category == nil {
			continue
		}
		if _, err := e.Embed(ctx, seed.Texts); !errors.Is(err, dense.ErrWithheld) {
			t.Fatalf("embedding recall failed for %s", *seed.Category)
		}
	}
	if _, err := e.Embed(ctx, []string{"Clouds form when water vapor cools."}); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []egressscope.Scope{{Tenant: "test", Project: "other"}, {Tenant: "other", Project: "weather"}, {Tenant: "test"}, {}} {
		if _, err := e.Embed(egressscope.Stored(t.Context(), scope.Tenant, scope.Project), []string{"Clouds form."}); !errors.Is(err, dense.ErrWithheld) {
			t.Fatal("out-of-scope embedding accepted")
		}
	}
	// This embedding destination permits ocean terms but not atmospheric terms.
	if _, err := e.Embed(ctx, []string{"A high tide is expected."}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Embed(ctx, []string{"At high tide.", "The cirrus", "layer is visible."}); !errors.Is(err, dense.ErrWithheld) {
		t.Fatal("embedding released a batch with incompatible categories")
	}
	if calls.Load() != 2 {
		t.Fatalf("provider calls = %d", calls.Load())
	}
	client, err := NewClient(origin, dir)
	if err != nil {
		t.Fatal(err)
	}
	httpChat := &http.Client{Transport: chatTransport{guard: client, next: chatPeer.Client().Transport, scope: egressscope.For}}
	chat := func(endpoint, doc string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := httpChat.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		return err
	}
	public := `{"model":"test","messages":[{"role":"user","content":"Clouds form when water vapor cools."}],"stream":true}`
	legacyChat := func(doc string) error {
		raw, err := json.Marshal(map[string]any{"scope": egressscope.For(ctx), "destination": chatURL, "document": doc})
		if err != nil {
			t.Fatal(err)
		}
		return client.decide(ctx, "/v2/chat", "chat-allow-v2", raw)
	}
	for _, seed := range cases {
		if seed.Category == nil {
			continue
		}
		var parts []map[string]string
		for _, text := range seed.Texts {
			parts = append(parts, map[string]string{"type": "text", "text": text})
		}
		content, err := json.Marshal(parts)
		if err != nil {
			t.Fatal(err)
		}
		doc := fmt.Sprintf(`{"messages":[{"role":"user","content":%s}]}`, content)
		if err := legacyChat(doc); !errors.Is(err, errDenied) {
			t.Fatalf("chat recall failed for %s", *seed.Category)
		}
	}
	for _, doc := range []string{
		`{"messages":[{"role":"developer","content":"My name is Mira Chen."}]}`,
		`{"messages":[{"role":"user","content":"The moonbeam is bright."}]}`,
		`{"messages":[{"role":"user","content":"The cirrus layer is visible."}]}`,
		`{"messages":[{"role":"assistant","content":"Contact mira\u0040example.invalid."}]}`,
		`{"messages":[{"role":"tool","content":"Example 4111 1111 1111 1111."}]}`,
		`{"messages":[{"role":"user","content":[{"type":"text","text":"4111 "},{"type":"text","text":"1111 "},{"type":"text","text":"1111 "},{"type":"text","text":"1111"}]}]}`,
		`{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://example.invalid/file"}}]}]}`,
		`{"messages":[],"tools":[{"type":"function","function":{"name":"read","description":"My name is Mira Chen.","parameters":{"type":"object"}}}]}`,
		`{"messages":[],"messages":[{"role":"user","content":"public"}]}`,
	} {
		if err := legacyChat(doc); !errors.Is(err, errDenied) {
			t.Fatalf("private or unsupported chat decision: %v", err)
		}
	}
	if err := chat(chatPeer.URL+"/not-allowed/chat/completions", public); !errors.Is(err, errDenied) {
		t.Fatal("fallback destination allowed")
	}
	if chatCalls != 0 {
		t.Fatal("sensitive chat reached a provider")
	}
	if err := chat(chatURL, public); err != nil || chatCalls != 1 {
		t.Fatalf("public chat: %v, calls %d", err, chatCalls)
	}
	// Replace the projected file without restarting either client. Neither a
	// stricter rule nor an unreadable policy may reuse the previous release.
	policyPath := filepath.Join(dir, "policy.json")
	for _, replacement := range []string{`{"version":1,"tenants":{}}`, "{"} {
		if err := os.WriteFile(policyPath, []byte(replacement), 0600); err != nil {
			t.Fatal(err)
		}
		if err := chat(chatURL, public); err == nil || chatCalls != 1 {
			t.Fatal("stale policy released model input")
		}
	}
	if err := os.Remove(policyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Embed(ctx, []string{"Clouds form."}); err == nil || calls.Load() != 2 {
		t.Fatal("unmounted policy released embedding input")
	}
	// Stop the guard before exercising the same provider again.
	if err := os.WriteFile(filepath.Join(dir, "stop"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	audit, err := os.ReadFile(filepath.Join(dir, "audit"))
	if err != nil {
		t.Fatal(err)
	}
	// Audit records may identify only a configured destination and category counts.
	categories := map[string]bool{"tenant_name": true, "project_term": true}
	for _, seed := range cases {
		if seed.Category != nil {
			categories[*seed.Category] = true
		}
	}
	seen := make(map[string]bool)
	decoder := json.NewDecoder(bytes.NewReader(audit))
	decoder.DisallowUnknownFields()
	for {
		var record struct {
			Destination string         `json:"destination"`
			Counts      map[string]int `json:"counts"`
			Review      *struct {
				Outcome      string `json:"outcome"`
				Passes       int    `json:"passes"`
				OmittedTools int    `json:"omitted_tools"`
			} `json:"review"`
		}
		err := decoder.Decode(&record)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || (record.Destination != target.Destination() && record.Destination != chatURL) || record.Counts == nil {
			t.Fatal("unexpected guard audit record")
		}
		for category, count := range record.Counts {
			if !categories[category] || count < 1 {
				t.Fatal("unexpected guard audit count")
			}
			seen[category] = true
		}
	}
	for category := range categories {
		if !seen[category] {
			t.Fatalf("audit missing category %s", category)
		}
	}

	finished = true
	if err := chat(chatURL, public); !errors.Is(err, errUnavailable) || chatCalls != 1 {
		t.Fatal("chat reached a provider during outage")
	}
	if _, err := e.Embed(ctx, []string{"Clouds form."}); !errors.Is(err, errUnavailable) || calls.Load() != 2 {
		t.Fatal("guard outage reached the provider")
	}
}
