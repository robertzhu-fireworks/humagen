package httpapi

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/urmzd/humagen-sdk/orchestration/event"
	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/threads"
)

func TestProjectActionItemsKeepSourceAccessAndTrackTheAssignment(t *testing.T) {
	f := newFixture(t)
	owner := f.machineAs(t, "owner", "acme", everything...)
	reader := f.machineAs(t, "reader", "acme", "humagen:projects:read", "humagen:runs:read")
	want(t, f, owner, "POST", "/api/agents", helperSpec, http.StatusCreated)
	want(t, f, owner, "POST", "/api/projects", `{"name":"Launch"}`, http.StatusCreated)
	const collection = "/api/projects/Launch/action-items"
	shared := seedProjectAction(t, f, "Launch", "owner", "shared-launch", threads.Shared, "Write the launch checklist.")
	seedProjectAction(t, f, "Launch", "owner", "private-launch", threads.Private, "Private follow-up.")
	list := want(t, f, reader, "GET", collection, "", http.StatusOK)["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["thread"] != shared {
		t.Fatalf("reader action items = %v", list)
	}
	want(t, f, owner, "POST", "/api/projects/~/action-items/shared-launch/assign", `{"agent":"helper"}`, http.StatusNotFound)
	start := want(t, f, owner, "POST", collection+"/shared-launch/assign", `{"agent":"helper"}`, http.StatusOK)
	repeat := want(t, f, owner, "POST", collection+"/shared-launch/assign", `{"agent":"helper"}`, http.StatusOK)
	if start["id"] != repeat["id"] || start["agent"] != "helper" || start["thread"] != shared {
		t.Fatalf("project action = %v, repeated = %v", start, repeat)
	}
	deadline := time.Now().Add(8 * time.Second)
	for {
		a := want(t, f, owner, "GET", "/api/assignments/"+start["id"].(string), "", http.StatusOK)
		if a["state"] == "result" {
			final := want(t, f, reader, "GET", collection, "", http.StatusOK)["items"].([]any)
			if len(final) != 1 || final[0].(map[string]any)["state"] != "result" {
				t.Fatalf("completed project action = %v", final)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("assignment did not settle: %v", a)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func seedProjectAction(t *testing.T, f *fixture, project, subject, id string, visibility threads.Visibility, text string) string {
	at := time.Now()
	t.Helper()
	th, _, err := f.p.Threads.Start("acme", threads.Thread{
		Project: project, Channel: "general", Title: id, Visibility: visibility,
	}, threads.Message{By: subject, Text: id}, at)
	if err != nil {
		t.Fatal(err)
	}
	tag := wire.NewEvent(wire.Raise{
		ID: id, Tenant: "acme", Agent: "helper", Origin: runs.OriginAPI, At: at,
		Text: id, Context: map[string]string{runs.MetaThread: th.ID, runs.MetaProject: project},
	})
	if err := f.p.Runs.Record(id, tag, 1); err != nil {
		t.Fatal(err)
	}
	outcome, _ := json.Marshal(runs.Outcome{Kind: "update", Summary: "Reviewed.", NextAction: text})
	f.p.Runs.Observe(event.Envelope{
		Tenant: "acme", Run: id, Type: event.TypeAction, Time: at,
		Data: event.Action{Name: platform.ToolOutcome, Data: outcome},
	})
	f.p.Runs.End("acme", id, runs.Completed, "Reviewed.", "", at.Add(time.Second))
	return th.ID
}
