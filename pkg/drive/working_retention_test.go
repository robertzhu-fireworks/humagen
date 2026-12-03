package drive_test

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/blob"
	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/state"
)

func TestWorkingFileRetentionSweepsOtherReplicasAndKeepsPinnedTrees(t *testing.T) {
	st, blobs := state.NewMemory(), blob.NewMemory()
	ctx := t.Context()
	now := time.Now().UTC()
	open := func() *drive.Store {
		t.Helper()
		d, err := drive.Open(st, blobs, drive.WithClock(func() time.Time { return now }))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	writer, leader := open(), open()
	save := func(tenant string, tree drive.Tree) {
		t.Helper()
		_, err := writer.Commit(ctx, tenant, drive.System, tree, drive.CommitInput{
			Base: drive.Head, Changes: []drive.Change{put("note.md", "content")},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	stale := drive.Files("old")
	used := drive.Files("used")
	pinned := drive.Files("pinned")
	memory := drive.Conversation("old")
	for _, tree := range []drive.Tree{stale, used, pinned, memory} {
		save("acme", tree)
	}
	save("globex", stale)
	badDirectory, err := json.Marshal(memory)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Write(ctx, "drive.dir", state.Put("acme", drive.Files("a-corrupt").Key(), badDirectory)); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	a := drive.WorkingActivity{Tenant: "acme", Thread: pinned.Thread, Run: "r", Key: "turn", Attempt: 1}
	if err := writer.InstallWorkingActivity(ctx, a, drive.RootTarget(root)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(8 * 24 * time.Hour)
	if _, err := writer.OpenWorkingFiles(ctx, "acme", used.Thread, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := leader.RetainWorkingFiles(ctx, now.Add(-7*24*time.Hour)); !errors.Is(err, drive.ErrInvalid) {
		t.Fatalf("retention did not report the bad directory entry: %v", err)
	}
	for _, check := range []struct {
		tenant string
		tree   drive.Tree
		want   int64
	}{
		{"acme", stale, 0}, {"globex", stale, 0},
		{"acme", used, 1}, {"acme", pinned, 1}, {"acme", memory, 1},
	} {
		head, err := writer.Head(ctx, check.tenant, drive.System, check.tree)
		if err != nil || head.N != check.want {
			t.Fatalf("%s %s head = %d, %v, want %d", check.tenant, check.tree.Key(), head.N, err, check.want)
		}
	}
}
