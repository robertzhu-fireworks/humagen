package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/urmzd/humagen/internal/wire"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/state"
	"github.com/urmzd/humagen/pkg/threads"
)

// unreadable fails every read of the threads namespace while it is set.
type unreadable struct {
	state.Store
	on atomic.Bool
}

func (u *unreadable) Lookup(ctx context.Context, namespace, tenant, key string) (state.Record, error) {
	if u.on.Load() && namespace == "threads" {
		return state.Record{}, errors.New("injected read failure")
	}
	return u.Store.Lookup(ctx, namespace, tenant, key)
}

// asBefore rewrites a thread's record as a release before personal
// transcripts were kept wrote it: no mark of a scan.
func asBefore(t *testing.T, st state.Store, tenant, id string) {
	t.Helper()
	ctx := context.Background()
	rec, err := st.Lookup(ctx, "threads", tenant, "t:"+id)
	if err != nil {
		t.Fatal(err)
	}
	var head map[string]any
	if err := json.Unmarshal(rec.Value, &head); err != nil {
		t.Fatal(err)
	}
	if head["personal_scanned"] != true {
		t.Fatalf("a new thread was not made as scanned: %s", rec.Value)
	}
	delete(head, "personal_scanned")
	raw, _ := json.Marshal(head)
	if err := st.Write(ctx, "threads", state.PutAt(tenant, rec.Key, raw, rec.Version)); err != nil {
		t.Fatal(err)
	}
}

func personalThread(t *testing.T, p *Platform) threads.Thread {
	t.Helper()
	th := threads.Thread{ID: fmt.Sprintf("th-%016x", threadSeq.Add(1)), Channel: "general", CreatedBy: "ana", Visibility: threads.Private, Participants: participantsNamed("ana", "ben")}
	if _, err := p.Threads.Create("acme", th, p.now()); err != nil {
		t.Fatal(err)
	}
	return th
}

// A session from before personal transcripts were kept is read once: a
// session turn whose text carries a person's layers marks it held, and one
// with none marks it scanned and clean, so it is not read again.
func TestAnOlderSessionWhoseTurnsCarriedPersonalLayersIsScanned(t *testing.T) {
	st := state.NewMemory()
	p, err := New(Config{Workspace: t.TempDir(), Backends: Backends{State: st}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	record := func(id string, th threads.Thread, text string) {
		t.Helper()
		tag := wire.NewEvent(wire.Raise{ID: id, Origin: runs.OriginAPI, Tenant: "acme", Agent: "host", Actor: PersonActor("ana"), At: p.now(), Text: text, Context: map[string]string{runs.MetaThread: th.ID, wire.MetaSession: th.ID}})
		if err := p.Runs.Record(id, tag, 1); err != nil {
			t.Fatal(err)
		}
	}
	held := personalThread(t, p)
	asBefore(t, st, "acme", held.ID)
	record("older-held", held, briefingHeading+"\nSECRET-BRIEF-123\n\nhello")
	if !p.personalTranscript("acme", held.ID) {
		t.Fatal("an older session whose turn carried a briefing was not found holding it")
	}
	if got, scanned, err := p.Threads.PersonalTranscript("acme", held.ID); err != nil || !got || !scanned {
		t.Fatalf("the scan was not recorded: held %v scanned %v %v", got, scanned, err)
	}

	clean := personalThread(t, p)
	asBefore(t, st, "acme", clean.ID)
	record("older-clean", clean, "hello")
	if p.personalTranscript("acme", clean.ID) {
		t.Fatal("an older session with no personal layers was found holding them")
	}
	if got, scanned, err := p.Threads.PersonalTranscript("acme", clean.ID); err != nil || got || !scanned {
		t.Fatalf("the clean scan was not recorded: held %v scanned %v %v", got, scanned, err)
	}
}

// A thread whose record cannot be read counts as holding a person's layers:
// the session is answered from the room rather than sent the transcript.
func TestAPersonalTranscriptThatCannotBeReadCountsAsHeld(t *testing.T) {
	st := &unreadable{Store: state.NewMemory()}
	p, err := New(Config{Workspace: t.TempDir(), Backends: Backends{State: st}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	th := personalThread(t, p)
	if p.personalTranscript("acme", th.ID) {
		t.Fatal("a new thread was found holding personal layers")
	}
	st.on.Store(true)
	defer st.on.Store(false)
	if !p.personalTranscript("acme", th.ID) {
		t.Fatal("a thread that could not be read was treated as holding no personal layers")
	}
}

// carriesPersonal finds a layer's heading at the start of the text or of a
// line, and nowhere else.
func TestCarriesPersonalFindsAHeadingAtTheStartOfALine(t *testing.T) {
	for text, want := range map[string]bool{
		briefingHeading + "\nbe brief":              true,
		"context\n\n" + notesHeading + "\n- a note": true,
		"hello": false,
		"I asked " + strings.ToLower(briefingHeading): false,
	} {
		if got := carriesPersonal(text); got != want {
			t.Errorf("carriesPersonal(%q) = %v, want %v", text, got, want)
		}
	}
}
