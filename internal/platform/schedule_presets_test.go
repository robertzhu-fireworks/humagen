package platform_test

import (
	"errors"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/event"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/inbox"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/runs"
)

// A schedule that holds its posts for review, as a Weekly Update does, has
// its answer held as a draft that only the project's owners are shown and
// may publish, even where the project publishes what its agents post.
func TestAWeeklyUpdateWaitsForItsOwnersWhereTheProjectPublishes(t *testing.T) {
	p := recapping(t, "Field shipped two fixes\nThe export is faster.")
	run, err := p.Invoke(t.Context(), wire.NewEvent(wire.Raise{ID: "manual-1", Tenant: tenant, Agent: "recapper", Origin: runs.OriginManual, Text: "Draft this project's weekly update.", Actor: event.Actor{ID: "bob"}, Context: map[string]string{
		"cron_schedule": "field-weekly-update", "cron_expression": "41 8 * * 1", "created_by": "ada",
		runs.MetaProject: "Field", platform.MetaDeliver: platform.DeliverProject, platform.MetaAgentPosts: projects.AgentPostsReview,
	}}))
	if err != nil {
		t.Fatal(err)
	}
	done := await(t, p, run.ID, runs.Completed)
	var drafts []inbox.Message
	eventually(t, "no draft was raised", func() bool { drafts = about(p, done.ID); return len(drafts) > 0 })
	d := drafts[0]
	if len(drafts) != 1 || d.Broadcast || len(d.Parts) != 1 || d.Parts[0].Type != inbox.PartDraft || d.Parts[0].Draft.Subject != "Field shipped two fixes" {
		t.Fatalf("a weekly update in a project that publishes = %+v", drafts)
	}
	if _, err := p.InboxGet(bobSigned, d.ID); !errors.Is(err, inbox.ErrNotFound) {
		t.Fatalf("a member read the draft: %v", err)
	}
	if _, err := p.InboxGet(adaSigned, d.ID); err != nil {
		t.Fatalf("the project's owner cannot read the draft: %v", err)
	}
}
