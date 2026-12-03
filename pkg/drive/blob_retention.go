package drive

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/urmzd/humagen/pkg/blob"
	"github.com/urmzd/humagen/pkg/state"
)

const (
	driveContentPrefix = "drive/sha256/"
	blobGrace          = 24 * time.Hour
)

// BlobRetention reports the candidates in one batch. Next is a cursor for a
// further batch. Deleted counts objects this invocation successfully removed.
type BlobRetention struct {
	Candidates   int
	Unreferenced int
	Deleted      int
	Bytes        int64
	Next         string
}

// RetainBlobsOffline finds one bounded batch of old drive content a tenant
// no longer references. Before applying, stop every process sharing these
// stores, including other replicas and workers. Restart them only once the
// sweep has finished, so no in-flight write or positive cache spans deletion.
func RetainBlobsOffline(ctx context.Context, st state.Store, blobs blob.Store, tenant, after string, limit int, apply bool) (BlobRetention, error) {
	if tenant == "" || limit < 1 || limit > state.MaxList || (after != "" && contentHash(after) == "") {
		return BlobRetention{}, fmt.Errorf("%w: blob retention needs a tenant, a limit from 1 to %d and a drive object cursor", ErrInvalid, state.MaxList)
	}
	// A database whose Drive has never opened is not evidence that objects
	// in the configured bucket have no references.
	if _, err := st.Lookup(ctx, nsDir, "", listed); err != nil {
		return BlobRetention{}, fmt.Errorf("drive: verify the drive directory before collecting blobs: %w", err)
	}
	walker, ok := blobs.(blob.ObjectWalker)
	if !ok {
		return BlobRetention{}, fmt.Errorf("%w: blob store does not support walking objects", ErrInvalid)
	}
	before := time.Now().Add(-blobGrace)
	return retainBlobBatch(ctx, st, blobs, walker, tenant, after, limit, before, apply)
}

func retainBlobBatch(ctx context.Context, st state.Store, blobs blob.Store, walker blob.ObjectWalker, tenant, after string, limit int, before time.Time, apply bool) (BlobRetention, error) {
	var report BlobRetention
	candidates := make([]blob.Info, 0, limit)
	if err := walker.WalkObjects(ctx, blobTenant(tenant), driveContentPrefix, after, func(info blob.Info) bool {
		if contentHash(info.Key) == "" || info.At.IsZero() || !info.At.Before(before) {
			return true
		}
		if len(candidates) == limit {
			report.Next = candidates[len(candidates)-1].Key
			return false
		}
		candidates = append(candidates, info)
		return true
	}); err != nil {
		return report, fmt.Errorf("drive: enumerate blobs: %w", err)
	}
	report.Candidates = len(candidates)
	if len(candidates) == 0 {
		return report, nil
	}
	unreferenced := make(map[string]bool, len(candidates))
	for _, info := range candidates {
		unreferenced[contentHash(info.Key)] = true
	}
	// Complete both scans before deleting even one object. A record kept in a
	// legacy namespace or outside the tree directory can still name its bytes.
	for _, namespace := range []string{nsTrees, nsVersions} {
		if err := markBlobReferences(ctx, st, namespace, tenant, unreferenced); err != nil {
			report.Next = after
			return report, err
		}
	}
	for _, info := range candidates {
		if !unreferenced[contentHash(info.Key)] {
			continue
		}
		report.Unreferenced++
		report.Bytes += info.Size
		if !apply {
			continue
		}
		if err := ctx.Err(); err != nil {
			report.Next = after
			return report, err
		}
		if err := blobs.Delete(ctx, blobTenant(tenant), info.Key); err != nil {
			if errors.Is(err, blob.ErrNotFound) {
				continue
			}
			report.Next = after
			return report, fmt.Errorf("drive: remove unreferenced object %q: %w", info.Key, err)
		}
		report.Deleted++
	}
	return report, nil
}

