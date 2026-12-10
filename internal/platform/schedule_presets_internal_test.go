package platform

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/urmzd/humagen-sdk/orchestration/connectors/cron"
)

// A preset's schedule is named for its workspace and project, as a
// schedule's name is unique across workspaces, and runs on Monday morning
// at a minute its name decides: never :00 or :30, and spread over the hour.
func TestAPresetIsNamedAndTimedForItsWorkspace(t *testing.T) {
	minutes := map[int]bool{}
	for i := range 500 {
		sum := presetSum(PresetWeeklyUpdate, "acme", fmt.Sprintf("Project %d", i))
		at, rest, _ := strings.Cut(presetCron(sum), " ")
		minute, err := strconv.Atoi(at)
		if err != nil || rest != "8 * * 1" || minute < 1 || minute > 59 || minute == 30 {
			t.Fatalf("a preset runs at %q", presetCron(sum))
		}
		minutes[minute] = true
	}
	if len(minutes) < 40 {
		t.Fatalf("presets run at only %d minutes of the hour", len(minutes))
	}

	for project, want := range map[string]string{
		"Field": "field", "Company news": "company-news", "__x__": "x", "---": "project", strings.Repeat("A", 63): strings.Repeat("a", 40),
	} {
		if got := presetSlug(project); got != want {
			t.Errorf("presetSlug(%q) = %q, want %q", project, got, want)
		}
	}
	acme, globex := presetSum(PresetWeeklyUpdate, "acme", "Field"), presetSum(PresetWeeklyUpdate, "globex", "Field")
	if presetName("field-weekly-update", acme) == presetName("field-weekly-update", globex) {
		t.Fatal("two workspaces' Weekly Updates of a project named alike share a schedule name")
	}
	if presetName("weekly-brief", presetSum(PresetWeeklyBrief, "acme", "ana")) == presetName("weekly-brief", presetSum(PresetWeeklyBrief, "acme", "bob")) {
		t.Fatal("two people's Weekly Briefs share a schedule name")
	}
	for _, project := range []string{"Field", strings.Repeat("A", 63), "a b c"} {
		sum := presetSum(PresetWeeklyUpdate, "acme", project)
		name := presetName(presetSlug(project)+"-weekly-update", sum)
		if err := (cron.Schedule{Name: name, Tenant: "acme", Expression: presetCron(sum)}).Validate(); err != nil || len(name) > 63 {
			t.Errorf("%q is not a schedule's name: %v", name, err)
		}
	}
}

// What a Weekly Update asks: a headline, what changed, what is open and
// what needs a decision, from project_changes, and NONE when nothing
// changed, which posts nothing. A Weekly Brief asks the same shape of the
// workspace's own reads.
func TestThePresetsAskForTheirShape(t *testing.T) {
	for _, want := range []string{"project_changes", "headline", "What changed", "What is open", "Needs a decision", "reply NONE"} {
		if !strings.Contains(weeklyUpdateText, want) {
			t.Errorf("the Weekly Update does not ask for %q", want)
		}
	}
	for _, want := range []string{"runs_summary", "list_alerts", "headline", "reply NONE"} {
		if !strings.Contains(weeklyBriefText, want) {
			t.Errorf("the Weekly Brief does not ask for %q", want)
		}
	}
	if _, _, post := announcementOf("NONE"); post {
		t.Fatal("an answer of NONE is posted")
	}
}
