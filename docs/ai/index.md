# Use Humagen with AI tools

Humagen works with AI tools in both directions. Your AI tool can run a
Humagen workspace, and Humagen's agents can use tools and other agents.

| You want to | Use |
|-------------|-----|
| Manage agents, schedules, alerts and settings from Claude Code, Cursor or another MCP client | [The Humagen MCP](mcp.md) |
| Have a coding agent install, upgrade or diagnose a deployment | [Agent skills](skills.md) |
| Let an agent outside Humagen send tasks to one of your agents | [Agent2Agent ingress](a2a.md#receive-tasks) |
| Let your agents send approved tasks to another agent | [Agent2Agent peers](a2a.md#send-tasks) |
| Show a run's progress in an AG-UI front end | [Observe a run with AG-UI](../api/events.md#observe-a-run-with-ag-ui) |
| Give your agents tools from other MCP servers | [Connections](../reference/connections.md) |
| Call Humagen from your own code | [Use the API](../api/index.md) |

## Which direction

```mermaid
flowchart LR
  tool[Your AI tool] -->|Humagen MCP, skills| humagen[Humagen workspace]
  peer[Another agent] -->|A2A ingress| humagen
  humagen -->|MCP connections| servers[MCP servers]
  humagen -->|A2A peers| other[Another agent]
```

A connection that gives Humagen's agents a tool does not offer that tool to
your AI tool. The Humagen MCP offers Humagen's own management operations only.
