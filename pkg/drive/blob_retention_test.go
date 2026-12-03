package drive

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/blob"
	"github.com/urmzd/humagen/pkg/state"
)

func TestOfflineBlobRetentionPreservesEveryReference(t *testing.T) {
	t.Run("blob store", func(t *testing.T) {
		checkOfflineBlobReferences(t, state.NewMemory(), blob.NewMemory())
	})
	t.Run("embedded in state", func(t *testing.T) {
		st := state.NewMemory()
		checkOfflineBlobReferences(t, st, blob.NewState(st))
	})
}

func checkOfflineBlobReferences(t *testing.T, st state.Store, objects blob.Store) {
	t.Helper()
	ctx := t.Context()
	walker := objects.(blob.ObjectWalker)
	const tenant = "one"
	tree := Files("thread")
	put := func(label string) Change {
		t.Helper()
		hash := hashOf([]byte(label))
		if _, err := objects.Put(ctx, blobTenant(tenant), blobKey(hash), strings.NewReader(label), 128); err != nil {
			t.Fatal(err)
		}
		return Change{Path: label, Hash: hash}
	}
	write := func(namespace, key string, value any) {
		t.Helper()
		body, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.Write(ctx, namespace, state.Put(tenant, key, body)); err != nil {
			t.Fatal(err)
		}
	}
	entry := func(c Change) []Entry { return []Entry{{Path: c.Path, Hash: c.Hash}} }
	head, legacy, proposal, pin := put("version"), put("legacy"), put("proposal"), put("pin")
	checkpoint, staged, wrapped, refused := put("checkpoint"), put("staged"), put("wrapped"), put("refused")
	orphan, receiptOnly := put("pruned"), put("applied")
	write(nsTrees, versionKey(tree, 2), Version{Tree: tree, N: 2, Entries: entry(head)})
	write(nsVersions, versionKey(tree, 1), Version{Tree: tree, N: 1, Entries: entry(legacy)})
	write(nsTrees, proposalKey(tree, "p"), Proposal{Tree: tree, ID: "p", Changes: []Change{proposal}})
	a := WorkingActivity{Tenant: tenant, Thread: "thread", Run: "run", Key: "activity", Attempt: 1}
	pinKey, stage, published := a.keys()
	write(nsTrees, pinKey, Installed{Tenant: tenant, Mount: Mount{Tree: tree}, Entries: entry(pin)})
	write(nsTrees, a.checkpointKey(), []Change{checkpoint})
	write(nsTrees, stage, []Change{staged})
	a.Attempt++
	_, stage, _ = a.keys()
	raw, err := json.Marshal([]Change{wrapped})
	if err != nil {
		t.Fatal(err)
	}
	write(nsTrees, stage, stagedCheckpoint{Changes: raw})
	write(nsTrees, published, WorkingOutcome{Applied: []Change{receiptOnly}, Refused: []RefusedChange{{Change: refused}}})
	if _, err := objects.Put(ctx, blobTenant("other"), blobKey(orphan.Hash), strings.NewReader("pruned"), 128); err != nil {
		t.Fatal(err)
	}

	// Move the cutoff forward to treat the fixture as old.
	before := time.Now().Add(time.Hour)
	preview, err := retainBlobBatch(ctx, st, objects, walker, tenant, "", 20, before, false)
	if err != nil || preview.Candidates != 10 || preview.Unreferenced != 2 || preview.Deleted != 0 {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	for _, c := range []Change{orphan, receiptOnly} {
		if _, err := objects.Stat(ctx, blobTenant(tenant), blobKey(c.Hash)); err != nil {
			t.Fatalf("dry run lost %q: %v", c.Path, err)
		}
	}
	deleted := 0
	for after := ""; ; {
		result, err := retainBlobBatch(ctx, st, objects, walker, tenant, after, 3, before, true)
		if err != nil || result.Candidates > 3 {
			t.Fatalf("page: %+v, %v", result, err)
		}
		deleted += result.Deleted
		if result.Next == "" {
			break
		}
		if result.Next <= after {
			t.Fatalf("cursor did not advance: %q after %q", result.Next, after)
		}
		after = result.Next
	}
	if deleted != 2 {
		t.Fatalf("deleted %d, want two unreferenced objects", deleted)
	}
	for _, c := range []Change{head, legacy, proposal, pin, checkpoint, staged, wrapped, refused} {
		if _, err := objects.Stat(ctx, blobTenant(tenant), blobKey(c.Hash)); err != nil {
			t.Fatalf("sweep lost %q: %v", c.Path, err)
		}
	}
	if _, err := objects.Stat(ctx, blobTenant("other"), blobKey(orphan.Hash)); err != nil {
		t.Fatalf("sweep touched another tenant: %v", err)
	}
}

func TestOfflineBlobRetentionStopsOnUnreadableReferences(t *testing.T) {
	ctx := t.Context()
	st, objects := state.NewMemory(), blob.NewMemory()
	const tenant = "one"
	key := blobKey(hashOf([]byte("orphan")))
	if _, err := objects.Put(ctx, blobTenant(tenant), key, strings.NewReader("orphan"), 128); err != nil {
		t.Fatal(err)
	}
	if _, err := RetainBlobsOffline(ctx, st, objects, tenant, "", 10, true); !errors.Is(err, state.ErrNotFound) {
		t.Fatalf("uninitialized metadata store: %v", err)
	}
	if _, err := Open(st, objects); err != nil {
		t.Fatal(err)
	}
	result, err := RetainBlobsOffline(ctx, st, objects, tenant, "", 10, true)
	if err != nil || result.Candidates != 0 {
		t.Fatalf("fresh object: %+v, %v", result, err)
	}
	badVersion := versionKey(Files("thread"), 1)
	if err := st.Write(ctx, nsVersions, state.Put(tenant, badVersion, []byte("{"))); err != nil {
		t.Fatal(err)
	}
	result, err = retainBlobBatch(ctx, st, objects, objects, tenant, "", 10, time.Now().Add(time.Hour), true)
	if err == nil || result.Deleted != 0 {
		t.Fatalf("corrupt reference: %+v, %v", result, err)
	}
	if _, err := objects.Stat(ctx, blobTenant(tenant), key); errors.Is(err, blob.ErrNotFound) {
		t.Fatalf("incomplete mark phase deleted %q", key)
	} else if err != nil {
		t.Fatal(err)
	}
}
