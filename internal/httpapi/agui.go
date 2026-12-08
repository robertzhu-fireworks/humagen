package httpapi

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/urmzd/humagen-sdk/agent/agui"
	"github.com/urmzd/humagen-sdk/agent/types"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/runs"
)

const (
	aguiPollInterval = 2 * time.Second
	aguiStreamLimit  = 2 * time.Minute
)

// aguiRun observes an existing run. Its data comes from the authorized run
// view and its terminal status, so a failed attempt cannot end the stream
// and private tool, prompt and reasoning data never enter the mapper.
func (s *Server) aguiRun(w http.ResponseWriter, r *http.Request, who auth.Principal) {
	id := r.PathValue("id")
	run, err := s.P.Runs.Get(who.Tenant, id)
	if err != nil || !s.P.Seer(who).Run(run) {
		notFound(w)
		return
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	// A slow or abandoned observer cannot hold the connection indefinitely.
	_ = rc.SetWriteDeadline(time.Now().Add(aguiStreamLimit + 5*time.Second))
	emit := func(events ...agui.Event) bool {
		for _, e := range events {
			if agui.WriteSSE(w, e) != nil {
				return false
			}
		}
		return rc.Flush() == nil
	}
	mapper := agui.NewMapper(cmp.Or(run.Thread, id), id)
	if !emit(mapper.Start()) {
		return
	}
	poll := time.NewTicker(aguiPollInterval)
	defer poll.Stop()
	keepAlive := time.NewTicker(heartbeat)
	defer keepAlive.Stop()
	limit := time.NewTimer(aguiStreamLimit)
	defer limit.Stop()
	var lastStatus runs.Status
	for {
		if run.Status != lastStatus {
			lastStatus = run.Status
			value, _ := json.Marshal(aguiRunState{Status: run.Status})
			if !emit(agui.Event{Type: agui.Custom, Name: "humagen.run.status", Value: value}) {
				return
			}
		}
		if run.Status.Terminal() {
			_ = emit(aguiRunOutcome(mapper, s.P.ShownRunAs(who, run))...)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-limit.C:
			_ = emit(agui.Event{Type: agui.RunError, Code: "observation_timeout", Message: "Reconnect to continue observing this run"})
			return
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		case <-poll.C:
		}
		caller, err := s.callerOf(r)
		if err != nil || caller.Tenant != who.Tenant || caller.Subject != who.Subject || !caller.Can(auth.RunsRead) {
			return
		}
		run, err = s.P.Runs.Get(caller.Tenant, id)
		if err != nil || !s.P.Seer(caller).Run(run) {
			return
		}
		who = caller
	}
}

type aguiRunState struct {
	Status runs.Status `json:"status"`
}

func aguiRunOutcome(mapper *agui.Mapper, run runs.Run) []agui.Event {
	var events []agui.Event
	if run.Answer != "" && (run.Status == runs.Completed || run.Status == runs.Stopped) {
		start, _ := mapper.Map(types.PartStart{Kind: types.KindText})
		text, _ := mapper.Map(types.PartDelta{Text: run.Answer})
		end, _ := mapper.Map(types.PartEnd{Part: types.TextPart{Text: run.Answer}})
		events = append(append(start, text...), end...)
	}
	switch run.Status {
	case runs.Completed:
		end, _ := mapper.Map(types.DoneDelta{})
		return append(events, end...)
	case runs.Stopped:
		return append(events, agui.Event{Type: agui.RunError, Code: "run_stopped", Message: "The run was stopped"})
	default:
		return []agui.Event{{Type: agui.RunError, Code: "run_failed", Message: "The run failed"}}
	}
}
