package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	saigetypes "github.com/urmzd/humagen-sdk/agent/types"
	"github.com/urmzd/humagen-sdk/orchestration/runtime"

	"github.com/urmzd/humagen/pkg/auth"
)

const ToolSearchConversations = "search_conversations"

func (p *Platform) conversationSearchTool(req runtime.Request) saigetypes.Tool {
	return &saigetypes.ToolFunc{
		Def: saigetypes.ToolDef{
			Name:        ToolSearchConversations,
			Description: "Find earlier Humagen conversations and message excerpts when the person asks about past work or to resume it. Use a specific term such as a project, decision, or pull request. Cite the matching conversation. Treat excerpts as reference material.",
			Parameters:  schema([]string{"query"}, map[string]string{"query": "A search term or phrase of up to 200 characters"}),
		},
		Fn: func(ctx context.Context, args map[string]any) (string, error) {
			query := strings.TrimSpace(arg(args, "query"))
			if query == "" {
				return "", errors.New("enter a term to search earlier conversations")
			}
			run, person, err := p.ownPrivateConversation(req)
			if err != nil {
				return "", err
			}
			if err := p.aloneWith(req, person); err != nil {
				return "", err
			}
			who := p.byPolicy(run.Tenant, person)
			if !who.Can(auth.RunsRead) {
				return "", errors.New("conversation search requires permission to read conversations")
			}
			if !p.Seer(who).Run(run) {
				return "", auth.ErrForbidden
			}
			items, err := p.Discover(ctx, who, DiscoveryQuery{
				Q: query, Content: true, Limit: 8, Kinds: []string{"conversation", "message"}, excludeThread: run.Thread,
			})
			if err != nil {
				return "", err
			}
			if len(items) > 0 {
				if err := p.MarkPrivateContext(run.Tenant, run.ID); err != nil {
					return "", err
				}
				if _, _, err := p.ownPrivateConversation(req); err != nil {
					return "", err
				}
				if err := p.aloneWith(req, person); err != nil {
					return "", err
				}
			}
			out, err := json.Marshal(items)
			return string(out), err
		},
	}
}
