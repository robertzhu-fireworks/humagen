---
name: humagen-deploy
description: Plan, validate, install, upgrade, and diagnose self-hosted Humagen deployments. Use for local setup, Docker Compose, Helm, Flux, sign-in, storage, model providers, and rollout verification.
---

# Deploy Humagen

Identify the requested outcome and the target before choosing commands.
For an existing deployment, find its source of truth and current image or
binary version. Confirm the host, cluster context or namespace from the
provided context. For a new deployment, determine whether it is a local
trial or a shared workspace.

Use the guide and examples from the release being installed. In a Humagen
checkout, read `docs/guides/deploy.md`, `docs/reference/spec.md` and the target
files at that revision. For an installed copy of this skill, start with the
[published guide](https://docs.withhumagen.com/guides/deploy/) and compare it
with the matching [release](https://github.com/urmzd/humagen/releases).
When prose and the target's configuration disagree, check the release's
CLI and templates and report the mismatch.

| Target | Starting point |
| --- | --- |
| Local trial | [Install](https://docs.withhumagen.com/guides/install/): `install.sh`, then `humagenctl start` |
| Development with hot reload | [Develop](https://docs.withhumagen.com/guides/develop/): `make dev` and `make web` |
| One host | [Docker Compose](https://docs.withhumagen.com/guides/deploy/#docker-compose) |
| Kubernetes | The chart at `oci://ghcr.io/urmzd/charts/humagen` ([Install](https://docs.withhumagen.com/guides/install/#kubernetes), [Helm](https://docs.withhumagen.com/guides/deploy/#kubernetes-with-helm)) |
| Google Cloud | [Install: Google Cloud](https://docs.withhumagen.com/guides/install/#google-cloud) |
| Kubernetes managed from Git | [Flux](https://docs.withhumagen.com/guides/deploy/#flux) and the deployment repository's workflow |

## Work through the deployment

1. **Read the effective settings.** `System` controls listeners, sign-in,
   state, event delivery, file storage and the sandbox. `Platform` controls
   workspace models, agents, tools and connectors. Check the service's flags
   and rendered spec together. Keep credentials in references and report
   missing reference names without printing their values.
2. **Validate the planned change.** Run `humagenctl config check -f PATH` with
   the target release. For Compose or Helm, validate the rendered
   configuration too. With a Compose or Kubernetes deploy slot configured,
   `humagenctl deploy -f PATH -o DIR` writes files for review. Choose a new
   output directory. The local target has no render mode. Rendering can
   consult credential stores when the spec names them. Use env references
   in a plan that should avoid credential-store access. For a plan-only
   request, stop at the diff and render. Report what those checks establish.
3. **Apply through the existing deployment workflow.** Keep the target and
   the effects within the user's request. For an upgrade, read the
   [upgrade guide](https://docs.withhumagen.com/guides/upgrading/), check
   migration order and rollback compatibility, and preserve durable state.
   Keep the image and chart matched to the intended release.
4. **Verify the running system when the request includes live validation.**
   Confirm the running version, liveness, readiness and sign-in. Complete one
   session with an approved model when the request covers that test. Check
   connectors or file access when the change affects them. Record the checks
   actually observed.

Read [deployment checks](references/deployment-checks.md) for private sign-in,
replicas, upgrade planning, or diagnosing a specific failure.
