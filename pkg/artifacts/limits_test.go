package artifacts

import (
	"encoding/base64"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/urmzd/humagen/pkg/state"
)

func limitedIndex(t *testing.T, st state.Store, limits artifactLimits) *Index {
	t.Helper()
	x, err := Open(st)
	if err != nil {
		t.Fatal(err)
	}
	x.limits = limits
	return x
}

func limitedPut(t *testing.T, x *Index, tenant, title, project string, within ...string) Artifact {
	t.Helper()
	id := x.NextID(tenant)
	a, err := x.Publish(tenant, Artifact{
		ID: id, Key: "artifacts/" + id, Thread: "thread", Title: title,
		Kind: Document, Project: project, Within: within,
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestLiveArtifactLimitsBoundDistinctTitlesAndProjects(t *testing.T) {
	t.Run("tenant", func(t *testing.T) {
		x := limitedIndex(t, nil, artifactLimits{tenant: 2, project: 2, retained: 4})
		first := limitedPut(t, x, "acme", "first.md", "")
		limitedPut(t, x, "acme", "second.md", "")
		id := x.NextID("acme")
		if _, err := x.Publish("acme", Artifact{ID: id, Key: "artifacts/" + id, Thread: "thread", Title: "third.md", Kind: Document}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("third live artifact = %v, want tenant limit", err)
		}
		if _, err := x.Delete("acme", first.ID); err != nil {
			t.Fatal(err)
		}
		limitedPut(t, x, "acme", "third.md", "")
	})

	t.Run("project ancestry", func(t *testing.T) {
		x := limitedIndex(t, nil, artifactLimits{tenant: 3, project: 1, retained: 6})
		limitedPut(t, x, "acme", "first.md", "Child A", "Parent")
		id := x.NextID("acme")
		_, err := x.Publish("acme", Artifact{
			ID: id, Key: "artifacts/" + id, Thread: "thread", Title: "second.md",
			Kind: Document, Project: "Child B", Within: []string{"Parent"},
		})
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("second artifact below Parent = %v, want project limit", err)
		}
		limitedPut(t, x, "acme", "ordinary.md", "Other")
	})
}

func TestLiveArtifactLimitIsAtomicAcrossProcesses(t *testing.T) {
	st := state.NewMemory()
	limits := artifactLimits{tenant: 1, project: 1, retained: 2}
	one := limitedIndex(t, st, limits)
	two := limitedIndex(t, st, limits)
	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i, x := range []*Index{one, two} {
		wg.Go(func() {
			<-start
			id := x.NextID("acme")
			_, err := x.Publish("acme", Artifact{
				ID: id, Key: "artifacts/" + id, Thread: "thread",
				Title: fmt.Sprintf("file-%d.md", i), Kind: Document,
			})
			errs <- err
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	succeeded, refused := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrInvalid):
			refused++
		default:
			t.Fatalf("publish = %v", err)
		}
	}
	if succeeded != 1 || refused != 1 {
		t.Fatalf("succeeded = %d, refused = %d", succeeded, refused)
	}
	u, err := one.Usage("acme")
	if err != nil || u.Count != 1 {
		t.Fatalf("usage = %+v, %v", u, err)
	}
}

func TestDeletedArtifactCursorsHaveBoundedRetention(t *testing.T) {
	x := limitedIndex(t, nil, artifactLimits{tenant: 2, project: 2, retained: 2})
	first := limitedPut(t, x, "acme", "first.md", "")
	if _, err := x.Delete("acme", first.ID); err != nil {
		t.Fatal(err)
	}
	second := limitedPut(t, x, "acme", "second.md", "")
	if _, err := x.Delete("acme", second.ID); err != nil {
		t.Fatal(err)
	}
	firstCursor := base64.RawURLEncoding.EncodeToString([]byte(first.ID))
	secondCursor := base64.RawURLEncoding.EncodeToString([]byte(second.ID))
	if _, _, err := x.Page("acme", Query{Before: firstCursor}); err != nil {
		t.Fatalf("cursor before retention expires = %v", err)
	}
	third := limitedPut(t, x, "acme", "third.md", "")
	if _, _, err := x.Page("acme", Query{Before: firstCursor}); !errors.Is(err, ErrCursor) {
		t.Fatalf("expired cursor = %v, want ErrCursor", err)
	}
	if _, _, err := x.Page("acme", Query{Before: secondCursor}); err != nil {
		t.Fatalf("recent deleted cursor = %v", err)
	}
	if n, err := x.retainedCount(t.Context(), "acme"); err != nil || n != 2 {
		t.Fatalf("retained records = %d, %v", n, err)
	}
	if _, err := x.Delete("acme", third.ID); err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		a := limitedPut(t, x, "acme", fmt.Sprintf("cycle-%d.md", i), "")
		if _, err := x.Delete("acme", a.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := x.retainedCount(t.Context(), "acme"); err != nil || n != 2 {
		t.Fatalf("retained records after cycles = %d, %v", n, err)
	}
}

func TestEmptyArtifactHasMinimumAllocation(t *testing.T) {
	x := limitedIndex(t, nil, artifactLimits{tenant: 2, project: 2, retained: 4})
	a := limitedPut(t, x, "acme", "empty.md", "")
	u, err := x.Usage("acme")
	if err != nil || u.Bytes != 1 || u.Count != 1 {
		t.Fatalf("empty usage = %+v, %v", u, err)
	}
	if _, err := x.Delete("acme", a.ID); err != nil {
		t.Fatal(err)
	}
	u, err = x.Usage("acme")
	if err != nil || u.Bytes != 0 || u.Count != 0 {
		t.Fatalf("usage after delete = %+v, %v", u, err)
	}
}
