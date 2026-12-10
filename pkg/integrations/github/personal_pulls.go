package github

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// PersonalPulls contains only pulls independently verified against the linked user.
type PersonalPulls struct {
	NextPage     int `json:"next_page,omitempty"`
	Open, Merged []PersonalPull
	Partial      bool
}
type PersonalPull struct {
	MergedAt   *time.Time `json:"merged_at,omitempty"`
	Repository string
	Number     int
	Title      string
	Draft      bool
	Head       string
	Workflows  []WorkflowRun `json:",omitempty"`
}
type PersonalPullAPI interface {
	PersonalPulls(context.Context, Ref, int64, time.Time, bool, int) (PersonalPulls, bool, error)
}

func (a *HTTPAPI) PersonalPulls(ctx context.Context, ref Ref, id int64, since time.Time, workflows bool, pageNumber int) (PersonalPulls, bool, error) {
	var result PersonalPulls
	repo := ref.Owner + "/" + ref.Repo
	if pageNumber < 1 || pageNumber > 200 || !historyRepo.MatchString(repo) || ref.Repo == "." || ref.Repo == ".." {
		return result, false, fmt.Errorf("invalid repository")
	}
	login, permission, err := a.linkedPermission(ctx, ref, id)
	switch permission {
	case "read", "triage", "write", "maintain", "admin":
	default:
		return result, false, err
	}
	for _, merged := range []bool{false, true} {
		filter := "is:open author:" + login
		if merged {
			filter = "is:merged merged:>=" + since.UTC().Format("2006-01-02")
		}
		var matches struct {
			Total   int  `json:"total_count"`
			Partial bool `json:"incomplete_results"`
			Items   []struct{ Number int }
		}
		path := fmt.Sprintf("/search/issues?sort=updated&order=desc&per_page=5&page=%d&q=", pageNumber) + url.QueryEscape("repo:"+repo+" is:pr "+filter)
		found, err := a.readLinkedWriter(ctx, path, &matches)
		if err != nil || !found {
			result.Partial = true
			continue
		}
		result.Partial = result.Partial || matches.Partial
		if matches.Total > 5*pageNumber {
			result.Partial = true
			if pageNumber < 200 {
				result.NextPage = pageNumber + 1
			}
		}
		for _, match := range matches.Items[:min(len(matches.Items), 5)] {
			if match.Number < 1 {
				continue
			}
			var pull struct {
				publicPull
				State string
				Draft bool
				User  struct{ ID int64 }
				Head  struct{ SHA string }
			}
			found, err := a.readLinkedWriter(ctx, fmt.Sprintf("/repos/%s/pulls/%d", repo, match.Number), &pull)
			if err != nil || !found {
				result.Partial = true
				continue
			}
			if pull.Number != match.Number || !strings.EqualFold(pull.Base.Repo.Name, repo) {
				continue
			}
			title := []rune(strings.Join(strings.Fields(pull.Title), " "))
			row := PersonalPull{Repository: repo, Number: pull.Number, Title: string(title[:min(240, len(title))]), Draft: pull.Draft, Head: pull.Head.SHA}
			if merged {
				if pull.Merged && pull.MergedBy.ID == id && !pull.At.Before(since) {
					row.MergedAt = &pull.At
					result.Merged = append(result.Merged, row)
				}
				continue
			}
			if pull.State != "open" || pull.User.ID != id {
				continue
			}
			if workflows && len(row.Head) == 40 {
				ref.Number = pull.Number
				page, err := a.WorkflowRuns(ReadWhereNamed(ctx), ref, row.Head, 1)
				if err != nil || page.NextPage != 0 {
					result.Partial = true
				}
				if err == nil {
					for _, run := range page.Runs {
						if run.HeadSHA == row.Head && len(row.Workflows) < 10 {
							row.Workflows = append(row.Workflows, run)
						} else {
							result.Partial = true
						}
					}
				}
			}
			result.Open = append(result.Open, row)
		}
	}
	_, permissionAfter, err := a.linkedPermission(ctx, ref, id)
	if err != nil || permissionAfter != permission {
		return PersonalPulls{}, false, err
	}
	return result, true, nil
}
