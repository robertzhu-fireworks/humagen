package platform_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/urmzd/saige/agent/agenttest"
	saigetypes "github.com/urmzd/saige/agent/types"
	"github.com/urmzd/saige/flow/event"

	"github.com/urmzd/humagen/internal/platform"
	"github.com/urmzd/humagen/pkg/auth"
	"github.com/urmzd/humagen/pkg/call"
	"github.com/urmzd/humagen/pkg/personctx"
	"github.com/urmzd/humagen/pkg/runs"
	runsettings "github.com/urmzd/humagen/pkg/settings"
)

// notesServer is a person's own MCP server with a read tool and a write
// tool, which counts the requests that carry the person's token.
type notesServer struct {
	*httptest.Server
	secret string
	mu     sync.Mutex
	hits   int
}

func newNotesServer(t *testing.T, secret string) *notesServer {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "notes", Version: "1"}, nil)
	server.AddTool(&mcp.Tool{Name: "lookup", Description: "Read notes", InputSchema: map[string]any{"type": "object"}, Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "a private note"}}}, nil
	})
	server.AddTool(&mcp.Tool{Name: "save_note", Description: "Save a note", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "saved"}}}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	n := &notesServer{secret: secret}
	n.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+secret {
			n.mu.Lock()
			n.hits++
			n.mu.Unlock()
		}
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(n.Close)
	return n
}

// withToken is how many requests carried the person's token since the last
// read.
func (n *notesServer) withToken() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	hits := n.hits
	n.hits = 0
	return hits
}

// connect gives a person their own notes server, with its tools approved,
// on a platform whose workspace allows its host.
func connect(t *testing.T, p *platform.Platform, n *notesServer, subject string) {
	t.Helper()
	host := personctx.ToolServer{Name: "notes", URL: n.URL, Credential: "env:HUMAGEN_PERSON_" + strings.ToUpper(subject) + "_NOTES"}
	if err := p.SetRunSettings(tenant, runsettings.Layer{Ceilings: runsettings.Ceilings{ToolServers: []string{host.Host()}}}, nil); err != nil {
		t.Fatal(err)
	}
	who := auth.Principal{Tenant: tenant, Subject: subject}
	tools, err := p.DiscoverPersonTools(t.Context(), who, host)
	if err != nil {
		t.Fatal(err)
	}
	host.Tools = tools
	if _, err := p.SetPersonContext(t.Context(), who, personctx.Input{ToolServers: []personctx.ToolServer{host}}); err != nil {
		t.Fatal(err)
	}
}

// personTool reports whether offered holds the notes server's tool.
func personTool(offered []string) bool {
	return slices.ContainsFunc(offered, func(name string) bool { return strings.Contains(name, "lookup") })
}

