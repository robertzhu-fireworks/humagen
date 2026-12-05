# The Humagen MCP

`POST /api/mcp` is an MCP server for running a workspace from an AI tool. Each
management operation of the API is a tool: agents, evals, sessions and runs,
messages, alerts, connections, model providers, schedules and settings. A call
runs as you, through the same route the console calls, so your client is
offered only what your permissions allow.

## Add it to your client

In Claude Code, add your workspace's address and a token:

```sh
claude mcp add --transport http humagen https://humagen.example.com/api/mcp \
  --header "Authorization: Bearer $HUMAGEN_TOKEN"
```

A local server with development sign-in needs no token:

```sh
claude mcp add --transport http humagen http://127.0.0.1:8080/api/mcp
```

Any other client that speaks MCP over streamable HTTP works the same way: give
it the URL and the `Authorization` header. The token is an access token from
your identity provider, as for the API ([Authenticate](../api/index.md#authenticate)).

The server is stateless and answers with JSON, so each request stands alone.
To check it without a client, list the tools:

```sh
curl -s -X POST http://127.0.0.1:8080/api/mcp \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}'
```

## Tools

An administrator is offered these 57 tools. Another person is offered the ones
their permissions allow.

| Area | Tools |
|------|-------|
| Agents | `list_agents`, `list_agent_revisions`, `create_agent`, `revise_agent`, `reset_agent`, `get_agent_control`, `put_agent_control`, `get_agent_roster`, `get_agent_health`, `list_agent_changes` |
| Agent store | `list_store_packages`, `install_store_package`, `remove_store_package` |
| Evals | `list_eval_suites`, `create_eval_suite`, `update_eval_suite`, `delete_eval_suite`, `run_eval_suite`, `list_eval_runs` |
| Conversations | `send_messages`, `send_messages_under`, `list_messages`, `get_message`, `get_message_context`, `rate_message`, `stop_message`, `trace_message`, `list_threads`, `get_run`, `get_analytics` |
| Agent work | `agent` calls another agent for part of the work. `get_context` reads the place a conversation came from, such as a Slack thread or a pull request |
| Alerts | `list_alerts`, `acknowledge_alert`, `change_alert_state`, `list_alert_rules`, `create_alert_rule`, `update_alert_rule`, `delete_alert_rule` |
| Connections | `list_connection_presets`, `get_connection`, `check_connection`, `authorize_connection`, `disconnect_connection` |
| Model providers | `list_model_providers`, `set_model_provider`, `delete_model_provider`, `check_model_provider` |
| Schedules | `list_schedules`, `create_schedule`, `update_schedule`, `delete_schedule`, `pause_schedule`, `resume_schedule`, `run_schedule` |
| Settings | `get_settings`, `update_settings` |

Each tool except `agent` and `get_context` is one API operation. Its name is
the operation's `operationId` in snake case, its input is the operation's
parameters and body, and it needs the operation's permission. The
[API reference](../api/reference/) documents each one.

## Hints

Your client sees whether a tool reads, removes or repeats safely. The hints
come from the contract, not from the HTTP method:

| Hint | Set by | Means |
|------|--------|-------|
| `readOnlyHint` | `x-readonly: true` | The call changes nothing |
| `destructiveHint` | `x-destructive: true` | The call removes something |
| `idempotentHint` | `x-idempotent: true` | The change is safe to repeat |

A tool with no hint is a change that is neither destructive nor safe to repeat.
One call returns at most 64 KiB.

## Read before you change

A revise names the revision it edits (`expected_rev`). Read the agent first,
then revise it, so two people do not overwrite each other's change.
