package app

import (
	"context"
	"strings"
	"testing"
	"time"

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
	if e, err := openEmbedder(ctx, Options{}, embedderFrom(t, "none", nil), none, false); err != nil || e != nil {
		t.Fatalf("none: %v %v", e, err)
	}
	if e, err := openEmbedder(ctx, Options{}, loaded{}, none, false); err != nil || e != nil {
		t.Fatalf("no file: %v %v", e, err)
	}
	e, err := openEmbedder(ctx, Options{}, embedderFrom(t, "hashing", spec.HashingEmbedder{Dimensions: 64}), none, false)
	if err != nil || e == nil || e.Dimensions() != 64 {
		t.Fatalf("hashing: %v %v", e, err)
	}
	key := func(k string) string {
		if k == embedderKeyEnv {
			return "secret"
		}
		return ""
	}
	e, err = openEmbedder(ctx, Options{}, embedderFrom(t, "openai", spec.OpenAIEmbedder{BaseURL: "http://127.0.0.1:1/v1", Model: "m", Dimensions: 8}), key, false)
	if err != nil || e == nil || e.Dimensions() != 8 {
		t.Fatalf("openai: %v %v", e, err)
	}
}

func TestPrimaryDeploymentCannotUseAnUnguardedEmbedder(t *testing.T) {
	none := func(string) string { return "" }
	e, err := openEmbedder(t.Context(), Options{}, embedderFrom(t, "openai", spec.OpenAIEmbedder{BaseURL: "https://example.invalid", Model: "m", Dimensions: 8}), none, true)
	if err == nil || e != nil {
		t.Fatal("configured a direct embedding provider without a data guard")
	}
}

func TestProtectedStartupRejectsAnInjectedEmbedder(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	o := Options{ctx: ctx, Platform: func(c *platform.Config) error {
		c.Embedder = dense.NewHashing(32)
		return nil
	}, running: func(*platform.Platform) { t.Error("unguarded embedder reached the running platform") }}
	err := serve(o, []string{"-auth=dev", "-addr=127.0.0.1:0", "-require-embedding-guard"}, serveDefaults{})
	if err == nil || !strings.Contains(err.Error(), "custom platform embedder lacks the deployment guard") {
		t.Fatalf("startup = %v", err)
	}
}
