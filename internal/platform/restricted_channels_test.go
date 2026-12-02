package platform_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/call"
	"github.com/urmzd/humagen/pkg/drive"
	"github.com/urmzd/humagen/pkg/inbox"
	"github.com/urmzd/humagen/pkg/projects"
	"github.com/urmzd/humagen/pkg/runs"
	"github.com/urmzd/humagen/pkg/threads"
)

// restricted is Vault, a project ada, opal, otto and olu (an operator,
// owner of Vault by its members, without projects:govern) read, with
// #pricing restricted to olu and opal, and a thread shared there that opal
// started and helper answered.
func restricted(t *testing.T) (*platform.Platform, platform.Posted) {
	t.Helper()
	p := start(t, call.Limits{})
	if _, err := p.CreateProject(t.Context(), tenant, ada, platform.ProjectInput{Name: "Vault", Kind: projects.Account}); err != nil {
		t.Fatal(err)
	}
	seePeople(t, p, admin, operator, otto, olu)
	workIn(t, p, "Vault", operator, otto)
	joinAs(t, p, "Vault", projects.Owner, olu.Subject)
	ms := []string{"olu", "opal"}
	if _, err := p.CreateChannelAs(t.Context(), olu, "Vault", projects.Writer{By: olu.Subject}, platform.ChannelInput{Name: "pricing", Members: &ms}); err != nil {
		t.Fatal(err)
	}
	posted := startThread(t, p, operator, platform.ThreadInput{Project: "Vault", Channel: "pricing", Visibility: threads.Shared, Text: "@helper the floor price is 40"})
	if len(posted.Runs) != 1 {
		t.Fatalf("the thread in #pricing started %+v", posted)
	}
	settle(t, p, posted.Runs[0].ID)
	return p, posted
}

