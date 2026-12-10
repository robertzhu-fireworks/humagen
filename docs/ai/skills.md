# Agent skills

A skill is a set of instructions that a coding agent (Claude Code, Codex,
Cursor and others) loads for one kind of task. The Humagen repository carries
its skills in
[`.agents/skills`](https://github.com/urmzd/humagen/tree/main/.agents/skills).

| Skill | For |
|-------|-----|
| [`humagen-deploy`](https://github.com/urmzd/humagen/tree/main/.agents/skills/humagen-deploy) | Plan, install, upgrade and diagnose a deployment: local, Docker Compose, Helm, Flux, sign-in, storage and model providers |
| [`humagen-experience`](https://github.com/urmzd/humagen/tree/main/.agents/skills/humagen-experience) | Design or review Humagen's own console, docs and agent interfaces. For contributors |

## Install

Install them with the [skills CLI](https://github.com/vercel-labs/skills):

```sh
npx skills add urmzd/humagen                                            # every skill, into this project
npx skills add urmzd/humagen --skill humagen-deploy -a claude-code -g   # one skill, for every project
```

Then ask your agent for the task, for example "upgrade our Humagen Helm
release to the latest version". The skill reads the
[deployment guide](../guides/deploy.md) for the release you run and checks each
change with `humagenctl config check` before it applies it.

## Skills or the MCP

A skill teaches an agent how to operate Humagen from the outside: files,
commands and clusters. The [Humagen MCP](mcp.md) lets an agent act inside a
running workspace: agents, schedules and settings. Use both to set up a
workspace and then run it.
