# Humagen experience plan

**Proposed · December 4, 2026**

~~~text
Project → Session → Agent runs → Deliverable
             ↑          ↓           ↓
         Composer ← Decision      Review → Post result
             │
          Workbench → Browser · Terminal · Changes
~~~

**Build the project-to-result flow first.** A person can start work, supervise parallel agents, answer a question, and verify a result from the same session. Give Chromium a place in that flow as the session’s Browser. Use a shared set of states and controls across the console, projects, and connected channels.

## What the references show

| Reference | Observed pattern | Humagen decision |
| --- | --- | --- |
| [OpenBot public demo](https://openbot.run/app-preview) and [overview](https://openbot.run/) | The launch demo shows plan progress, grouped subagents, agent messages, questions, reactions, and files. Opening the run group exposes child tasks, elapsed times, and one-line findings. A waiting group shows who has yet to reply, above the composer. | Group related activity where the request happened. Give active work a compact summary near the composer and keep the result in the conversation. |
| [AI UX Playground approval demo](https://aiuxplayground.com/pattern/human-in-the-loop) | The proposal names the audience, shows the complete message, and explains the rule. Edit opens the draft in place. The pattern distinguishes the decision from the outcome of execution. | Name the action and destination, show the exact payload, and offer the supported decision in context. Record the eventual outcome separately. |
| Supplied Codex, Claude, and Slack captures | Compact, searchable pickers keep setup close to the prompt. Selectable navigation distinguishes opening an item from expanding its group. Slack exposes reactions alongside the message. | Reuse Humagen’s pickers, popovers, action bar, and page headers. Give the same control the same behavior across surfaces. |
| [Humagen design evidence](design-evidence-2026-12-01/README.md) and [current preview changes](https://github.com/urmzd/humagen/pull/762) | The repo already has a compact Active runs list, project action items, reactions, an image settings page, and a Chromium screenshot pane. Prior captures record repeated waiting labels and broken transitions from alerts to results. | Consolidate state and actions in the existing components. Judge changes through a complete job with a real result. |

The evidence covers public demos, supplied captures, and Humagen’s repo. OpenBot already demonstrates meaningful overlap in team agents and parallel work. Judge Humagen by how well it carries a governed action from proposal through execution across a project, its conversation, and connected tools. [OpenBot’s introduction](https://openbot.run/news/introducing-openbot)

## The session

| Surface | Proposed behavior |
| --- | --- |
| Conversation | Show the request, the response, and the work’s evidence in order. Keep a short request at the point where the agent asks. When a decision resolves, show who acted and what happened next. |
| Active runs | Show up to three rows before the list scrolls. Prioritize work waiting on the person and keep the selected row in reach. A row shows agent, task, state, and the latest brief result. Open it to see elapsed time, child calls, sources, and the full trace. |
| Decisions above the composer | Show the next actionable request for the person. When several are pending, show a count and accessible previous and next controls. An inline request or alert opens and focuses this same decision. |
| Composer | Keep text entry available while data loads and while agents work. Use **+** for files and session settings, **/** for searchable actions, and **@** for agents and supported references. Keep drafts and attachments on failure and when a decision opens. |
| Workbench | Open Browser, Terminal, or Changes alongside the conversation. Link to the exact file, version, or step. Stack the views on phones and return focus to the opener when the pane closes. |

### Launch review example

~~~text
Conversation   Launch Editor proposed a change to plan.md   Review change
Active runs    Scout · Retros ready   Forge · Working       View all 4
Decision       Apply the change to plan.md?
               Preview diff    Keep current file    Apply change
Composer       +   Reply or @mention                             Send
~~~

Keep the same request ID behind **Review change** and the decision panel. If a second request arrives, it adds to the pending count. It leaves the open decision and its draft in place.

### Agent work and decisions

1. Keep one coordinator responsible for the conversation by default. Give each delegated run its own task, context references, and outcome. Show the run under its parent. Keep requests from different people distinct.
2. Put **Stop run** on the active run row. Give each run one Stop action. Show **Retry** after failure when the runtime supports it. Pending rows can expose **Start** or **Cancel** when those actions exist.
3. Use **Delegate** for parallel work while the coordinator continues. Use **Fork** for a linked conversation from a message. Use **Change answering agent** for an explicit transfer of future replies. Keep earlier messages and record who changed the agent. Carry only authorized context into a child. [Handoffs and threads RFC](../rfcs/0011-handoffs-and-threads.md)
4. Give each approval or question a durable request ID. The dock and transcript read the same state, and the exact item has a deep link. Show the destination, impact, policy reason, and full diff or draft before approval. Bind approval to the reviewed revision. A revised payload requires a fresh decision.
5. Give questions **Yes or No**, a choice list, or a short answer. Keep the question visible during entry. Support typed alternatives and references where the question allows them. Preserve drafts on failure and show when another authorized person answers or a question expires.
6. Show **Approved** while the operation is queued or running. Show **Applied**, **Posted**, or **Failed** after execution. Give each write or post an idempotency key and receipt. Return the existing receipt if a delivery retry follows success. A file proposal points to one artifact and its expected revision.

Closing a tray leaves the request pending. The latest state survives reload, reconnect, and action from a connected channel. Reactions show who reacted and can flag a message for attention. Keep policy decisions in the explicit approval controls.

## Projects, navigation, and settings

| Area | Change | Completion check |
| --- | --- | --- |
| Project | Make **Threads**, **Action items**, and **Files** usable from the project. Pull proposed action items from structured outcomes. Show source, owner, and status. Let a member assign an item to an eligible project agent. | A retry preserves one item and one active assignment. Completion links to the run, its result, and the original request. |
| Sidebar | Make every listed project and conversation selectable. Give expand, pin, and overflow distinct controls. Keep the active item visible as Recents scrolls. | Pointer and keyboard users reach the same project or thread. Expand changes the group without changing selection. |
| Settings | Keep identity and an expandable access summary under **Profile**. Keep workspace roles, policies, and agent assignments under **Workspace**. Use one assignment list and shared selector for platform and automation roles. Build eligibility from available tools and instructions with a preview of matching agents. | Rows align on phone and desktop. An admin can see which requirements exclude an agent. Existing assignments and permission checks survive the change. |
| Context | Let the coordinator assemble the next turn from the thread, project instructions, and authorized outputs. Show what the run used in **Details**. Apply provider-aware context budgets and record where the platform summarizes or omits history. | A follow-up retains relevant reasoning and sources. Test legacy history preferences and explicit overrides before retiring the character-count control. |
| Environments | Keep **New environment** beside the title. Show runtime capabilities, approved image version, repositories, and owner where relevant. Use one environment picker for local and cloud setups. Run setup scripts through the platform’s approved image build path. Workspace configuration controls explicit host mounts. | People can tell which runtime and image they will use. A failed update preserves the verified image. Credential values stay in the vault and out of prompts, images, and logs. [Reusable environments RFC](../rfcs/0013-reusable-environments.md) |
| Shared controls | Standardize settings rows, neutral focus and selection, anchored menus, and confirm dialogs. Use status colors for actual status. Show the duplex voice icon when available, with an enable link in the composer menu. Use approved connector marks, including Granola’s. | Actions have the same labels, spacing, keyboard behavior, and accessible names across pages. Delete opens a modal with safe focus and a visible failure state. |
| Deliverables | Use Documents, Sheets, and Slides as the visible types, with OpenDocument editable originals. Keep versions, preview, download, and review together. | The user opens the correct version, requests a change, and receives a new version. Delivering it twice leaves one destination record. |
| Connected surfaces | Return Slack and GitHub results to the initiating thread with an action-specific receipt. Give the next step when the installation or requester lacks a write grant. | A real sandbox Slack message posts once. An explicitly enabled GitHub test repository receives one draft PR with the expected diff and link. [GitHub write flow](../reference/github.md#separate-fix-pull-requests) |

## Chromium and the desktop

**Use managed Chromium for Browser.** Pin the Playwright and Chromium pair in a Humagen-managed image. Expose browser version and environment under Details. Show the page the agent is using, with real tabs, an address, downloads, and **Take control**. Use the existing screenshot route for the first frame. Measure it before adding a page stream. Keep the accessible element list for keyboard use. [Playwright browser builds](https://playwright.dev/docs/browsers) · [Playwright screencast API](https://playwright.dev/docs/api/class-screencast)

Use one active browser runtime per session. Scope each profile, tab, and control token to that session. A service-side gateway checks the session and current actor on every action. Permit simultaneous viewing and give input to one controller at a time. Stage agent input during human control, then refresh page context before resuming. Route private sign-in through explicit takeover and persist only the storage that policy permits. The existing provider can be shared across a workspace, so session ownership requires a runtime change. [Current browser behavior](../guides/browser.md) · [Playwright browser contexts](https://playwright.dev/docs/browser-contexts)

Use **Desktop** as a separate capability for work that needs native windows, system dialogs, or desktop apps. A bounded Linux desktop can use the same workbench viewer. An authenticated display gateway can deliver its frames through a client such as noVNC. Validate the browser flow first and prove Desktop against a named native-app job. Keep the trusted Mac connector available as its own host-specific path. Its native capture requires local screen and accessibility permissions. [Current Mac desktop connector](../guides/desktop.md) [noVNC](https://novnc.com/)

### Runtime lifecycle

| State | Compute | What the person sees |
| --- | --- | --- |
| Stopped | Zero session pods. Keep the environment revision, saved files, transcript, and permitted checkpoints. | Resume and the last saved result. |
| Starting | A reconciler creates one sandbox pod for the session on demand. Concurrent entry points join that start. | Starting, with a bounded timeout and retry. |
| Active or in control | Agent browser work, interactive human control, or another authorized operation holds a lease. Viewer presence controls frame delivery. | Live, with the current controller and a Stop action where authorized. |
| Waiting or idle | Save authorized state and release compute when nothing needs it. An approval can park with zero pods. | Waiting for input, or Stopped, with the saved checkpoint and last frame clearly dated. |
| Resume or update | Verify access again, restore permitted state, and reuse pinned image layers. Offer an explicit switch to a newer environment revision. | Resume progress, the active image version, and a prompt when a site needs sign-in again. |

The **cache** is image layers by digest and separately stored, scoped session state. A worker process, in-memory browser profile, and interactive desktop use compute. Pin the environment revision for the session and offer an explicit update for the next restart. The current image check can affect the next run of an existing session. Migrate deliberately and cover old session records. [Current image behavior](../guides/deploy.md) · [Reusable environments RFC](../rfcs/0013-reusable-environments.md)

Start with a session-owned Browser pod. Continue using isolated execution for agent tools until a session pod can preserve the existing tool, connector, egress, and file boundaries. Route create and resume requests through a reconciler keyed by workspace and session. Fence stale generations and remove abandoned workloads. Two concurrent starts or a worker restart must still yield at most one active pod. Measure image pull, browser boot, first frame, and teardown separately. [Current run isolation](../rfcs/0004-isolated-runs-and-person-context.md) · [Kubernetes leases](https://kubernetes.io/docs/concepts/architecture/leases/)

## Delivery order

1. **Prove the session loop.** Seed one launch project with three parallel agents, one question, one file approval, a failed child, and a completed file. Build the compact run list and one decision dock against existing durable state. Record the before and after of the same session.
2. **Complete the project loop.** Open a thread from an action item, delegate the work, review the resulting file, and verify delivery. Finish shared navigation, command, settings, and message patterns through that workflow.
3. **Ship managed Chromium.** Prove the snapshot and takeover flow in the Browser pane. Add session ownership, resumable state, authenticated viewing, then on-demand Kubernetes lifecycle and streaming. Test two sessions and two people before opening a Desktop prototype.
4. **Validate the connected workflow.** Run the launch exercise against local fixtures first. Then test one sandbox Slack post and one authorized draft PR, from request through receipt. Record which capabilities remain unavailable with the sandbox credentials.

## Acceptance

- On phone and desktop, a person finds the exact pending decision and acts from the session using one interactive copy. Compare one run, three runs, and an overflowing list. Test light, dark, keyboard, and touch.
- Reconnect, double submission, stale edits, refusal, and downstream failure leave the correct outcome with no duplicate side effect. Confirm the reviewed payload matches what was executed.
- A person can open the final file or receipt, return to the originating request, and find the next action after reload. Measure time to first visible run, time to decision, and result-open success against the seeded baseline.
- Two sessions stay isolated. Human takeover requires an explicit grant. A closed pane stops streaming, and a parked or stopped session reaches zero pods. Test cold start, cache hit, restart, revoked access, and restore.
