package github_test

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/pkg/integrations/github"
)

func TestPublicMergeHistoryVerifiesTheActorAndSkipsClosedPulls(t *testing.T) {
	const repo = "owner/project"
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	event := func(id, number int, public bool) string {
		return fmt.Sprintf(`{"type":"PullRequestEvent","public":%t,"created_at":%q,"actor":{"id":%d},"repo":{"name":%q},"payload":{"action":"closed","number":%d}}`,
			public, now.Format(time.RFC3339), id, repo, number)
	}
	pull := func(number, merger int, merged, private bool, at time.Time) string {
		return fmt.Sprintf(`{"number":%d,"title":"[docs] Improve\n the guide","merged":%t,"merged_at":%q,"merged_by":{"id":%d},"base":{"repo":{"full_name":%q,"private":%t}}}`,
			number, merged, at.Format(time.RFC3339), merger, repo, private)
	}
	hits := map[string]int{}
	client := &http.Client{Transport: labelTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.Method != http.MethodGet || r.Header.Get("Authorization") != "" {
			t.Fatalf("unexpected GitHub request: %s %s", r.Method, r.URL)
		}
		hits[r.URL.Path]++
		status, body := http.StatusOK, ""
		header := make(http.Header)
		switch r.URL.Path {
		case "/user/41":
			body = `{"id":41,"login":"renamed","type":"User"}`
		case "/users/renamed/events/public":
			if r.URL.Query().Get("page") == "1" {
				body = "[" + strings.Join([]string{event(41, 1, true), event(41, 2, true), event(41, 3, false), event(42, 4, true), event(41, 5, true)}, ",") + "]"
				header.Set("Link", `<https://other.invalid/follow-me>; rel="next"`)
			} else {
				body = "[" + strings.Join([]string{event(41, 5, true), event(41, 6, true), event(41, 7, true)}, ",") + "]"
			}
		case "/repos/owner/project/pulls/1":
			body = pull(1, 41, false, false, now)
		case "/repos/owner/project/pulls/2":
			body = pull(2, 42, true, false, now)
		case "/repos/owner/project/pulls/5":
			body = pull(5, 41, true, false, now.Add(-time.Hour))
		case "/repos/owner/project/pulls/6":
			body = pull(6, 41, true, true, now)
		case "/repos/owner/project/pulls/7":
			body = pull(7, 41, true, false, now)
		default:
			t.Fatalf("unexpected lookup: %s", r.URL)
		}
		return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	history, err := github.RecentPublicMerges(t.Context(), client, 41, now.Add(-24*time.Hour), 5)
	if err != nil {
		t.Fatal(err)
	}
	if history.Partial || len(history.Merges) != 2 || history.Merges[0].Number != 7 || history.Merges[1].Number != 5 ||
		history.Merges[0].Title != "[docs] Improve the guide" || hits["/repos/owner/project/pulls/5"] != 1 {
		t.Fatalf("history=%+v requests=%v", history, hits)
	}
}
