// Package repoguidance discovers repository instructions and skills and saves
// the snapshot a run pins. The caller checks repository policy and chooses
// the canonical repository before reading its default branch.
package repoguidance

import (
	"context"
	"encoding/hex"
	"fmt"
	"io/fs"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/urmzd/saige/agent/projectcontext"
	"github.com/urmzd/saige/flow/connectors/github"
)

const githubReadTimeout = 2 * time.Second

// GitHubAPI is the read-only API required to discover guidance at a default
// branch commit. A repository reference may omit the issue number.
type GitHubAPI interface {
	github.TreeAPI
	ReadDefaultBranch(context.Context, github.Ref) (github.RepositoryBase, error)
}

// DiscoverGitHub reads the default branch head of the selected repository.
// The same deadline applies to the head, tree, and file reads.
func DiscoverGitHub(ctx context.Context, api GitHubAPI, ref github.Ref, opts ...projectcontext.Option) (projectcontext.Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, githubReadTimeout)
	defer cancel()

	repository := github.Ref{Owner: ref.Owner, Repo: ref.Repo}
	base, err := api.ReadDefaultBranch(ctx, repository)
	if err != nil {
		return projectcontext.Manifest{}, fmt.Errorf("repository guidance: resolve default branch: %w", err)
	}
	if base.Name == "" {
		return projectcontext.Manifest{}, fmt.Errorf("repository guidance: default branch is missing")
	}

	fsys, err := github.TreeFS(ctx, api, repository, base.SHA)
	if err != nil {
		return projectcontext.Manifest{}, fmt.Errorf("repository guidance: read default branch tree: %w", err)
	}
	origin := projectcontext.Origin{
		Repository: "github.com/" + strings.ToLower(repository.String()),
		Ref:        base.SHA,
		Reader:     "github-tree",
	}
	return projectcontext.Discover(ctx, fsys, origin, opts...)
}

// DiscoverCheckout reads an immutable default-branch checkout. The caller
// selects the checkout and vouches that its repository and commit match.
func DiscoverCheckout(ctx context.Context, fsys fs.FS, origin projectcontext.Origin, opts ...projectcontext.Option) (projectcontext.Manifest, error) {
	if !validOrigin(origin.Repository, origin.Ref) {
		return projectcontext.Manifest{}, fmt.Errorf("repository guidance: checkout needs a repository and full commit SHA")
	}
	origin.Reader = "checkout"
	return projectcontext.Discover(ctx, fsys, origin, opts...)
}

func validOrigin(repository, ref string) bool {
	return repository != "" && len(repository) <= 512 && utf8.ValidString(repository) &&
		strings.TrimSpace(repository) == repository && !strings.ContainsAny(repository, "\x00\r\n") &&
		(validHex(ref, 40) || validHex(ref, 64))
}

func validHex(value string, size int) bool {
	if len(value) != size {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
