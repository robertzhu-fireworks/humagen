package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/dataguard"
	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/dense"
	"github.com/urmzd/humagen/pkg/spec"
)

func embedderFrom(t *testing.T, kind string, block any) loaded {
	t.Helper()
	var l loaded
	l.cfg.System.Spec.Knowledge.Embedder = spec.Slot{Kind: kind}
	if block != nil {
		l.cfg.System.Spec.Knowledge.Embedder.Block = spec.MustJSON(block)
	}
	return l
}

func TestTheSpecChoosesTheEmbedder(t *testing.T) {
	ctx := context.Background()
	none := func(string) string { return "" }
	if e, err := openUnprotectedEmbedder(ctx, Options{}, embedderFrom(t, "none", nil), none); err != nil || e != nil {
		t.Fatalf("none: %v %v", e, err)
	}
	if e, err := openUnprotectedEmbedder(ctx, Options{}, loaded{}, none); err != nil || e != nil {
		t.Fatalf("no file: %v %v", e, err)
	}
	e, err := openUnprotectedEmbedder(ctx, Options{}, embedderFrom(t, "hashing", spec.HashingEmbedder{Dimensions: 64}), none)
	if err != nil || e == nil || e.Dimensions() != 64 {
		t.Fatalf("hashing: %v %v", e, err)
	}
	key := func(k string) string {
		if k == embedderKeyEnv {
			return "secret"
		}
		return ""
	}
	e, err = openUnprotectedEmbedder(ctx, Options{}, embedderFrom(t, "openai", spec.OpenAIEmbedder{BaseURL: "http://127.0.0.1:1/v1", Model: "m", Dimensions: 8}), key)
	if err != nil || e == nil || e.Dimensions() != 8 {
		t.Fatalf("openai: %v %v", e, err)
	}
}

func TestPrimaryDeploymentCannotUseAnUnguardedEmbedder(t *testing.T) {
	none := func(string) string { return "" }
	e, err := openProtectedEmbedder(t.Context(), embedderFrom(t, "openai", spec.OpenAIEmbedder{BaseURL: "https://example.invalid", Model: "m", Dimensions: 8}), none)
	if err == nil || e != nil {
		t.Fatal("configured a direct embedding provider without a data guard")
	}
}

func TestProtectedStartupRejectsAnInjectedEmbedder(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	o := Options{ctx: ctx, Platform: func(c *platform.Config) error {
		c.UnprotectedEmbedder = dense.NewHashing(32)
		return nil
	}, running: func(*platform.Platform) { t.Error("unguarded embedder reached the running platform") }}
	err := serve(o, []string{"-auth=dev", "-addr=127.0.0.1:0", "-require-embedding-guard"}, serveDefaults{})
	if err == nil || !strings.Contains(err.Error(), "custom platform embedder lacks the deployment guard") {
		t.Fatalf("startup = %v", err)
	}
}

// Widening the protected slot back to a raw embedder breaks this build.
var _ *dataguard.Embedding = platform.Config{}.Embedder

func TestCustomEmbedderOnlyAvailableWithoutGuard(t *testing.T) {
	const kind = "custom-embedding"
	want := dense.NewHashing(16)
	opts := Options{Kinds: map[string]map[string]Factory{spec.SlotEmbedder: {
		kind: func(context.Context, json.RawMessage) (any, error) { return want, nil },
	}}}
	l := embedderFrom(t, kind, nil)
	getenv := func(string) string { return "" }
	if got, err := openUnprotectedEmbedder(t.Context(), opts, l, getenv); got != want || err != nil {
		t.Fatalf("custom embedder: %v, %v", got, err)
	}
	if got, err := openProtectedEmbedder(t.Context(), l, getenv); got != nil || err == nil {
		t.Fatal("guarded deployment accepted custom transport")
	}
}

func TestPlatformRejectsIncompleteEmbeddingProtection(t *testing.T) {
	for _, cfg := range []platform.Config{
		{Embedder: &dataguard.Embedding{}},
		{RequirePrimaryPerson: true, UnprotectedEmbedder: dense.NewHashing(16)},
	} {
		if p, err := platform.New(cfg); err == nil {
			_ = p.Close()
			t.Fatal("platform accepted incomplete embedding protection")
		}
	}
}
