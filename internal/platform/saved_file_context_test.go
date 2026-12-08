package platform

import (
	"strings"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/runtime"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/threads"
)

func TestSavedFileContextReadsOnlyPinnedPrivateSources(t *testing.T) {
	const tenant, person = "acme", "ana"
	policy, err := auth.ParsePolicy("recall", `role viewer { allow read on runs }
grant viewer to subject "ana"`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(Config{Workspace: t.TempDir(), Policy: policy})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	ctx := t.Context()
	who := drive.Actor{Subject: person}
	tree := drive.PersonalFiles(person)
	for i, data := range []string{"accepted evidence", "edited draft"} {
		if _, err := p.Drive.Commit(ctx, tenant, who, tree, drive.CommitInput{
			Base: int64(i), Changes: []drive.Change{{Path: "release.md", Data: []byte(data)}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	current := ownPrivateRun(t, p, tenant, person)
	tool := p.savedFileContextTool(runtime.Request{Tenant: tenant, RunID: current})
	if found, err := tool.Execute(ctx, map[string]any{"query": "release"}); err != nil || !strings.Contains(found, `"version":2`) {
		t.Fatalf("search = %q, %v", found, err)
	}
	in := map[string]any{"file": "release.md", "version": "1"}
	if found, err := tool.Execute(ctx, in); err != nil || !strings.Contains(found, "accepted evidence") || strings.Contains(found, "edited draft") {
		t.Fatalf("pinned read = %q, %v", found, err)
	}
	if run, err := p.Runs.Get(tenant, current); err != nil || !run.UsesPrivateContext() || !p.threadMarked(tenant, run.Thread) {
		t.Fatalf("private source read left no privacy mark: %v", err)
	}
	shared := recordRunIn(t, p, tenant, "lead", person, threads.Thread{
		Visibility: threads.Shared, Participants: participantsNamed(person, "ben"),
	})
	tool = p.savedFileContextTool(runtime.Request{Tenant: tenant, RunID: shared})
	if found, err := tool.Execute(ctx, in); err == nil || found != "" {
		t.Fatalf("shared run read private files: %q, %v", found, err)
	}
}
