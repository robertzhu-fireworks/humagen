package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// restrictedChannel is the restricted channel of the sweep: its name holds
// the marker, so any list that names it shows what is hidden.
const restrictedChannel = "pricing-" + marker

// hideRestricted is the private sweep's fixture with what is hidden in a
// restricted channel of Field: a thread shared there, which everyone who
// reads Field would read but for the channel, with its run, a file it
// published, the alert a rule on Field raised for the run and the inbox
// message about that. Ana alone is the channel's member; the member of Field
// who sweeps is not.
func hideRestricted(t *testing.T, f *fixture, owner string) hidden {
	t.Helper()
	h := hidden{setup: seedHiddenSetup(t, f), inside: true, private: true, restricted: true, project: "Field", agent: "helper", rule: "slow", channel: "general"}
	want(t, f, owner, "POST", "/api/agents", helperSpec, http.StatusCreated)
	want(t, f, owner, "POST", "/api/projects", `{"name":"Field"}`, http.StatusCreated)
	want(t, f, owner, "POST", "/api/alert-rules", `{"name":"slow","kind":"slow_run","threshold":1e-9,"severity":"warning","project":"Field"}`, http.StatusCreated)
	ana := f.person(t, "acme", "00u-ana", "Ana", "humagen-admins")
	want(t, f, owner, "POST", "/api/projects/Field/channels", `{"name":"`+restrictedChannel+`","purpose":"Prices `+marker+`","members":["00u-ana"]}`, http.StatusCreated)
	started := want(t, f, ana, "POST", "/api/threads", `{"project":"Field","channel":"`+restrictedChannel+`","visibility":"shared","text":"@helper the plan is `+marker+`."}`, http.StatusCreated)
	h.thread = started["thread"].(map[string]any)["id"].(string)
	h.run = started["runs"].([]any)[0].(map[string]any)["id"].(string)
	ended(t, f, ana, h.run)
	h.rateDown(t, f, ana)
	h.seedSession(t, f, ana)
	h.hideInThread(t, f, owner)
	return h
}

// A restricted channel is its members' alone. A member of its project who is
// not in it reads nothing of it (the channel itself in any list or history,
// its threads, their runs, files, alerts and inbox messages, by id or in any
// list), changes nothing of it, and their stream carries no notice or event
// of what is posted there.
func TestARestrictedChannelIsItsMembersAlone(t *testing.T) {
	for _, part := range []string{"reads", "writes", "stream"} {
		t.Run(part, func(t *testing.T) {
			f := confined(t)
			owner := f.machine(t, "acme", everything...)
			h := hideRestricted(t, f, owner)
			member := outsiderToken(t, f, "a non-member")
			if code, out := get(t, f, member, "/api/projects/Field"); code != http.StatusOK || !strings.Contains(out, `"role":"member"`) {
				t.Fatalf("the outsider is not a member of Field: %d %s", code, out)
			}
			switch part {
			case "reads":
				for _, path := range []string{"/api/projects/Field/channels", "/api/projects/Field/history", "/api/threads?project=Field", "/api/threads?project=Field&channel=" + restrictedChannel} {
					code, body := get(t, f, member, path)
					if code != http.StatusOK || h.holds(body) {
						t.Errorf("%s shows the member the restricted channel: %d %s", path, code, body)
					}
				}
				sweepGetsOf(t, f, member, h)
			case "writes":
				sweepWrites(t, f, owner, member, h)
				// The channel itself answers as one that is not there, and
				// changes nothing.
				for _, op := range []struct{ method, body string }{{"PUT", `{"version":1,"title":"mine"}`}, {"DELETE", ""}} {
					code, body := send(t, f, member, op.method, "/api/projects/Field/channels/"+restrictedChannel, op.body)
					ghostCode, ghostBody := send(t, f, member, op.method, "/api/projects/Field/channels/"+ghost(restrictedChannel), op.body)
					if code < 400 || code != ghostCode || strings.ReplaceAll(body, restrictedChannel, ghost(restrictedChannel)) != ghostBody {
						t.Errorf("%s of the restricted channel = %d %s, of none %d %s", op.method, code, body, ghostCode, ghostBody)
					}
				}
				// Starting a thread there answers as starting one in a channel that is not there.
				code, body := send(t, f, member, "POST", "/api/threads", `{"project":"Field","channel":"`+restrictedChannel+`","visibility":"shared","text":"let me in"}`)
				ghostCode, ghostBody := send(t, f, member, "POST", "/api/threads", `{"project":"Field","channel":"`+ghost(restrictedChannel)+`","visibility":"shared","text":"let me in"}`)
				if code < 400 || code != ghostCode || strings.ReplaceAll(body, restrictedChannel, ghost(restrictedChannel)) != ghostBody {
					t.Errorf("a thread started in the restricted channel = %d %s, in none %d %s", code, body, ghostCode, ghostBody)
				}
			case "stream":
				ana := f.person(t, "acme", "00u-ana", "Ana", "humagen-admins")
				streamOf(t, f, owner, member, "acme", h, func() string {
					out := want(t, f, ana, "POST", "/api/threads/"+h.thread+"/messages", `{"text":"@helper and the budget is `+marker+`?"}`, http.StatusCreated)
					runs, _ := out["runs"].([]any)
					if len(runs) != 1 {
						t.Fatalf("the post in the restricted channel started %v", out)
					}
					return runs[0].(map[string]any)["id"].(string)
				})
			}
		})
	}
}
