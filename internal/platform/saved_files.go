package platform

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/urmzd/humagen/pkg/audit"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/state"
)

// SavedFileSource identifies the exact bytes to keep. Working files use their
// revision hash. Scratchpads and saved files use their version number.
type SavedFileSource struct {
	Kind     string `json:"kind"`
	Thread   string `json:"thread,omitempty"`
	Project  string `json:"project,omitempty"`
	File     string `json:"file"`
	Version  int64  `json:"version,omitempty"`
	Revision string `json:"revision,omitempty"`
}

func (p *Platform) SavedFilesTree(who auth.Principal, scope, project string) (drive.Tree, error) {
	if scope != "my-files" && scope != "project-files" {
		return drive.Tree{}, drive.ErrInvalid
	}
	return p.MemoryTree(who, scope, project, "")
}

func (p *Platform) ReadSavedFile(ctx context.Context, who auth.Principal, tree drive.Tree, version int64, file string) (WorkspaceFileBytes, error) {
	if !tree.IsStorage() || !who.Can(auth.RunsRead) {
		return WorkspaceFileBytes{}, drive.ErrNotFound
	}
	data, entry, err := p.Drive.ReadFile(ctx, who.Tenant, p.MemoryActor(who), tree, version, file)
	if err != nil {
		return WorkspaceFileBytes{}, err
	}
	return WorkspaceFileBytes{Path: entry.Path, Mime: sniff(entry.Path, data), Revision: entry.Hash, Data: data}, nil
}

// SaveFile commits the specified bytes, preserving the caller's base version.
func (p *Platform) SaveFile(ctx context.Context, who auth.Principal, tree drive.Tree, file string, base int64, data []byte, source *SavedFileSource) (drive.Version, error) {
	file, err := drive.CleanPath(file)
	if err != nil || base < 0 || !tree.IsStorage() {
		return drive.Version{}, drive.ErrInvalid
	}
	if !p.MayWriteMemory(ctx, who, tree) {
		return drive.Version{}, drive.ErrForbidden
	}
	origin := "upload"
	if source != nil {
		data, err = p.savedSourceBytes(ctx, who, *source)
		if err != nil {
			return drive.Version{}, err
		}
		origin = source.Kind
	}
	attempt, err := p.BeginAudit(who, audit.Change{
		Action: "file.save", Resource: "file", ID: tree.Key(), Subject: who.Subject,
		Project: tree.Project, Rule: string(auth.RunsWrite),
		After: map[string]string{"file": file, "origin": origin},
	})
	if err != nil {
		return drive.Version{}, err
	}
	out, err := p.Drive.Commit(ctx, who.Tenant, p.MemoryActor(who), tree, drive.CommitInput{
		Base: base, Changes: []drive.Change{{Path: file, Data: data}},
		By: who.Subject, At: p.now(), Origin: origin,
	})
	if auditErr := attempt.Finish(err); auditErr != nil {
		p.LogAuditCompletionFailure(auditErr)
	}
	return out, err
}

func (p *Platform) savedSourceBytes(ctx context.Context, who auth.Principal, source SavedFileSource) ([]byte, error) {
	switch source.Kind {
	case "working-file":
		file, err := p.WorkspaceFileBytes(ctx, who, source.Thread, source.File)
		if err == nil && (source.Revision == "" || source.Revision != file.Revision) {
			return nil, drive.ErrConflict
		}
		return file.Data, err
	case "scratchpad":
		pad, err := p.ConversationScratchpad(ctx, who, source.Thread, source.File)
		if err == nil && source.Version != pad.Version {
			return nil, drive.ErrConflict
		}
		return []byte(pad.Content), err
	case "artifact":
		if !who.Can(auth.ArtifactsRead) {
			return nil, drive.ErrNotFound
		}
		artifact, data, err := p.OpenArtifact(ctx, who, source.File)
		if err == nil && int64(artifact.Version) != source.Version {
			return nil, drive.ErrConflict
		}
		return data, err
	case "my-files", "project-files":
		if source.Version < 1 {
			return nil, drive.ErrInvalid
		}
		tree, err := p.SavedFilesTree(who, source.Kind, source.Project)
		if err != nil {
			return nil, err
		}
		file, err := p.ReadSavedFile(ctx, who, tree, source.Version, source.File)
		return file.Data, err
	default:
		return nil, drive.ErrInvalid
	}
}

const fileShareNamespace = "file-shares"

// FileShare grants a person access to one saved revision. Later drafts do not
// inherit the grant. The content remains in the owner's versioned tree.
type FileShare struct {
	ID        string `json:"id"`
	Owner     string `json:"owner"`
	Recipient string `json:"recipient"`
	File      string `json:"file"`
	Version   int64  `json:"version"`
}

func fileShareKey(direction, person string) string {
	return direction + "/" + url.PathEscape(person) + "/"
}