func contentHash(key string) string {
	suffix, ok := strings.CutPrefix(key, driveContentPrefix)
	if !ok {
		return ""
	}
	dir, hash, ok := strings.Cut(suffix, "/")
	if !ok || !validContentHash(hash) || dir != hash[:2] {
		return ""
	}
	return hash
}

func validContentHash(hash string) bool {
	if len(hash) != 64 || strings.ToLower(hash) != hash {
		return false
	}
	_, err := hex.DecodeString(hash)
	return err == nil
}

func markBlobReferences(ctx context.Context, st state.Store, namespace, tenant string, candidates map[string]bool) error {
	mark := func(hash string) error {
		if !validContentHash(hash) {
			return fmt.Errorf("%w: invalid drive content hash", ErrInvalid)
		}
		delete(candidates, hash)
		return nil
	}
	for after := ""; ; {
		rows, cursor, err := st.List(ctx, namespace, tenant, state.Query{After: after, Limit: MaxPage})
		if err != nil {
			return fmt.Errorf("drive: scan %s: %w", namespace, err)
		}
		for _, row := range rows {
			if err := markBlobRecord(row, namespace, mark); err != nil {
				return fmt.Errorf("drive: inspect %s record %q: %w", namespace, row.Key, err)
			}
		}
		if cursor == "" {
			return nil
		}
		after = cursor
	}
}

func markBlobRecord(row state.Record, namespace string, mark func(string) error) error {
	_, kind, ok := strings.Cut(row.Key, "#")
	if !ok || (namespace == nsVersions && !strings.HasPrefix(kind, "v/")) {
		return fmt.Errorf("%w: unknown drive record", ErrInvalid)
	}
	tag, _, _ := strings.Cut(kind, "/")
	entries := func(items []Entry) error {
		for _, entry := range items {
			if err := mark(entry.Hash); err != nil {
				return err
			}
		}
		return nil
	}
	changes := func(items []Change) error {
		for _, change := range items {
			if !change.Delete {
				if err := mark(change.Hash); err != nil {
					return err
				}
			}
		}
		return nil
	}
	decode := func(into any) error {
		// An object or array of the wrong shape must not silently decode to an
		// empty live set. Reject unknown fields and JSON null for objects.
		if raw := bytes.TrimSpace(row.Value); len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
			return fmt.Errorf("%w: empty drive record", ErrInvalid)
		}
		decoder := json.NewDecoder(bytes.NewReader(row.Value))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(into); err != nil {
			return err
		}
		if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
			return fmt.Errorf("%w: trailing data in drive record", ErrInvalid)
		}
		return nil
	}
	switch tag {
	case "v":
		var version Version
		if err := decode(&version); err != nil {
			return err
		}
		if version.N < 1 {
			return fmt.Errorf("%w: missing drive version", ErrInvalid)
		}
		return entries(version.Entries)
	case "p":
		var proposal Proposal
		if err := decode(&proposal); err != nil {
			return err
		}
		if proposal.ID == "" {
			return fmt.Errorf("%w: missing drive proposal", ErrInvalid)
		}
		return changes(proposal.Changes)
	case "pin":
		var base Installed
		if err := decode(&base); err != nil {
			return err
		}
		if base.Tenant != row.Tenant || base.Mount.Tree.Kind != FilesKind {
			return fmt.Errorf("%w: missing working-file base", ErrInvalid)
		}
		return entries(base.Entries)
	case "checkpoint", "stage":
		items, _, err := decodeStagedChanges(row.Value)
		if err != nil {
			return err
		}
		return changes(items)
	case "published":
		var outcome WorkingOutcome
		if err := decode(&outcome); err != nil {
			return err
		}
		for _, refused := range outcome.Refused {
			if !refused.Change.Delete {
				if err := mark(refused.Change.Hash); err != nil {
					return err
				}
			}
		}
		return nil
	case "h", "imported", "publication", "finished":
		return nil
	default:
		return fmt.Errorf("%w: unknown drive record", ErrInvalid)
	}
}
