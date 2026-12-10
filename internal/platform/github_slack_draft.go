package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/urmzd/humagen-sdk/agent/types"
	transport "github.com/urmzd/humagen-sdk/orchestration/connectors/github"
	"github.com/urmzd/humagen-sdk/orchestration/runtime"
	"github.com/urmzd/humagen-sdk/orchestration/turn/native"
	"github.com/urmzd/humagen/pkg/accounts"
	"github.com/urmzd/humagen/pkg/integrations/github"
	"github.com/urmzd/humagen/pkg/runs"
)

const ToolGitHubDraftBase = "github_draft_base"

func (p *Platform) slackDraftRun(req runtime.Request) (runs.Run, error) {
	run, err := p.Runs.Get(req.Tenant, req.RunID)
	if err != nil || run.Agent != req.Agent() || !req.Park || IsEvaluation(run) || !p.linkedSlackDMRun(run) || p.foreign(req.Tenant, req.RunID) || p.aloneWith(req, personOf(run.Actor)) != nil {
		return runs.Run{}, errDraftUnavailable
	}
	if _, err = p.Accounts.Of(req.Tenant, accounts.GitHub, personOf(run.Actor)); err != nil {
		return runs.Run{}, errDraftUnavailable
	}
	return run, nil
}

func (p *Platform) slackDraftOffered(turn *ToolTurn) error {
	req := turn.Request
	if _, err := p.slackDraftRun(req); err == nil {
		for _, st := range p.surfaces[github.Name].all() {
			if p.githubWriteSeat(st, req.Tenant, req.Agent(), "", ToolGitHubDraft) {
				return nil
			}
		}
	}
	return &notOffered{err: errDraftUnavailable, note: "Link Slack and GitHub, then use a private DM with the draft PR action enabled."}
}

func (p *Platform) slackDraftBaseTool(req runtime.Request) types.Tool {
	return &types.ToolFunc{Def: types.ToolDef{Name: ToolGitHubDraftBase, Description: "Read the current default branch and commit for a draft PR that the requester can open from this private Slack DM.", Parameters: schema([]string{"repository"}, map[string]string{"repository": "Exact GitHub owner/repository"})}, Fn: func(ctx context.Context, args map[string]any) (string, error) {
		run, err := p.slackDraftRun(req)
		if err != nil {
			return "", err
		}
		repo := arg(args, "repository")
		if !validDraftRepo(repo) || !p.readableElsewhere(req.Tenant, repo) {
			return "", errDraftUnavailable
		}
		owner, name, _ := strings.Cut(repo, "/")
		ref := github.Ref{Owner: owner, Repo: name}
		chosen, api, err := p.githubWriteAPI(ctx, req, ref, ToolGitHubDraft, errDraftUnavailable)
		if err != nil {
			return "", err
		}
		person := personOf(run.Actor)
		account, err := p.Accounts.Of(req.Tenant, accounts.GitHub, person)
		if err != nil {
			return "", errDraftUnavailable
		}
		if err = p.authorizeLinkedFixPull(ctx, api, req.Tenant, person, account.ID, ref); err != nil {
			return "", err
		}
		base, err := draftDefaultBranch(ctx, api, ref)
		if err != nil {
			return "", err
		}
		if _, err := p.slackDraftRun(req); err != nil {
			return "", err
		}
		if !p.githubWriteSeat(chosen, req.Tenant, req.Agent(), repo, ToolGitHubDraft) || !p.readableElsewhere(req.Tenant, repo) {
			return "", errDraftUnavailable
		}
		if err := p.authorizeLinkedFixPull(ctx, api, req.Tenant, person, account.ID, ref); err != nil {
			return "", err
		}
		return fmt.Sprintf("%s branch %s at %s", repo, base.Name, base.SHA), nil
	}}
}

func (p *Platform) slackDraftRequest(req runtime.Request, run runs.Run, args map[string]any) (githubDraft, error) {
	repo, base, sha := arg(args, "repository"), arg(args, "base"), arg(args, "base_sha")
	raw, title, body := arg(args, "changes"), arg(args, "title"), arg(args, "body")
	if len(args) != 6 || !validDraftRepo(repo) || !mergeBranch.MatchString(base) || !transport.ValidCheckoutRef(base) || !mergeHead.MatchString(sha) || len(title) > 180 || strings.TrimSpace(title) == "" || strings.ContainsAny(title, "\r\n") || len(raw) > native.MaxQuestionText || len(body) > native.MaxQuestionText {
		return githubDraft{}, errDraftUnavailable
	}
	owner, name, _ := strings.Cut(repo, "/")
	if !p.readableElsewhere(req.Tenant, repo) {
		return githubDraft{}, errDraftUnavailable
	}
	grants := 0
	for _, st := range p.surfaces[github.Name].all() {
		if p.githubWriteSeat(st, req.Tenant, req.Agent(), repo, ToolGitHubDraft) {
			grants++
		}
	}
	if grants != 1 {
		return githubDraft{}, errDraftUnavailable
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var changes transport.ChangeRequest
	if err := dec.Decode(&changes); err != nil || dec.Decode(new(any)) != io.EOF || len(changes.Files) == 0 || len(changes.Files) > 20 || strings.TrimSpace(changes.Message) == "" {
		return githubDraft{}, errors.New("provide a JSON commit message and up to 20 text file changes")
	}
	// Show the parsed values that GitHub will receive, including the exact file bytes.
	encoded, err := json.Marshal(changes)
	if err != nil {
		return githubDraft{}, err
	}
	prompt := fmt.Sprintf("Open a draft pull request in %s against %s at %s?\nTitle: %q\nDescription: %q\nExact changes: %s", repo, base, sha, title, body, encoded)
	if len(prompt) > native.MaxQuestionText {
		return githubDraft{}, errors.New("the changes exceed the inline approval limit; use a private coding session for a larger change")
	}
	return githubDraft{ref: github.Ref{Owner: owner, Repo: name}, person: personOf(run.Actor), prompt: prompt, request: transport.DraftPullRequest{Base: transport.RepositoryBase{Name: base, SHA: sha}, Title: title, Body: body, Changes: changes}}, nil
}

func draftDefaultBranch(ctx context.Context, api github.API, ref github.Ref) (transport.RepositoryBase, error) {
	reader, ok := api.(interface {
		ReadDefaultBranch(context.Context, github.Ref) (transport.RepositoryBase, error)
	})
	if !ok {
		return transport.RepositoryBase{}, errDraftUnavailable
	}
	return reader.ReadDefaultBranch(ctx, ref)
}

func validDraftRepo(repo string) bool {
	_, name, _ := strings.Cut(repo, "/")
	return mergeRepo.MatchString(repo) && name != "." && name != ".."
}
