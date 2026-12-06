package github

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// PullMergeAPI is the write on a reviewed pull request's exact head.
type PullMergeAPI interface {
	SquashMergePull(context.Context, Ref, string, string) (string, error)
}

// SquashMergePull checks the current destination and head before asking
// GitHub to squash the pull request. GitHub rechecks the head atomically
// and applies its repository rules with the installation's permissions.
func (a *HTTPAPI) SquashMergePull(ctx context.Context, ref Ref, base, head string) (string, error) {
	pull := fmt.Sprintf("/repos/%s/%s/pulls/%d", url.PathEscape(ref.Owner), url.PathEscape(ref.Repo), ref.Number)
	var state struct {
		State          string `json:"state"`
		MergeState     string `json:"mergeable_state"`
		Mergeable      bool   `json:"mergeable"`
		Draft          bool   `json:"draft"`
		Merged         bool   `json:"merged"`
		MergeCommitSHA string `json:"merge_commit_sha"`
		Head           struct {
			SHA string `json:"sha"`
		} `json:"head"`
		Base struct {
			Ref  string `json:"ref"`
			Repo struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"base"`
	}
	found, err := a.readLinkedWriter(ctx, pull, &state)
	if err != nil {
		return "", err
	}
	if !found || state.Head.SHA != head || state.Base.Ref != base || !strings.EqualFold(state.Base.Repo.FullName, ref.Owner+"/"+ref.Repo) {
		return "", fmt.Errorf("github: the pull request or its approved head and base changed")
	}
	if state.Merged && state.MergeCommitSHA != "" {
		return state.MergeCommitSHA, nil
	}
	if state.State != "open" || state.Draft {
		return "", fmt.Errorf("github: the pull request must be open and ready for review")
	}
	if !state.Mergeable || state.MergeState != "clean" {
		return "", fmt.Errorf("github: the pull request is not ready to merge; check required reviews, checks and conflicts")
	}
	payload, _ := json.Marshal(map[string]string{"sha": head, "merge_method": "squash"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, a.base+pull+"/merge", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	client := *a.http
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return ErrReadRedirected }
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("github: check whether the pull request merged before retrying: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("github: merge refused (HTTP %d); check the pull request and its repository rules", resp.StatusCode)
	}
	var result struct {
		Merged bool   `json:"merged"`
		SHA    string `json:"sha"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil || !result.Merged || result.SHA == "" {
		return "", fmt.Errorf("github: did not confirm a merge commit")
	}
	return result.SHA, nil
}
