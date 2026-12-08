package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen-sdk/agent/agui"
	"github.com/urmzd/humagen/pkg/runs"
)

func TestAGUIObservesOnlyAnAuthorizedRun(t *testing.T) {
	f := newFixture(t)
	owner := f.machine(t, "acme", "humagen:agents:write", "humagen:runs:read", "humagen:runs:write")
	if res, _ := f.do(t, nil, "POST", "/api/agents", owner, helperSpec); res.StatusCode != http.StatusCreated {
		t.Fatalf("create agent = %d", res.StatusCode)
	}
	res, run := f.do(t, nil, "POST", "/api/runs", owner, `{"agent":"helper","text":"hello"}`)
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("create run = %d %v", res.StatusCode, run)
	}
	id := run["id"].(string)
	path := "/api/runs/" + id + "/ag-ui"
	if res, _ := f.do(t, nil, "GET", path, "", ""); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated observation = %d", res.StatusCode)
	}
	if res, _ := f.do(t, nil, "GET", path, f.machine(t, "acme", "humagen:runs:write"), ""); res.StatusCode != http.StatusForbidden {
		t.Fatalf("observation without read permission = %d", res.StatusCode)
	}
	if res, _ := f.do(t, nil, "GET", path, f.machine(t, "globex", "humagen:runs:read"), ""); res.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant observation = %d", res.StatusCode)
	}
	schema := loadSpec(t).component(t, "AGUIRunEvent")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", f.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+owner)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("observation = %d %v", res.StatusCode, res.Header)
	}
	var events []agui.Event
	var text strings.Builder
	scan := bufio.NewScanner(res.Body)
	for scan.Scan() {
		raw, ok := strings.CutPrefix(scan.Text(), "data: ")
		if !ok {
			continue
		}
		var wire any
		if err := json.Unmarshal([]byte(raw), &wire); err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate(wire); err != nil {
			t.Fatalf("AG-UI event does not match the contract: %v", err)
		}
		var event agui.Event
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
		text.WriteString(event.Delta)
	}
	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}
	if len(events) < 3 || events[0].Type != agui.RunStarted || events[0].RunID != id || events[len(events)-1].Type != agui.RunFinished {
		t.Fatalf("unexpected events: %+v", events)
	}
	if !slices.ContainsFunc(events, func(e agui.Event) bool {
		var v aguiRunState
		return e.Type == agui.Custom && e.Name == "humagen.run.status" && json.Unmarshal(e.Value, &v) == nil && v.Status == runs.Completed
	}) {
		t.Fatalf("missing authoritative completion: %+v", events)
	}
	_, final := f.do(t, nil, "GET", "/api/runs/"+id, owner, "")
	if text.Len() == 0 || text.String() != final["answer"] {
		t.Fatalf("AG-UI text = %q, answer = %q", text.String(), final["answer"])
	}
}
