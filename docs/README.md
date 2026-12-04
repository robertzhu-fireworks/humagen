# Start with Humagen

A **project** groups people, agents and their shared work. A **session** holds a conversation. A **run** records one agent’s work on a request, including its status and result.

## Install and start

Install the binary on Linux or macOS and start a workspace on your machine:

```sh
curl -fsSL https://raw.githubusercontent.com/urmzd/humagen/main/install.sh | sh
humagen start
```

1. Answer the first-start questions in the terminal. Open <http://127.0.0.1:8080>.
2. In **Settings → Model providers**, enable a provider and configure a model the entry agent can use. This step needs access to the chosen model.
3. Open a new session and send `@humagen What can you help me do in this workspace?`. Open **Activity** in the session to inspect the run.

The local workspace keeps conversations in memory. To keep work across restarts, set `HUMAGEN_POSTGRES_URL` or follow the [deployment guide](guides/deploy.md). For Docker, Kubernetes and Google Cloud, see [Install](guides/install.md). To build from a checkout, see [Develop](guides/develop.md).

## Work with other agents

The [development configuration](https://github.com/urmzd/humagen/blob/main/examples/dev/humagen.yaml) defines a lead, a researcher and a writer. The lead’s `access.spawn` list names the two agents it can call. Read [how agent calls work](architecture/agent-calls.md) alongside the file, then use the [configuration reference](reference/spec.md) to change the models and permissions.

## Try it without a model

This example needs no model and no GitHub token. It turns three sample findings into a GitHub review with a severity, a suggested fix and evidence for each finding. You need Git and Go at the version listed in [go.mod](https://github.com/urmzd/humagen/blob/main/go.mod).

```sh
git clone https://github.com/urmzd/humagen.git
cd humagen
go run ./examples/github-review
```

Look for the verdict line, "Needs changes", then three findings: Must fix, Should fix and Note. Compare the report with the [example source](https://github.com/urmzd/humagen/blob/main/examples/github-review/main.go) and [expected output](https://github.com/urmzd/humagen/blob/main/examples/github-review/preview.md).

## Where to go next

| To | Read |
|----|------|
| Work in Slack or GitHub, give agents tools, keep work going | [Guides](guides/index.md) |
| Run Humagen for a team | [Deploy](guides/deploy.md) |
| Manage the workspace from Claude Code or another AI tool | [Use with AI](ai/index.md) |
| Call Humagen from code | [Use the API](api/index.md) and the [API reference](api/reference/) |
| Change models, sign-in and limits | [Configuration](reference/spec.md) |

Every page is listed in the [documentation index](catalog.md).
