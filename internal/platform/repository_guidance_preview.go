package platform

import (
	"context"
	"errors"

	"github.com/urmzd/humagen-sdk/agent/projectcontext"
	"github.com/urmzd/humagen/pkg/clients"
	"github.com/urmzd/humagen/pkg/reposettings"
)

// ErrRepositoryGuidanceUnavailable reports a failure to read the default
// branch, without exposing the upstream error or credential.
var ErrRepositoryGuidanceUnavailable = errors.New("repository guidance could not be read")

const maxRepositoryGuidancePreviewFiles = 128

// GitHubRepositoryContextPreview is a read-only view of the repository's
// currently configured guidance at a default branch commit.
type GitHubRepositoryContextPreview struct {
	Repository string                               `json:"repository"`
	Enabled    bool                                 `json:"enabled"`
	SHA        string                               `json:"sha,omitempty"`
	Files      []GitHubRepositoryContextPreviewFile `json:"files"`
	Truncated  bool                                 `json:"truncated,omitempty"`
}

// GitHubRepositoryContextPreviewFile lists metadata only. Repository text,
// descriptions, script contents, and upstream errors are never serialized.
type GitHubRepositoryContextPreviewFile struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Name   string `json:"name,omitempty"`
	Format string `json:"format,omitempty"`
	Hash   string `json:"hash,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// GitHubRepositoryContext reads only a covered, readable repository and
// only when the saved settings opt into guidance.
func (p *Platform) GitHubRepositoryContext(ctx context.Context, tenant, id, repo string) (GitHubRepositoryContextPreview, error) {
	ctx, cancel := context.WithTimeout(ctx, guidanceTimeout)
	defer cancel()
	name, policy, err := p.repositoryPreviewPolicy(ctx, tenant, id, repo)
	if err != nil {
		return GitHubRepositoryContextPreview{}, err
	}
	out := GitHubRepositoryContextPreview{Repository: name, Enabled: policy.Enabled(), Files: []GitHubRepositoryContextPreviewFile{}}
	if !out.Enabled || len(policy.DiscoveryFormats()) == 0 {
		return out, nil
	}
	st, err := p.repositoryPreviewSeat(tenant, id)
	if err != nil {
		return GitHubRepositoryContextPreview{}, err
	}
	manifest, err := p.discoverRepositoryGuidance(ctx, st, name, policy)
	if err != nil {
		return GitHubRepositoryContextPreview{}, ErrRepositoryGuidanceUnavailable
	}
	out.SHA = manifest.Origin.Ref
	out.Files, out.Truncated = repositoryGuidancePreviewFiles(manifest)
	return out, nil
}

func (p *Platform) repositoryPreviewPolicy(ctx context.Context, tenant, id, repo string) (string, reposettings.RepoContext, error) {
	c, err := p.githubClient(tenant, id)
	if err != nil {
		return "", reposettings.RepoContext{}, err
	}
	name, kept, installed, covered, err := p.coveredRepo(ctx, c, repo)
	if err != nil {
		return "", reposettings.RepoContext{}, err
	}
	if !covered || !c.Enabled || !p.readableElsewhere(tenant, name) {
		return "", reposettings.RepoContext{}, clients.ErrNotFound
	}
	return name, repositoryView(c, name, kept, installed, covered).RepoContext, nil
}

func (p *Platform) repositoryPreviewSeat(tenant, id string) (*seat, error) {
	surface := p.surfaces["github"]
	if surface == nil {
		return nil, ErrRepositoryGuidanceUnavailable
	}
	st := surface.seat(tenant, id)
	if st == nil {
		return nil, ErrRepositoryGuidanceUnavailable
	}
	if _, enabled := p.currentInstallation(st.client); !enabled {
		return nil, clients.ErrNotFound
	}
	return st, nil
}

func repositoryGuidancePreviewFiles(m projectcontext.Manifest) ([]GitHubRepositoryContextPreviewFile, bool) {
	files := make([]GitHubRepositoryContextPreviewFile, 0)
	seen := make(map[GitHubRepositoryContextPreviewFile]struct{})
	truncated := false
	add := func(f GitHubRepositoryContextPreviewFile) {
		if _, exists := seen[f]; exists {
			return
		}
		if len(files) == maxRepositoryGuidancePreviewFiles {
			truncated = true
			return
		}
		seen[f] = struct{}{}
		files = append(files, f)
	}
	for _, i := range m.Instructions {
		for _, path := range i.Paths {
			add(GitHubRepositoryContextPreviewFile{Path: path, Kind: "instruction", Format: string(i.Format), Hash: i.Hash})
		}
		for _, imported := range i.Imports {
			add(GitHubRepositoryContextPreviewFile{Path: imported.Path, Kind: "import", Hash: imported.Hash})
		}
	}
	for _, skill := range m.Skills {
		kind := "skill"
		name := ""
		if importableRepositorySkill(skill) {
			name = skill.Package.Name
		}
		if skill.Invocation == projectcontext.InvocationPerson {
			kind = "command"
		}
		add(GitHubRepositoryContextPreviewFile{Path: skill.Path, Kind: kind, Name: name, Format: string(skill.Format), Hash: skill.Package.Hash})
	}
	for _, agent := range m.Agents {
		add(GitHubRepositoryContextPreviewFile{Path: agent.Path, Kind: "agent", Format: string(agent.Format), Hash: agent.Hash})
	}
	for _, skipped := range m.Skipped {
		add(GitHubRepositoryContextPreviewFile{Path: skipped.Path, Kind: "skipped", Reason: string(skipped.Reason)})
	}
	return files, truncated
}
