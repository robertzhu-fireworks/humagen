package httpapi

import (
	"net/http"
	"testing"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/projects"
)

// ?project= on an agent's memory routes is its notes in that project, apart
// from its workspace-wide notes; a project the caller does not see is 404.
func TestAnAgentsMemoryInAProjectIsItsOwnRoute(t *testing.T) {
	f := newFixture(t)
	ana := f.person(t, "acme", "ana", "Ana", "humagen-admins")
	stranger := f.person(t, "other", "ana", "Ana", "humagen-admins")
	if _, err := f.p.CreateProject(t.Context(), "acme", projects.Writer{By: "ana"}, platform.ProjectInput{Name: "Field"}); err != nil {
		t.Fatal(err)
	}
	want(t, f, ana, "POST", "/api/agents", helperSpec, http.StatusCreated)
	in := "/api/agents/helper/memory?project=Field"
	note := want(t, f, ana, "POST", in, `{"text":"In Field, invoices are called bills."}`, http.StatusCreated)
	if got := want(t, f, ana, "GET", in, "", http.StatusOK)["notes"].([]any); len(got) != 1 {
		t.Fatalf("lead's notes in Field: %+v", got)
	}
	if got := want(t, f, ana, "GET", "/api/agents/helper/memory", "", http.StatusOK)["notes"].([]any); len(got) != 0 {
		t.Fatalf("the workspace-wide notes hold Field's: %+v", got)
	}
	if got := want(t, f, ana, "GET", "/api/agents/helper/memory?project=~", "", http.StatusOK)["notes"].([]any); len(got) != 0 {
		t.Fatalf("the workspace's own notes hold Field's: %+v", got)
	}
	want(t, f, ana, "GET", "/api/agents/helper/memory?project=Nowhere", "", http.StatusNotFound)
	want(t, f, stranger, "GET", in, "", http.StatusNotFound)
	want(t, f, ana, "DELETE", "/api/agents/helper/memory/"+note["id"].(string), "", http.StatusNotFound)
	want(t, f, ana, "DELETE", "/api/agents/helper/memory/"+note["id"].(string)+"?project=Field", "", http.StatusNoContent)
}
