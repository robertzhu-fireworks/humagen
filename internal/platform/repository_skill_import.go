package platform

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/urmzd/humagen-sdk/agent/projectcontext"
	"github.com/urmzd/humagen-sdk/agent/skills"
	"github.com/urmzd/humagen/internal/repoguidance"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/library"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/reposettings"
)

// RepositorySkillImport names the previewed package and destination project.
type RepositorySkillImport struct {
	Project string `json:"project"`
	SHA     string `json:"sha"`
	Hash    string `json:"hash"`
}

// ImportGitHubRepositorySkill copies a previewed repository package to a
// new, unpublished library draft. Existing skills keep their names and data.
func (p *Platform) ImportGitHubRepositorySkill(ctx context.Context, who auth.Principal, id, repo, name string, in RepositorySkillImport) (library.Revision, error) {
	if !projects.ValidSkill(name) || !validRepositorySkillSHA(in.SHA) || !strings.HasPrefix(in.Hash, "sha256:") || len(in.Hash) != len("sha256:")+64 || in.Project == "" {
		return library.Revision{}, library.ErrInvalid
	}
	project := projects.NameOf(in.Project)
	scope := library.Scope{Kind: "project", Project: project}
	if project == "" {
		scope.Kind = "workspace"
	}
	if err := p.LibraryScope(who, scope, true); err != nil {
		return library.Revision{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, guidanceTimeout)
	defer cancel()
	repository, policy, err := p.repositoryPreviewPolicy(ctx, who.Tenant, id, repo)
	if err != nil {
		return library.Revision{}, err
	}
	if policy.Skills != reposettings.SkillsOffer || len(policy.DiscoveryFormats()) == 0 {
		return library.Revision{}, library.ErrNotFound
	}
	st, err := p.repositoryPreviewSeat(who.Tenant, id)
	if err != nil {
		return library.Revision{}, err
	}
	api, ref, err := repositoryGuidanceReader(ctx, st, repository)
	if err != nil {
		return library.Revision{}, ErrRepositoryGuidanceUnavailable
	}
	manifest, tree, err := repoguidance.DiscoverGitHubTree(ctx, api, ref, in.SHA, projectcontext.WithFormats(policy.DiscoveryFormats()...))
	if errors.Is(err, repoguidance.ErrDefaultBranchChanged) {
		return library.Revision{}, fmt.Errorf("%w: the default branch changed; reopen the preview", library.ErrConflict)
	}
	if err != nil {
		return library.Revision{}, ErrRepositoryGuidanceUnavailable
	}
	for _, skill := range manifest.Skills {
		if skill.Package.Name != name || !importableRepositorySkill(skill) {
			continue
		}
		if skill.Package.Hash != in.Hash {
			return library.Revision{}, fmt.Errorf("%w: the offered package changed; reopen the preview", library.ErrConflict)
		}
		definition, err := repositorySkillDefinition(tree, skill)
		if err != nil {
			return library.Revision{}, err
		}
		source := manifest.Origin.Repository + "/" + skill.Path + "@" + manifest.Origin.Ref
		return p.draftSkill(who, scope, definition, 0, nil, library.ViaImport, source)
	}
	return library.Revision{}, library.ErrNotFound
}

func validRepositorySkillSHA(sha string) bool {
	if len(sha) != 40 && len(sha) != 64 {
		return false
	}
	_, err := hex.DecodeString(sha)
	return err == nil
}

func importableRepositorySkill(skill projectcontext.Skill) bool {
	return skill.Invocation == projectcontext.InvocationModel && path.Base(skill.Path) == skills.SkillFile && projects.ValidSkill(skill.Package.Name)
}

func repositorySkillDefinition(tree fs.FS, skill projectcontext.Skill) (library.Definition, error) {
	data, err := fs.ReadFile(tree, skill.Path)
	if err != nil {
		return library.Definition{}, ErrRepositoryGuidanceUnavailable
	}
	d := library.Definition{Skill: projects.Skill{Name: skill.Package.Name}, Files: []library.File{{Path: skills.SkillFile, Data: data}}}
	for _, file := range skill.Package.Resources {
		content, _, err := skill.Package.ReadResource(file.Path, library.MaxPackageFileBytes)
		if err != nil {
			return library.Definition{}, ErrRepositoryGuidanceUnavailable
		}
		d.Files = append(d.Files, library.File{Path: file.Path, Data: content})
	}
	return d, nil
}
