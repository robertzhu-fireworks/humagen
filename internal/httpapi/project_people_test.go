package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

// projectJSON is an answer as text, its objects' keys in order, for what it
// names wherever it names it.
func projectJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A project made private names its creator its one owner, as New Project
// does by default; made from a template, it has the template's
// instructions, channels and skills as well.
func TestANewProjectIsPrivateAndStartsFromItsTemplate(t *testing.T) {
	f := newFixture(t)
	ana := f.person(t, "acme", "00u-ana", "Ana", "humagen-admins")

	made := want(t, f, ana, "POST", "/api/projects", `{"name":"Launch","visibility":"private"}`, http.StatusCreated)
	if made["visibility"] != "private" || projectJSON(t, made["members"]) != `[{"role":"owner","who":"00u-ana"}]` {
		t.Fatalf("a private project = %v", made)
	}
	open := want(t, f, ana, "POST", "/api/projects", `{"name":"Open","visibility":"workspace"}`, http.StatusCreated)
	if open["visibility"] != "workspace" {
		t.Fatalf("a workspace project = %v", open)
	}
	for _, body := range []string{
		`{"name":"Both","visibility":"private","members":[{"who":"*","role":"member"}]}`,
		`{"name":"Shared","visibility":"shared"}`,
	} {
		want(t, f, ana, "POST", "/api/projects", body, http.StatusBadRequest)
	}

	delivery := want(t, f, ana, "POST", "/api/projects", `{"name":"Rollout","template":"delivery","visibility":"private"}`, http.StatusCreated)
	if delivery["template"] != "delivery" || !strings.Contains(projectJSON(t, delivery["instructions"]), "delivery updates") || delivery["visibility"] != "private" {
		t.Fatalf("a project from the delivery template = %v", delivery)
	}
	channels := projectJSON(t, want(t, f, ana, "GET", "/api/projects/Rollout/channels", "", http.StatusOK))
	for _, name := range []string{`"planning"`, `"decisions"`} {
		if !strings.Contains(channels, name) {
			t.Errorf("the template's channel %s is missing: %s", name, channels)
		}
	}
	if skills := projectJSON(t, want(t, f, ana, "GET", "/api/projects/Rollout/skills", "", http.StatusOK)); !strings.Contains(skills, "status-review") {
		t.Errorf("the template's skill is missing: %s", skills)
	}
}

// An owner adds a person by handle, by email address or by name, and the
// entry is kept by their subject; a name two people go by is refused, and
// only an owner is told whom a name names. The members answer lists every
// entry that owns the project, its own first.
func TestAMemberIsAddedByHandleEmailOrName(t *testing.T) {
	f := newFixture(t)
	ana := f.person(t, "acme", "00u-ana", "Ana", "humagen-admins")
	f.person(t, "acme", "00u-bo", "Bo", "humagen-operators")
	f.person(t, "acme", "00u-cy", "Cy Young", "humagen-viewers")
	f.person(t, "acme", "dee@example.com", "Dee", "humagen-viewers")
	f.person(t, "acme", "00u-sam1", "Sam", "humagen-viewers")
	f.person(t, "acme", "00u-sam2", "Sam", "humagen-viewers")
	eve := f.person(t, "acme", "00u-eve", "Eve", "humagen-operators")

	made := want(t, f, ana, "POST", "/api/projects", `{"name":"Launch","members":[{"who":"00u-ana","role":"owner"},{"who":"*","role":"member"},{"who":"cy young","role":"viewer"}]}`, http.StatusCreated)
	if !strings.Contains(projectJSON(t, made["members"]), `{"role":"viewer","who":"00u-cy"}`) {
		t.Fatalf("a member named by name on create = %v", made["members"])
	}
	version := int(made["version"].(float64))
	body := `{"version":` + strconv.Itoa(version) + `,"members":[{"who":"00u-ana","role":"owner"},{"who":"*","role":"member"},{"who":"00u-cy","role":"viewer"},` +
		`{"who":"@bo","role":"owner"},{"who":"DEE@example.com","role":"viewer"}]}`

	// A member who does not own it is refused before any name is looked up.
	want(t, f, eve, "PUT", "/api/projects/Launch/members", body, http.StatusForbidden)
	ambiguous := `{"version":` + strconv.Itoa(version) + `,"members":[{"who":"00u-ana","role":"owner"},{"who":"*","role":"member"},{"who":"Sam","role":"viewer"}]}`
	if res, out := f.do(t, nil, "PUT", "/api/projects/Launch/members", ana, ambiguous); res.StatusCode != http.StatusBadRequest || !strings.Contains(projectJSON(t, out), `2 people go by \"Sam\"`) {
		t.Fatalf("a name two people go by = %d %v", res.StatusCode, out)
	}

	got := want(t, f, ana, "PUT", "/api/projects/Launch/members", body, http.StatusOK)
	members := projectJSON(t, got["members"])
	for _, entry := range []string{`{"name":"Bo","role":"owner","who":"00u-bo"}`, `{"name":"Dee","role":"viewer","who":"dee@example.com"}`, `{"name":"Cy Young","role":"viewer","who":"00u-cy"}`} {
		if !strings.Contains(members, entry) {
			t.Errorf("members leave out %s: %s", entry, members)
		}
	}
	owners, _ := got["owners"].([]any)
	if len(owners) < 2 || projectJSON(t, owners[0]) != `{"from":"Launch","name":"Ana","who":"00u-ana"}` || projectJSON(t, owners[1]) != `{"from":"Launch","name":"Bo","who":"00u-bo"}` {
		t.Fatalf("owners = %s", projectJSON(t, owners))
	}
	read := want(t, f, ana, "GET", "/api/projects/Launch/members", "", http.StatusOK)
	if projectJSON(t, read["owners"]) != projectJSON(t, got["owners"]) {
		t.Fatalf("the members read say other owners: %v", read["owners"])
	}
	for _, o := range owners[2:] {
		if o.(map[string]any)["from"] == "Launch" {
			t.Fatalf("an owner from above is said to be the project's own: %v", o)
		}
	}
}
