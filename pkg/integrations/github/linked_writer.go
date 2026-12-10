package github

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/urmzd/humagen-sdk/orchestration/address"
)

// LinkedWriterAPI checks a repository permission for a durable GitHub user ID.
type LinkedWriterAPI interface {
	CanWriteAs(context.Context, Ref, int64) (bool, error)
}

// CanWriteAs resolves a linked ID to its current login, then checks that
// GitHub's repository permission is for the same ID. A renamed or reassigned
// login cannot transfer the grant to a different account.
func (a *HTTPAPI) CanWriteAs(ctx context.Context, ref Ref, id int64) (bool, error) {
	_, permission, err := a.linkedPermission(ctx, ref, id)
	return permission == "write" || permission == "admin", err
}

func (a *HTTPAPI) linkedPermission(ctx context.Context, ref Ref, id int64) (string, string, error) {
	var account struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	found, err := a.readLinkedWriter(ctx, fmt.Sprintf("/user/%d", id), &account)
	if err != nil || !found {
		return "", "", err
	}
	if account.ID != id || id <= 0 || address.ValidWorkspace(account.Login) != nil {
		return "", "", fmt.Errorf("github: could not verify the linked GitHub identity")
	}
	var collaborator struct {
		Permission string `json:"permission"`
		User       struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	path := fmt.Sprintf("/repos/%s/%s/collaborators/%s/permission", url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), url.PathEscape(account.Login))
	found, err = a.readLinkedWriter(ctx, path, &collaborator)
	if err != nil || !found {
		return "", "", err
	}
	if collaborator.User.ID != id {
		return "", "", nil
	}
	return account.Login, collaborator.Permission, nil
}

func (a *HTTPAPI) readLinkedWriter(ctx context.Context, path string, result any) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+path, nil)
	if err != nil {
		return false, err
	}
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	client := *a.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return ErrReadRedirected }
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("github: could not check linked repository access: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound:
		return false, nil
	case http.StatusOK:
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(result); err != nil {
			return false, fmt.Errorf("github: could not read linked repository access")
		}
		return true, nil
	default:
		return false, fmt.Errorf("github: could not check linked repository access (HTTP %d)", resp.StatusCode)
	}
}
