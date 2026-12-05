package app

import (
	"encoding/json"
	"github.com/urmzd/humagen/pkg/credref"
	"github.com/urmzd/humagen/pkg/spec"
	"slices"
	"testing"
)

// Only a declared block that allows a native tool is offered to the platform
// as a native model: default deny.
func TestOnlyABlockThatAllowsANativeToolIsANativeModel(t *testing.T) {
	cfg := spec.Config{Platforms: []spec.Platform{{Metadata: spec.Metadata{Name: "default"}, Spec: spec.PlatformSpec{Models: []spec.Model{
		{Slot: spec.Slot{Kind: "google", Block: json.RawMessage(`{"key": {"ref": "env:K"}, "native_tools": ["web_search"]}`)}, ModelShared: spec.ModelShared{Name: "gemini"}},
		{Slot: spec.Slot{Kind: "anthropic", Block: json.RawMessage(`{"key": {"ref": "env:K"}}`)}, ModelShared: spec.ModelShared{Name: "claude"}},
	}}}}}
	ext, err := fileExtensions(t.Context(), Options{}, cfg, credref.Resolver{LookupEnv: func(string) (string, bool) { return "k", true }}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ext.Providers["gemini"] == nil || ext.Providers["claude"] == nil {
		t.Fatalf("providers = %v", ext.ProviderNames())
	}
	if _, ok := ext.Native["claude"]; ok {
		t.Fatal("a block that allows no native tool is a native model")
	}
	if n, ok := ext.Native["gemini"]; !ok || !slices.Equal(n.Allowed, []string{spec.NativeWebSearch}) {
		t.Fatalf("native = %+v", ext.Native)
	}
}

func TestWorkloadIdentityDoesNotProbeWithAnAPIKey(t *testing.T) {
	for _, kind := range []string{"openai", "anthropic"} {
		for _, source := range []string{"gcp", "file"} {
			b := spec.ModelBlock{WorkloadIdentity: &spec.WorkloadIdentity{Source: source}}
			if modelProbe(kind, b, credref.Resolver{}) != nil {
				t.Fatalf("%s/%s: unexpected key probe", kind, source)
			}
		}
	}
}
