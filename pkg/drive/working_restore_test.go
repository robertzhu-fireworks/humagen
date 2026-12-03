package drive_test

import (
	"errors"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/state"
)

func TestWorkingRestorePreservesModeAndRefusesStaleContent(t *testing.T) {
	d := openOn(t, state.NewMemory())
	ctx := t.Context()
	tree := drive.Files("shared-room")
	commit := func(changes ...drive.Change) drive.Version {
		t.Helper()
		v, err := d.Commit(ctx, "acme", drive.System, tree, drive.CommitInput{Base: drive.Head, Changes: changes})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	original := commit(drive.Change{Path: "script.sh", Data: []byte("echo original"), Executable: true})
	source, _ := original.Lookup("script.sh")
	plain := commit(put("script.sh", "echo original"))
	current, _ := plain.Lookup("script.sh")
	commit(put("other.txt", "concurrent independent edit"))
	in := drive.WorkingRestore{
		Path: "script.sh", Version: original.N, Source: source.WorkingRevision(), Current: current.WorkingRevision(),
	}
	wrong := in
	wrong.Source.Executable = false
	if _, err := d.RestoreWorkingFile(ctx, "acme", drive.System, tree.Thread, wrong, "", time.Now()); !errors.Is(err, drive.ErrConflict) {
		t.Fatalf("source with a different mode = %v", err)
	}
	v, err := d.RestoreWorkingFile(ctx, "acme", drive.System, tree.Thread, in, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	restored, _ := v.Lookup(in.Path)
	if restored != source || v.Restored != original.N || v.N != 4 {
		t.Fatalf("restored version = %+v", v)
	}
	if _, ok := v.Lookup("other.txt"); !ok {
		t.Fatal("restore erased an unrelated edit")
	}
	if _, err := d.RestoreWorkingFile(ctx, "acme", drive.System, tree.Thread, in, "", time.Now()); !errors.Is(err, drive.ErrConflict) {
		t.Fatalf("stale observed mode = %v", err)
	}
}

func TestWorkingPublicationFencesConcurrentAndStaleRestore(t *testing.T) {
	shared := state.NewMemory()
	restore, publish := openOn(t, shared), openOn(t, shared)
	ctx := t.Context()
	tree := drive.Files("shared-room")
	original, err := restore.Commit(ctx, "acme", drive.System, tree, drive.CommitInput{
		Base: drive.Head, Changes: []drive.Change{put("note.md", "retired content")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restore.Commit(ctx, "acme", drive.System, tree, drive.CommitInput{
		Base: drive.Head, Changes: []drive.Change{{Path: "note.md", Delete: true}},
	}); err != nil {
		t.Fatal(err)
	}
	rev, _ := original.Lookup("note.md")
	in := drive.WorkingRestore{Path: rev.Path, Version: original.N, Source: rev.WorkingRevision()}
	old, err := restore.WorkingPublicationVersion(ctx, "acme", tree.Thread)
	if err != nil {
		t.Fatal(err)
	}
	endFirst, err := publish.BeginWorkingPublication("acme", tree.Thread, 1)
	if err != nil {
		t.Fatal(err)
	}
	endSecond, err := publish.BeginWorkingPublication("acme", tree.Thread, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := endFirst(); err != nil {
		t.Fatal(err)
	}
	in.Publication, err = restore.WorkingPublicationVersion(ctx, "acme", tree.Thread)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restore.RestoreWorkingFile(ctx, "acme", drive.System, tree.Thread, in, "", time.Now()); !errors.Is(err, drive.ErrConflict) {
		t.Fatalf("restore while second publish holds the fence = %v", err)
	}
	if err := endSecond(); err != nil {
		t.Fatal(err)
	}
	in.Publication = old
	if _, err := restore.RestoreWorkingFile(ctx, "acme", drive.System, tree.Thread, in, "", time.Now()); !errors.Is(err, drive.ErrConflict) {
		t.Fatalf("a restore authorized before publication = %v", err)
	}
	// A new authorization after a rejected publication may still restore
	// in the private conversation.
	in.Publication, err = restore.WorkingPublicationVersion(ctx, "acme", tree.Thread)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := restore.RestoreWorkingFile(ctx, "acme", drive.System, tree.Thread, in, "", time.Now()); err != nil {
		t.Fatal(err)
	}
}
