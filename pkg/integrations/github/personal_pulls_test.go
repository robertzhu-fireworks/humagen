package github

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPersonalPullsVerifiesPrivateRepositoryUserAndMerger(t *testing.T) {
	for _, revoked := range []bool{false, true} {
		checks := 0
		client := &http.Client{Transport: appRoundTripFunc(func(r *http.Request) (*http.Response, error) {
			body := ""
			switch r.URL.Path {
			case "/user/42":
				body = `{"id":42,"login":"ana"}`
			case "/repos/acme/site/collaborators/ana/permission":
				checks++
				body = `{"user":{"id":42},"permission":"read"}`
				if revoked && checks == 2 {
					body = `{"user":{"id":54},"permission":"read"}`
				}
			case "/search/issues":
				if !strings.Contains(r.URL.Query().Get("q"), "repo:acme/site ") {
					t.Fatal(r.URL)
				}
				if strings.Contains(r.URL.Query().Get("q"), "is:open author:ana") {
					body = `{"total_count":1,"items":[{"number":1}]}`
				} else {
					body = `{"total_count":7,"items":[{"number":2},{"number":3}]}`
				}
			case "/repos/acme/site/pulls/1":
				body = `{"number":1,"title":"open","state":"open","user":{"id":42},"base":{"repo":{"full_name":"acme/site","private":true}}}`
			case "/repos/acme/site/pulls/2", "/repos/acme/site/pulls/3":
				n := 2
				id := 42
				if strings.HasSuffix(r.URL.Path, "/3") {
					n = 3
					id = 99
				}
				body = fmt.Sprintf(`{"number":%d,"title":"merged","merged":true,"merged_at":"2026-11-30T00:00:00Z","merged_by":{"id":%d},"base":{"repo":{"full_name":"acme/site","private":true}}}`, n, id)
			default:
				t.Fatal(r.URL)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		})}
		result, allowed, err := NewHTTPAPI("fixture", client).PersonalPulls(t.Context(), Ref{Owner: "acme", Repo: "site"}, 42, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), false, 1)
		if err != nil || allowed == revoked {
			t.Fatalf("allowed %v error %v", allowed, err)
		}
		if revoked {
			if len(result.Open)+len(result.Merged) != 0 {
				t.Fatal("returned revoked data")
			}
			continue
		}
		if len(result.Open) != 1 || result.Open[0].Number != 1 || len(result.Merged) != 1 || result.Merged[0].Number != 2 || !result.Partial || result.NextPage != 2 {
			t.Fatal(result)
		}
	}
}