func (p *Platform) ShareSavedFile(ctx context.Context, who auth.Principal, recipient, file string, version int64) (FileShare, error) {
	recipient = strings.TrimSpace(recipient)
	if handle, ok := strings.CutPrefix(recipient, "@"); ok {
		person, err := p.People.ByHandle(who.Tenant, handle)
		if err != nil {
			return FileShare{}, drive.ErrNotFound
		}
		recipient = person.Subject
	}
	if who.Kind != auth.User || who.Subject == "" || recipient == "" || recipient == who.Subject || len(recipient) > 255 || strings.ContainsRune(recipient, 0) || version < 1 {
		return FileShare{}, drive.ErrInvalid
	}
	if _, err := p.People.Get(who.Tenant, recipient); err != nil {
		return FileShare{}, drive.ErrNotFound
	}
	saved, err := p.ReadSavedFile(ctx, who, drive.PersonalFiles(who.Subject), version, file)
	if err != nil {
		return FileShare{}, err
	}
	share := FileShare{ID: rand.Text(), Owner: who.Subject, Recipient: recipient, File: saved.Path, Version: version}
	value, err := json.Marshal(share)
	if err != nil {
		return FileShare{}, err
	}
	out := fileShareKey("out", share.Owner) + share.ID
	in := fileShareKey("in", share.Recipient) + share.ID
	err = p.changeFileShare(ctx, who, "file.share", share.ID,
		state.PutAt(who.Tenant, out, value, state.Missing),
		state.PutAt(who.Tenant, in, value, state.Missing))
	return p.shownFileShare(who.Tenant, share), err
}

func (p *Platform) FileShares(ctx context.Context, who auth.Principal, outgoing bool, cursor string) ([]FileShare, string, error) {
	if who.Kind != auth.User || who.Subject == "" {
		return nil, "", drive.ErrNotFound
	}
	direction := "in"
	if outgoing {
		direction = "out"
	}
	prefix := fileShareKey(direction, who.Subject)
	rows, next, err := p.fileShares.List(ctx, fileShareNamespace, who.Tenant, state.Query{
		Prefix: prefix, After: cursor, Limit: 100,
	})
	if err != nil {
		return nil, "", err
	}
	shares := make([]FileShare, 0, len(rows))
	for _, row := range rows {
		var share FileShare
		if err := json.Unmarshal(row.Value, &share); err != nil {
			return nil, "", err
		}
		shares = append(shares, p.shownFileShare(who.Tenant, share))
	}
	return shares, next, nil
}

// Only directory handles leave the server. A subject can contain an address.
func (p *Platform) shownFileShare(tenant string, share FileShare) FileShare {
	handle := func(subject string) string {
		if person, err := p.People.Get(tenant, subject); err == nil {
			return person.Handle
		}
		return ""
	}
	share.Owner, share.Recipient = handle(share.Owner), handle(share.Recipient)
	return share
}

func (p *Platform) OpenFileShare(ctx context.Context, who auth.Principal, id string) (WorkspaceFileBytes, error) {
	share, _, err := p.fileShare(ctx, who, "in", id)
	if err != nil {
		return WorkspaceFileBytes{}, err
	}
	data, entry, err := p.Drive.ReadFile(ctx, who.Tenant, drive.Actor{Subject: share.Owner}, drive.PersonalFiles(share.Owner), share.Version, share.File)
	if err != nil {
		return WorkspaceFileBytes{}, err
	}
	// Check the grant again after reading bytes from the blob store.
	if _, _, err := p.fileShare(ctx, who, "in", id); err != nil {
		return WorkspaceFileBytes{}, err
	}
	return WorkspaceFileBytes{Path: entry.Path, Mime: sniff(entry.Path, data), Revision: entry.Hash, Data: data}, nil
}

func (p *Platform) RevokeFileShare(ctx context.Context, who auth.Principal, id string) error {
	share, row, err := p.fileShare(ctx, who, "out", id)
	if err != nil {
		return err
	}
	return p.changeFileShare(ctx, who, "file.revoke", share.ID,
		state.DeleteAt(who.Tenant, row.Key, row.Version),
		state.DeleteAt(who.Tenant, fileShareKey("in", share.Recipient)+share.ID, row.Version))
}

func (p *Platform) changeFileShare(ctx context.Context, who auth.Principal, action, id string, ops ...state.Op) error {
	attempt, err := p.BeginAudit(who, audit.Change{Action: action, Resource: "file-share", ID: id, Subject: who.Subject, Rule: string(auth.RunsWrite)})
	if err != nil {
		return err
	}
	err = p.fileShares.Write(ctx, fileShareNamespace, ops...)
	if auditErr := attempt.Finish(err); auditErr != nil {
		p.LogAuditCompletionFailure(auditErr)
	}
	if errors.Is(err, state.ErrConflict) {
		return drive.ErrConflict
	}
	return err
}

func (p *Platform) fileShare(ctx context.Context, who auth.Principal, direction, id string) (FileShare, state.Record, error) {
	if who.Kind != auth.User || who.Subject == "" || len(id) != 26 {
		return FileShare{}, state.Record{}, drive.ErrNotFound
	}
	row, err := p.fileShares.Lookup(ctx, fileShareNamespace, who.Tenant, fileShareKey(direction, who.Subject)+id)
	if errors.Is(err, state.ErrNotFound) {
		err = drive.ErrNotFound
	}
	if err != nil {
		return FileShare{}, state.Record{}, err
	}
	var share FileShare
	if err := json.Unmarshal(row.Value, &share); err != nil {
		return FileShare{}, state.Record{}, fmt.Errorf("file share: %w", err)
	}
	return share, row, nil
}
