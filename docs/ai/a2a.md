# Agent2Agent

Humagen speaks [A2A 1.0](https://a2a-protocol.org/v1.0.0/specification/)
JSON-RPC in both directions. An agent outside Humagen can send tasks to one of
your agents, and your agents can send approved tasks to another agent.

## Receive tasks

A deployment can publish one Agent Card at `/.well-known/agent-card.json` and
accept tasks at `POST /api/a2a` for one agent in one project, from one OIDC
machine.

1. Set `server.a2a` in the System document: the tenant, the machine's subject,
   the agent and the project ([Agent2Agent ingress](../reference/spec.md#agent2agent-ingress)).
2. Enable the agent in the project and make the machine a member of it.
3. Issue the machine an access token for the API audience with the single
   scope `humagen:a2a:use`.
4. The other agent sends `SendMessage`, `GetTask` or `CancelTask` with
   `A2A-Version: 1.0` and the bearer token.

Each task is one Humagen run that acts as the machine. Tools that would run on
their own wait for approval, and review happens in Humagen. The binding takes
text tasks up to 64 KiB and answers with polling. It does not stream, push
notifications or take attachments.

## Send tasks

1. Name the peer under `a2a_peers` in the System document: its HTTPS endpoint,
   its credential, and the tenant, project and agent that may use it
   ([Agent2Agent peers](../reference/spec.md#agent2agent-peers)).
2. Add `send_a2a` to the agent revision's tools.
3. Set the applicable `external_messages` action policy to `ask` or `allow`.

Each send waits for the person the run acts for to approve the exact text and
endpoint, in Auto mode too. One call sends at most 768 bytes of text.
