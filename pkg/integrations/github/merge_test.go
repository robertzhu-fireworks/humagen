package github

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSquashMergeUsesExactHeadAndConfirmsGitHubResult(t *testing.T) {
	head := strings.Repeat("a", 40)
	commit := strings.Repeat("b", 40)
	for _, test := range []struct {
		name, base string
		draft      bool
		status     int
		writes     int
	}{
		{"approved head and base", "main", false, 200, 1},
		{"retargeted", "experimental", false, 200, 0},
		{"draft", "main", true, 200, 0},
		{"branch rule refusal", "main", false, 405, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			writes := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case r.Method == "GET" && r.URL.Path == "/repos/owner/repo/pulls/7":
					fmt.Fprintf(w, `{"state":"open","mergeable":true,"mergeable_state":"clean","draft":%t,"head":{"sha":%q},"base":{"ref":%q,"repo":{"full_name":"owner/repo"}}}`, test.draft, head, test.base)
				case r.Method == "PUT" && r.URL.Path == "/repos/owner/repo/pulls/7/merge":
					writes++
					var args map[string]string
					if err := json.NewDecoder(r.Body).Decode(&args); err != nil || args["sha"] != head || args["merge_method"] != "squash" {
						t.Errorf("unexpected merge payload: %v, %v", args, err)
					}
					w.WriteHeader(test.status)
					fmt.Fprintf(w, `{"merged":true,"sha":%q}`, commit)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			api := NewHTTPAPI("test", server.Client())
			api.base = server.URL
			got, err := api.SquashMergePull(t.Context(), Ref{Owner: "owner", Repo: "repo", Number: 7}, "main", head)
			if test.writes == 1 && test.status == 200 {
				if got != commit || err != nil {
					t.Fatalf("merge returned %q, %v", got, err)
				}
			} else if err == nil || got != "" {
				t.Fatalf("refused merge returned %q, %v", got, err)
			}
			if writes != test.writes {
				t.Errorf("sent %d writes, want %d", writes, test.writes)
			}
		})
	}
}