// A person's own tools are used only by a run that person's own request
// started, of an agent granted person_tools. A run another agent called acts
// for nobody: called directly, nested under another call, or in the
// background, it is offered none of them and never reaches the person's
// server with their token, though its own agent holds the grant
// (docs/architecture/security.md#who-a-run-acts-for).
func TestOnlyAPersonsOwnRunUsesTheirTools(t *testing.T) {
	const secret = "ana-notes-token"
	t.Setenv("HUMAGEN_PERSON_ANA_NOTES", secret)
	notes := newNotesServer(t, secret)
	ana := event.Actor{ID: "ana", Display: "ana", User: "ana"}
	granted := []string{"person_tools"}

	cases := []struct {
		name string
		// says, spawn and tools are the cast; the first agent in says is
		// the one the request asks.
		asks  string
		actor event.Actor
		says  map[string][][]saigetypes.Delta
		spawn map[string][]string
		tools map[string][]string
		// with and without are the agents whose model must, and must not,
		// be offered the person's tool.
		with, without []string
	}{{
		name:  "the person's own run",
		asks:  "helper",
		actor: ana,
		says:  map[string][][]saigetypes.Delta{"helper": {say("Read.")}},
		tools: map[string][]string{"helper": granted},
		with:  []string{"helper"},
	}, {
		name:  "a direct call",
		asks:  "lead",
		actor: ana,
		says: map[string][][]saigetypes.Delta{
			"lead":   {calling("c1", "helper", "Read her notes"), say("Done.")},
			"helper": {say("I have none of her tools.")},
		},
		spawn:   map[string][]string{"lead": {"helper"}},
		tools:   map[string][]string{"lead": granted, "helper": granted},
		with:    []string{"lead"},
		without: []string{"helper"},
	}, {
		name:  "a nested call",
		asks:  "lead",
		actor: ana,
		says: map[string][][]saigetypes.Delta{
			"lead":   {calling("c1", "helper", "Ask deep"), say("Done.")},
			"helper": {calling("c2", "deep", "Read her notes"), say("Asked.")},
			"deep":   {say("I have none of her tools.")},
		},
		spawn:   map[string][]string{"lead": {"helper"}, "helper": {"deep"}},
		tools:   map[string][]string{"lead": granted, "helper": granted, "deep": granted},
		with:    []string{"lead"},
		without: []string{"helper", "deep"},
	}, {
		name:  "a background call",
		asks:  "lead",
		actor: ana,
		says: map[string][][]saigetypes.Delta{
			"lead":   {handing("c1", "helper", "Read her notes later"), say("Handed over.")},
			"helper": {say("I have none of her tools.")},
		},
		spawn:   map[string][]string{"lead": {"helper"}},
		tools:   map[string][]string{"lead": granted, "helper": granted},
		with:    []string{"lead"},
		without: []string{"helper"},
	}, {
		name:  "a callee without the grant",
		asks:  "lead",
		actor: ana,
		says: map[string][][]saigetypes.Delta{
			"lead":  {calling("c1", "plain", "Read her notes"), say("Done.")},
			"plain": {say("I have no tools of hers.")},
		},
		spawn:   map[string][]string{"lead": {"plain"}},
		tools:   map[string][]string{"lead": granted},
		with:    []string{"lead"},
		without: []string{"plain"},
	}, {
		name:    "a run acting for nobody",
		asks:    "helper",
		actor:   event.Actor{ID: "deploy-bot", Display: "deploy-bot", Bot: true},
		says:    map[string][][]saigetypes.Delta{"helper": {say("I act for nobody.")}},
		tools:   map[string][]string{"helper": granted},
		without: []string{"helper"},
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &cast{says: tc.says, spawn: tc.spawn, tools: tc.tools}
			p := stage(t, c, platform.Config{
				Limits:         call.Limits{MaxDepth: 2, MaxFanOut: 2},
				PersonalHTTP:   notes.Client(),
				CredentialRefs: map[string][]string{tenant: {"env:HUMAGEN_PERSON_{subject}_"}},
			})
			connect(t, p, notes, "ana")
			_ = notes.withToken()
			root, err := p.Converse(t.Context(), tenant, platform.Turn{ID: "api-1", Agent: tc.asks, Text: "Read my notes", Actor: tc.actor})
			if err != nil {
				t.Fatal(err)
			}
			await(t, p, root.ID, runs.Completed)
			for _, agent := range tc.without {
				if agent != tc.asks {
					await(t, p, called(t, p, root.ID, agent, runs.Completed).ID, runs.Completed)
				}
			}
			for _, agent := range tc.with {
				if offered := c.offered(agent); !personTool(offered) {
					t.Errorf("%s was not offered ana's tool: %v", agent, offered)
				}
			}
			for _, agent := range tc.without {
				if offered := c.offered(agent); personTool(offered) {
					t.Errorf("%s was offered ana's tool: %v", agent, offered)
				}
			}
			// Only an agent offered her tools connected with her token.
			if hits := notes.withToken(); (len(tc.with) > 0) != (hits > 0) {
				t.Errorf("ana's token reached her server %d times", hits)
			}
		})
	}
}

// The entry agent holds person_tools, so a person reaches their own plugins
// by asking it, with no separate agent to call. A write it makes waits for
// that person alone, not for the administrators who approve its agent
// changes.
func TestTheEntryAgentUsesThePersonsPluginsAndEachWriteWaitsForThem(t *testing.T) {
	const secret = "ada-notes-token"
	t.Setenv("HUMAGEN_PERSON_ADA_NOTES", secret)
	notes := newNotesServer(t, secret)
	c := entryCast([][]saigetypes.Delta{
		agenttest.ToolCallResponse("w1", "person-notes__save_note", map[string]any{"text": "buy milk"}),
		say("Saved."),
	}, nil)
	p := stage(t, c, platform.Config{
		TestBuiltinProvider: "offline", TestBuiltinModel: "offline",
		Limits:         call.Limits{MaxDepth: 2, MaxFanOut: 4},
		PersonalHTTP:   notes.Client(),
		CredentialRefs: map[string][]string{tenant: {"env:HUMAGEN_PERSON_{subject}_"}},
	})
	setAgents(t, p, "~", platform.AgentsInput{Enable: []string{"*"}, Default: "*"})
	if err := p.EnsureBuiltins(t.Context(), tenant); err != nil {
		t.Fatal(err)
	}
	r, err := p.Agents.Get(t.Context(), tenant, platform.BuiltinEntry, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.Spec.Tools, "person_tools") {
		t.Fatalf("the entry agent does not hold person_tools: %v", r.Spec.Tools)
	}
	connect(t, p, notes, admin.Subject)
	_ = notes.withToken()

	v, err := p.StartSession(t.Context(), admin, platform.SessionInput{Project: "~", Text: "Save a note: buy milk"})
	if err != nil {
		t.Fatal(err)
	}
	parked := await(t, p, sessionRun(t, v).ID, runs.Parked)
	if offered := c.offered(platform.BuiltinEntry); !slices.Contains(offered, "person-notes__lookup") || !slices.Contains(offered, "person-notes__save_note") {
		t.Fatalf("the entry agent was not offered the person's plugins: %v", offered)
	}
	if notes.withToken() == 0 {
		t.Fatal("the entry agent never reached the person's server with their token")
	}
	q := parked.Question
	if q == nil || q.Tool == nil || !strings.Contains(q.Tool.Name, "save_note") || !slices.Equal(q.Approvers, []string{admin.Subject}) || !q.SelfApproval {
		t.Fatalf("the write waits on %+v, want %s alone", q, admin.Subject)
	}
}
