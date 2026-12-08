package platform

import (
	"bytes"
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/urmzd/humagen-sdk/orchestration/attachment"
	"github.com/urmzd/humagen-sdk/orchestration/attachment/intake"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/threads"
)

const (
	MaxUploads     = 5
	MaxUploadBytes = 25 << 20
)

// Upload carries bytes supplied with this message or a saved-file reference.
// The server authorizes and snapshots the reference when the person posts.
type Upload struct {
	Name  string           `json:"name"`
	Data  []byte           `json:"data,omitempty"`
	Kind  string           `json:"kind,omitempty"`
	Saved *SavedAttachment `json:"saved,omitempty"`
}

// SavedAttachment resolves to a particular drive version or an active share.
type SavedAttachment struct {
	Scope   string `json:"scope,omitempty"`
	Project string `json:"project,omitempty"`
	File    string `json:"file,omitempty"`
	Version int64  `json:"version,omitempty"`
	Share   string `json:"share,omitempty"`
}

func checkUploads(uploads []Upload) error {
	if len(uploads) > MaxUploads {
		return fmt.Errorf("%w: at most %d uploaded files", threads.ErrInvalid, MaxUploads)
	}
	total := 0
	for _, f := range uploads {
		total += len(f.Data)
		if ref := f.Saved; ref != nil {
			if len(f.Data) != 0 || f.Kind != "" || f.Name == "" || len(f.Name) > 512 ||
				ref.Share == "" && (ref.File == "" || ref.Version < 1 || ref.Scope != "my-files" && ref.Scope != "project-files") ||
				ref.Share != "" && (ref.File != "" || ref.Scope != "" || ref.Project != "" || ref.Version != 0) {
				return fmt.Errorf("%w: attach one saved file version or a share", threads.ErrInvalid)
			}
			continue
		}
		if f.Name == "" || len(f.Name) > 512 || len(f.Data) == 0 || total > MaxUploadBytes {
			return fmt.Errorf("%w: uploads need a name and nonempty bytes, at most %d bytes in total", threads.ErrInvalid, MaxUploadBytes)
		}
		if f.Kind != "" && f.Kind != string(attachment.KindOf(attachment.Sniff(f.Data, f.Name))) {
			return fmt.Errorf("%w: uploaded bytes do not match their content kind", threads.ErrInvalid)
		}
	}
	return nil
}

// storeUploads is called only after the target conversation's posting checks.
// Stored references survive retries and carry the same bytes into later turns.
func (p *Platform) storeUploads(ctx context.Context, who auth.Principal, uploads []Upload) ([]attachment.Attachment, error) {
	if err := checkUploads(uploads); err != nil {
		return nil, err
	}
	total := 0
	var out []attachment.Attachment
	for _, f := range uploads {
		data, name := f.Data, f.Name
		if ref := f.Saved; ref != nil {
			file, err := p.readSavedAttachment(ctx, who, *ref)
			if err != nil {
				return nil, err
			}
			data, name = file.Data, path.Base(file.Path)
		}
		total += len(data)
		if total > MaxUploadBytes || len(data) == 0 {
			return nil, fmt.Errorf("%w: attachments must contain bytes and fit within %d bytes in total", threads.ErrInvalid, MaxUploadBytes)
		}
		a, err := intake.Store(ctx, p.files, who.Tenant, bytes.NewReader(data), intake.Meta{Name: name, MaxBytes: MaxUploadBytes})
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (p *Platform) readSavedAttachment(ctx context.Context, who auth.Principal, ref SavedAttachment) (WorkspaceFileBytes, error) {
	var file WorkspaceFileBytes
	var err error
	if ref.Share != "" {
		file, err = p.OpenFileShare(ctx, who, ref.Share)
	} else {
		var treeErr error
		tree, treeErr := p.SavedFilesTree(who, ref.Scope, ref.Project)
		if treeErr != nil {
			return WorkspaceFileBytes{}, fmt.Errorf("%w: saved file is unavailable", threads.ErrNotFound)
		}
		file, err = p.ReadSavedFile(ctx, who, tree, ref.Version, ref.File)
	}
	if err != nil {
		return WorkspaceFileBytes{}, fmt.Errorf("%w: saved file is unavailable", threads.ErrNotFound)
	}
	return file, nil
}

func uploadText(text string, uploads []Upload) string {
	if strings.TrimSpace(text) != "" || len(uploads) == 0 {
		return text
	}
	return "Please inspect the attached files."
}