// A restricted channel is read by its members alone: a reader of the
// project who is not in it reads nothing of its threads, their runs or
// their notices, cannot post or start one there, and is told of nothing
// said there; a change to its members holds at once.
func TestARestrictedChannelIsReadByItsMembersAlone(t *testing.T) {
	p, posted := restricted(t)
	th, run := posted.Thread, posted.Runs[0]
	if !p.SeesThread(operator, th.ID) || !p.SeesThread(olu, th.ID) {
		t.Fatal("a member of #pricing does not read its thread")
	}
	if p.SeesThread(otto, th.ID) || p.Seer(otto).Run(run) || p.Seer(admin).Ordinary().Place(platform.Place{Project: "Vault", Thread: th.ID}) {
		t.Fatal("someone outside #pricing reads its thread by their own roles")
	}
	if !p.Sees(admin, platform.Place{Project: "Vault", Thread: th.ID}) {
		t.Fatal("projects:govern lost its break-glass read")
	}
	page, _, err := p.ThreadPageAs(otto, runs.ThreadQuery{Projects: []string{"Vault"}})
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(page, func(s platform.ThreadSummary) bool { return s.ID == th.ID }) {
		t.Fatalf("otto's thread list holds #pricing's thread: %+v", page)
	}
	if n := p.ProjectCounts(otto)["Vault"]; n.Threads != 0 {
		t.Fatalf("otto's counts count #pricing's thread: %+v", n)
	}
	if _, err := p.PostMessage(t.Context(), otto, th.ID, platform.MessageInput{Text: "let me in"}); !errors.Is(err, threads.ErrNotFound) {
		t.Fatalf("otto posting in #pricing = %v", err)
	}
	if _, err := p.StartThread(t.Context(), otto, platform.ThreadInput{Project: "Vault", Channel: "pricing", Visibility: threads.Shared, Text: "mine"}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("otto starting a thread in #pricing = %v", err)
	}
	ch, _ := p.Projects.Channel(tenant, "Vault", "pricing")
	if p.Seer(otto).ChannelVisible(ch) || !p.Seer(operator).ChannelVisible(ch) {
		t.Fatal("#pricing is listed to the wrong readers")
	}

	// Nobody outside it is told of what is said there, and no role is.
	tagged := post(t, p, operator, th.ID, platform.MessageInput{Text: "@otto have a look"})
	if len(tagged.Notified) != 0 || len(tagged.Refused) != 1 {
		t.Fatalf("tagging otto in #pricing did %+v", tagged)
	}
	if got, _ := p.Threads.Get(tenant, th.ID); slices.ContainsFunc(got.Participants, func(pt threads.Participant) bool { return pt.Name == otto.Subject }) {
		t.Fatal("a tag made otto a participant of #pricing's thread")
	}
	cur, _ := p.Threads.Get(tenant, th.ID)
	if _, err := p.SetParticipants(t.Context(), operator, th.ID, platform.ParticipantsUpdate{Version: cur.Version, Add: []threads.Participant{{Kind: threads.Person, Name: "otto"}}}); !errors.Is(err, threads.ErrInvalid) {
		t.Fatalf("adding otto to #pricing's thread = %v", err)
	}
	msgs, _, err := p.InboxPage(otto, inbox.Query{State: "all"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		if m.Source.Thread == th.ID || m.Source.Run == run.ID {
			t.Fatalf("otto was told of #pricing: %+v", m)
		}
	}

	// Taking opal out of #pricing closes it to her at once, without
	// touching who takes part in its thread.
	only := []string{"olu"}
	if _, err := p.UpdateChannelAs(t.Context(), olu, "Vault", "pricing", projects.Writer{By: olu.Subject}, platform.ChannelUpdate{Version: ch.Version, Members: platform.MembersChange{Set: true, Value: &only}}); err != nil {
		t.Fatal(err)
	}
	if p.SeesThread(operator, th.ID) {
		t.Fatal("opal still reads #pricing after leaving it")
	}
	if got, _ := p.Threads.Get(tenant, th.ID); !slices.ContainsFunc(got.Participants, func(pt threads.Participant) bool { return pt.Name == operator.Subject }) {
		t.Fatal("leaving the channel removed opal from its thread")
	}
}

// Whoever restricts a channel stays in it, unless they hold projects:govern;
// a channel the writer is not in answers as one that is not there; general
// is never restricted; and a channel Slack's own members read is not
// restricted.
func TestARestrictedChannelsMembersAreWrittenByItsMembers(t *testing.T) {
	p, posted := restricted(t)
	w := projects.Writer{By: olu.Subject}
	others := []string{"opal"}
	if _, err := p.CreateChannelAs(t.Context(), olu, "Vault", w, platform.ChannelInput{Name: "deals", Members: &others}); !errors.Is(err, projects.ErrInvalid) || !strings.Contains(err.Error(), "you would not read") {
		t.Fatalf("restricting a new channel without its writer = %v", err)
	}
	ch, _ := p.Projects.Channel(tenant, "Vault", "pricing")
	if _, err := p.UpdateChannelAs(t.Context(), olu, "Vault", "pricing", w, platform.ChannelUpdate{Version: ch.Version, Members: platform.MembersChange{Set: true, Value: &others}}); !errors.Is(err, projects.ErrInvalid) {
		t.Fatalf("olu writing herself out of #pricing = %v", err)
	}
	closed := []string{}
	if _, err := p.UpdateChannelAs(t.Context(), admin, "Vault", "pricing", projects.Writer{By: admin.Subject, Govern: true}, platform.ChannelUpdate{Version: ch.Version, Members: platform.MembersChange{Set: true, Value: &closed}}); err != nil {
		t.Fatalf("a governor closing #pricing: %v", err)
	}
	if p.SeesThread(olu, posted.Thread.ID) || p.SeesThread(operator, posted.Thread.ID) {
		t.Fatal("a closed channel is still read by its former members")
	}
	ch, _ = p.Projects.Channel(tenant, "Vault", "pricing")
	if _, err := p.UpdateChannelAs(t.Context(), olu, "Vault", "pricing", w, platform.ChannelUpdate{Version: ch.Version, Title: "mine"}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("olu changing a channel she is not in = %v", err)
	}
	if _, err := p.ArchiveChannelAs(olu, "Vault", "pricing", w); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("olu archiving a channel she is not in = %v", err)
	}
	g, _ := p.Projects.Channel(tenant, "Vault", projects.General)
	mine := []string{"olu"}
	if _, err := p.UpdateChannelAs(t.Context(), olu, "Vault", projects.General, w, platform.ChannelUpdate{Version: g.Version, Members: platform.MembersChange{Set: true, Value: &mine}}); !errors.Is(err, projects.ErrInvalid) {
		t.Fatalf("restricting general = %v", err)
	}

	// A channel holding a thread a surface filed is not restricted.
	if _, err := p.CreateChannelAs(t.Context(), olu, "Vault", w, platform.ChannelInput{Name: "bridge"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Threads.Create(tenant, threads.Thread{Project: "Vault", Channel: "bridge", Visibility: threads.Shared, CreatedBy: "olu", Surface: &threads.Surface{Client: "slack-acme", Channel: "C0123ABCD", TS: "1700000000.000100"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	b, _ := p.Projects.Channel(tenant, "Vault", "bridge")
	if _, err := p.UpdateChannelAs(t.Context(), olu, "Vault", "bridge", w, platform.ChannelUpdate{Version: b.Version, Members: platform.MembersChange{Set: true, Value: &mine}}); !errors.Is(err, projects.ErrInUse) {
		t.Fatalf("restricting a channel that holds a Slack thread = %v", err)
	}
}

// What is said in a restricted channel stays there: a project recap, the
// project's notes and its owners' questions are not fed from it.
func TestARestrictedChannelsThreadIsNotProjectWide(t *testing.T) {
	p, posted := restricted(t)
	if !p.PrivateThread(tenant, posted.Thread.ID) {
		t.Fatal("a thread in a restricted channel reads as project-wide")
	}
	open := startThread(t, p, operator, platform.ThreadInput{Project: "Vault", Visibility: threads.Shared, Text: "in general"})
	if p.PrivateThread(tenant, open.Thread.ID) {
		t.Fatal("a shared thread in general reads as confined")
	}
}

// Deleting a project does not open its restricted channels: what such a
// channel held is read by its members as the tombstone keeps them, not by
// everyone who read the project.
func TestADeletedProjectsRestrictedChannelStaysItsMembers(t *testing.T) {
	p, posted := restricted(t)
	th := posted.Thread
	if err := p.DeleteProject(t.Context(), tenant, "Vault", projects.Writer{By: "ada", Govern: true}); err != nil {
		t.Fatal(err)
	}
	if p.SeesThread(otto, th.ID) {
		t.Fatal("otto reads #pricing once Vault is deleted")
	}
	if !p.SeesThread(operator, th.ID) {
		t.Fatal("opal, a member of #pricing, lost what it held when Vault was deleted")
	}
	if !p.PrivateThread(tenant, th.ID) {
		t.Fatal("a deleted project's restricted channel reads as project-wide")
	}
}

// What a restricted channel's agent writes to memory is not proposed where
// the project's other readers decide memory.
func TestARestrictedChannelsRunProposesNothingToSharedMemory(t *testing.T) {
	p, posted := restricted(t)
	run := settle(t, p, posted.Runs[0].ID)
	for _, m := range p.MemoryMounts(run) {
		if m.Tree.Kind != drive.PersonKind && !m.ReadOnly {
			t.Fatalf("a restricted channel's run may change %+v", m)
		}
	}
}
