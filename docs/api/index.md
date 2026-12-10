# Use the API

The console and the Slack app work through one HTTP API. A script, a service
or another agent can do everything they do. The
[API reference](reference/) lists every route with its permission, request,
response and a request sample.

| To | Read |
|----|------|
| Call a route from a script or a service | This page, then the [API reference](reference/) |
| Follow what an agent does while it works | [Events](events.md) |
| Start and continue conversations | [Conversations](conversations.md) |
| Call the API from TypeScript | [TypeScript client](client.md) |
| Manage the workspace from an AI tool | [The Humagen MCP](../ai/mcp.md) |
| Let an agent outside Humagen send tasks | [Agent2Agent](../ai/a2a.md) |

## Base URL

A local server answers at `http://127.0.0.1:8080`. A deployment answers at its
`server.public_url`. Every route is under `/api`, and the path has no version
prefix. The contract is
[`api/openapi.yaml`](https://github.com/urmzd/humagen/blob/main/api/openapi.yaml)
(OpenAPI 3.2). Download it from [`/api/openapi.yaml`](openapi.yaml) on this
site to generate a client in another language.

## Authenticate

| Caller | Credential |
|--------|------------|
| A local server with development sign-in (`make dev`, `-auth=dev`) | None. Every request is the same admin. The server refuses this mode off loopback. |
| A browser | The `humagen_session` cookie that sign-in at `/auth/login` sets. |
| A person on the command line | An OIDC access token from your identity provider: `Authorization: Bearer <token>`. With primary sign-in, roles come from grants to the verified person ID. |
| A machine | An OIDC client-credentials access token. It may do exactly what its `humagen:<permission>` scopes allow. |

Humagen issues no API keys of its own. Get the access token from the identity
provider that `auth.oidc` names. Its audience must be `auth.oidc.audience`.
An ID token is refused. The `humagenctl` command line reads its token from
`HUMAGEN_TOKEN`.

To try sign-in on your machine, run `make dev-signin`. It starts a loopback
identity provider with test people. See
[Sign in locally](../reference/authorization.md#sign-in-locally).

### Authenticate a machine

A machine sends an OIDC access token issued for the API audience by
client credentials: `Authorization: Bearer <token>`. It has no role. It may do
exactly what the `humagen:<permission>` scopes on its token allow, and its
workspace comes from the token's tenant claim. Each operation's `x-permission`
in the [API reference](reference/) names the scope it needs.

A Slack surface needs at least `humagen:agents:read`, `humagen:runs:read`,
`humagen:runs:write` and `humagen:billing:read`, plus the write scope for each
inbox action it offers. The Slack app's Home lists a mapped person's projects,
which takes `humagen:projects:read` too. An app run as a client
(`HUMAGEN_CLIENT`) reads its client and its bindings, which takes
`humagen:clients:read`. It also catches up on each bound project's
announcements in the project's inbox, which takes `humagen:projects:read`.
Without it, release notes and announcements made while the app was away never
reach Slack. See [security](../architecture/security.md) to set up the
identity provider.

## Make a first call

Start a local server with `make dev`, then ask who you are:

```sh
curl -s http://127.0.0.1:8080/api/me
```

Against a deployment, send your token:

```sh
curl -s -H "Authorization: Bearer $HUMAGEN_TOKEN" https://humagen.example.com/api/me
```

Start a run. The server answers `202 Accepted` with the run, and its `id`:

```sh
curl -s -X POST http://127.0.0.1:8080/api/runs \
  -H 'Content-Type: application/json' \
  -d '{"agent": "humagen", "text": "What can you help me do?"}'
```

Follow the run's events as they happen. Each event is one `data:` line of
server-sent events:

```sh
curl -sN "http://127.0.0.1:8080/api/events?run=RUN_ID"
```

The agent needs a model. Without one the run fails with
`@humagen needs a model provider`. Enable a provider in **Settings › Model
providers**, or with the `set_model_provider` tool of the
[Humagen MCP](../ai/mcp.md).

Send `Idempotency-Key` with `POST /api/runs` to make a retry safe. A second
request with the same key from the same caller joins the run the first one
started.

## Errors

An error is a JSON object with the status saying what kind:

```json
{"error": "request body is not the expected JSON"}
```

Some errors add a `code`, such as `file_not_text`. Another workspace's object
answers `404`, never `403`.

| Status | Means |
|--------|-------|
| `400` | The body is not the expected JSON, or carries a field the route does not know |
| `401` | No credential, or one that is not valid |
| `403` | The caller lacks the route's permission |
| `404` | No such object, or one the caller may not see |
| `409` | The request conflicts with the current state |
| `413` | The body is larger than 1 MiB |
| `402`, `429` | A limit refused a run. The body is a `Refusal`: the `limit`, what `remaining`, the `policy` and when it `resets_at` |

A browser that sends a state-changing request from another origin gets a
plain-text `403` before the request reaches a handler. Bearer callers are not
browsers and are not affected.

## Lists and paging

Each list route has its own `limit`, with a default and a cap that the
[API reference](reference/) gives. A list that pages answers with `next`, an
opaque cursor or `null`. Send it back as `before` to read the next page.
A few routes take `after` or `page` instead. The reference names the
parameters of each route.

## Limits

- A request body is at most 1 MiB.
- A person posts at most 30 thread messages a minute, and a project takes at
  most 120. A post over that answers `429`.
- A conversation starts at most 600 runs a minute, and a person has at most 25
  runs in flight. The deployment sets both in `rooms`
  ([configuration](../reference/spec.md)). Both answer `429`, and the
  conversation's rate sends `Retry-After`.
- Spend and run limits are policies. A run they refuse answers `402` or `429`
  with a `Refusal`. See [Permissions](../reference/authorization.md).

## Clients

[`@humagen/client`](client.md) is the TypeScript client, generated from the
contract. For another language, generate a client from
[`openapi.yaml`](openapi.yaml), or call the routes directly as above.
