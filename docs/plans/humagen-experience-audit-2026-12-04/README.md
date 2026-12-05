# Humagen experience audit

December 4, 2026 · Console, shared components, public site, and Slack preview

**Fix Workspace Pause All first.** The action submits unsaved reminder and stop-rule settings. Then make decisions, run actions, and the resulting files traceable through one session.

This is the baseline for the [experience plan](../2026-12-humagen-experience.md). It follows the console from New through projects, sessions, decisions, and results. The [route inventory](routes.csv) identifies 120 route cases and their rendered headings. The [component inventory](components.csv) lists 929 JSX and component-factory definitions with source locations. It includes the console, shared packages, Slack preview, and public site. Component entries include shells and icons as well as standalone controls.

The [AI UX Playground cross-check](ai-ux-playground.md) maps published patterns and skill checks to the observed Humagen screens.

## Findings to fix first

| Priority | Observed | Change and acceptance |
| --- | --- | --- |
| Critical | **Pause All Agents** shares the settings save handler. After a reminder edit to 47 minutes, a browser intercept recorded a workspace update with `paused: true`, `reminder_after_seconds: 2820`, and stop rules. The intercept prevented the request from reaching the server. [Screen](evidence/workspace-controls.png) · [Intercept](evidence/pause-check.json) | Separate workspace pause and resume from settings edits. Use the current revision and update only the run-control state. Keep drafts through confirmation, success, refusal, and conflict. Verify that reminder and stop-rule changes require **Save Changes**. |
| High | The parked file approval calls attention to the same request in the transcript card and the active run summary. The collapsed label gives the run’s state, while the card supplies the file name and decision. The vertical amber line makes the entire card look selected. [Screen](evidence/approval-phone.png) | Show where the agent asked in the conversation. Link it to one actionable decision above the composer. Put the destination, requested change, and preview next to the buttons. Use a short status label for attention. Cover one, several, and stale requests. |
| High | The composer handles Escape with an empty draft as a stop request when a run can be stopped. [Composer source](../../../apps/console/src/Composer.tsx#L609) | Reserve Escape for dismissing or exiting the focused control. Put the explicit stop action on the relevant run and test keyboard use with two parallel runs. |
| High | A direct link to a missing artifact displays the general empty library and offers to create new items. The URL continues to name the missing artifact. [Screen](evidence/missing-artifact.png) | Show **Artifact unavailable** with a route back to the library or source session. Use the same wording for missing and inaccessible artifacts. Test with an empty and a populated library. |
| High | At 1024 pixels, the open workbench and sidebar compress the session title to a few letters. The existing screen helper folds the sidebar for some cases at this width. [Screen](evidence/workbench-1024.png) | Collapse secondary actions by available pane width. Keep the title and primary action readable. Exercise the whole split view with the sidebar open at 1024 pixels. |
| Medium | The viewer can open Environments read-only. The same viewer sees “Start with New” in the sidebar even though New is unavailable. [Screen](evidence/viewer-environments.png) | Show instructions and links the current person can use. Distinguish readable and manageable settings in navigation. Keep server permission checks on direct links. |

## Console pages

### Work and projects

| Pages or layouts | Observation and disposition |
| --- | --- |
| Home and project-scoped New | Both use the same starting prompt. Keep project, environment, and agent selection near the composer. Keep their labels visible while options load. Show which project will receive the session before sending. |
| Projects, workspace project, empty project, configured project | The empty project offers setup. Launch has Setup, Action items, and Recents. Bring remaining action items above setup for projects already in use. Keep each item’s owner, status, source thread, and assign action together. Bound the list and link to the full view. |
| Fork Project | The dialog keeps the current project visible. State which threads, files, permissions, and tasks the fork includes. Keep focus inside the dialog and restore it to the opener on cancel. |
| Sessions, Waiting, History, Assignments | History and Assignments resolve to Sessions. Waiting uses a filtered session list. Preserve the filter in the URL and show the blocking request at row level. Link to that request in the session. |
| Alerts, Watching, item details | Alerts and Watching share the navigation. The GitHub item route identifies its pull request. Watching uses the shared modal for deletion and Escape dismisses it. Apply that pattern to destructive actions throughout the console. Keep the affected item and result link in the alert. [Screen](evidence/alert-modal-phone.png) |
| Automations and Schedules | Schedules resolves to Automations. A missing schedule has a specific empty state. Keep the canonical title and one primary creation action. Show the trigger, next run, last outcome, and any paused state on the automation row. |
| Missing page and Notifications alias | The missing route has a clear state. The old top-level Notifications URL resolves to Alerts. Track alias destinations and continue serving links that still arrive from existing notifications. |

### Conversation and workbench

| Pages or layouts | Observation and disposition |
| --- | --- |
| Thread and composer | The seeded thread renders agent turns, message actions, and the reply field. The plus menu opens and focuses Attach Files from the keyboard. Slash commands show actions and skills in one list. Some descriptions truncate on phones. Keep plus for setup, slash for search, and mentions in text. Expose complete command names and descriptions to assistive technology. |
| Approvals, questions, runs, message actions | Group child work by parent request. Give each active run one explicit stop action. Preserve typed drafts while switching requests. Offer Yes or No, choices, or a short answer according to the request. Keep quick reactions and overflow together. Move secondary actions into overflow before the last icon wraps onto its own line. |
| Details, Activity, Sources, Instructions | The areas cover execution state, timeline, source references, and turn preview. Give every link a stable target for its run or turn. Show the source and scope of carried context. Make each empty or unavailable state specific to the pane. |
| Workspace, Files, Artifacts, Memory, Scratchpads, Sandboxes | Show the same file identity when it appears in a result, a session pane, or the library. Prefer revision labels and previews for saved outputs. Keep transient scratch and sandbox contents clear in their own views. |
| Browser, Terminal, Changes | The Browser route renders its pane with the configured Chromium provider. This capture showed `about:blank` when reopened. Label an empty tab, a saved frame, a stopped environment, and an active browser distinctly. Balance the browser or terminal surface with the transcript. Changes should open the exact revision under review. |
| Related sessions, People, Share | Related sessions and people have separate views. Show which thread is a child or fork and link back to its source. Keep permission changes in People & Access. After a modal or pane closes, return focus to the relevant opener. |

### Agents

| Pages or layouts | Observation and disposition |
| --- | --- |
| Agents, Store, Network, New Agent, Setup | Each opens inside the same shell. A missing Store package shows a reason alongside the browse list. A missing handoff shows both a loading label and an error. End loading when the request fails. In Network, give relationships a readable list and accessible text. |
| Overview, General, Look, Prompt, Model | Profile settings repeat several category entries and can compress the agent title on a phone. Preserve the agent identity, expose the current section, and group controls by the change they make. Use the shared model selector with a current value and accessible search. [Screen](evidence/agent-settings-phone.png) |
| Access, Context, Memory, Slack | Give each permission, context source, memory scope, and channel connection a readable current state. Show who can grant or edit it. Keep personal, project, and workspace scope visible wherever the setting can inherit. |
| Control, Alerts, Approval queue, Review, Evals, Revisions | Separate stopping future work, handling active work, and settings saves. Call out the affected agent. Use consistent timestamps, actor names, and result links for alerts, approvals, reviews, evaluations, and revisions. |

### Library and connections

| Pages or layouts | Observation and disposition |
| --- | --- |
| Artifacts, Library Deliverables, direct artifact links | Artifacts and Deliverables both offer Document, Sheet, and Slides in OpenDocument formats, plus PDF Report. Carry those names and formats across preview and export. Keep one record and preview for each result. Fix direct links for unavailable items. |
| Knowledge, Knowledge graph, Memory, Memory Files | The text and graph routes open separately. Missing corpus and source routes name the missing resource. Use the same specificity for other libraries. Keep scope, source, and version visible. Provide an equivalent list for graph results. |
| Skills, Catalog, Tool catalog, legacy Connections | Legacy Connections and the tool catalog reach the MCP plugin surface. The source catalog reports no entries. Keep browse, connect, and enable distinct. Link back from a tool detail to the current filtered list. |

### Settings and access

| Pages or layouts | Observation and disposition |
| --- | --- |
| Profile, Appearance, Notifications, Voice | Keep personal Access inside Profile. The old top-level Access concept needs no separate page. Show approval notification and quiet-hours settings together. Offer duplex voice in the composer when enabled. Link to its setting from a labeled help affordance. |
| Workspace, Agent Controls, People | Workspace already groups platform roles and automation assignments. Use one cue and one disclosure for the selected agent and its eligibility rules. Keep descriptions and controls aligned at desktop width and stacked on phones. Keep workspace agent controls in the admin area, apart from personal Access. |
| Conversation context in Workspace | The settings expose a character cap for recent messages. Move history budgeting into the coordinator and provider runtime. Surface what context went into a turn where it can be inspected. |
| Environments | **New environment** appears top right for the writer. The viewer can read the page without a creation action. Preserve the header pattern. Show environment revision and image readiness separately from running session capacity. |
| Model providers, Models alias, Routing alias | The old Models link opens Agents. Routing opens Model providers. Make the destination clear in new links. Show configured providers, available providers, and agent model choice at their respective levels. |
| Apps, GitHub, MCPs, Granola, account aliases | Apps and MCPs have related navigation. GitHub and Granola details render in context. Repository routes without an installation show a generic error and **Retry**. Give that state a path to Apps and keep retry for recoverable failures. Distinguish enabled, connected, and tested. |
| Limits, Usage, Usage table, Health | The usage chart has a table route. Keep time ranges and units consistent between them. Health has a populated state after loading. Surface the sample count with the rate and show loading and failure at the same location. |
| Audit, Deletion queue, Action policies | Scope is central on workspace, project, and personal policy pages. Keep inherited values clear and show overrides where users can act. Confirm destructive changes in the common modal. Keep a dated outcome and the actor in the audit record. |

## Shared components and responsive layouts

| Family | Change to apply across screens |
| --- | --- |
| Page and nested settings headers | Give each screen one primary heading or tab header. Align the heading and primary action. Group secondary actions in the same overflow pattern. Reserve space for the current title while sections load. |
| Sidebar, pinned groups, tabs | Make labels and expansion controls reachable by keyboard and touch. Use neutral selected backgrounds for navigation and distinct focus rings. Some neutral workbench tabs still use a red underline. Reserve semantic colors for the states they describe. |
| Entry fields and pickers | Align labels and controls in settings rows. Use the same accessible selection component for searchable agent and environment lists. Use one error style, useful field descriptions, and stable accessible names. Retain the selected value when options load or fail. |
| Lists, tables, cards, and charts | Use ruled rows for record lists. Group actions at the end on wide screens and keep them reachable on phones. Use data tables when comparisons or role assignments need columns. Give charts equivalent values in a list or table. |
| Menus, dialogs, confirmations | Keep menus anchored and inside the viewport. Use dialogs for destructive decisions and credential setup. Use expansion for optional detail. Manage Escape, focus restoration, disabled state, and pending requests consistently. |
| Status, progress, empty, and error | Derive status from the authoritative request or run. Place status next to the affected object. Give each empty state a clear action when the person can take it. Keep failure visible until the person can retry or return. Distinguish approval from execution. |
| Transcript, approvals, code, and workbench | Keep the composer and active decision easy to reach. Preserve the document scroll position when menus open. Give growing run lists, long drafts, diffs, and terminals their own bounded scroll. Handle long targets and monospaced content without widening the page. |

The route capture found no document-level horizontal overflow at 390 or 1280 pixels. The 1024-pixel split demonstrates why that check is insufficient on its own. Test container widths and accessible control names as well as the viewport. The 768-pixel fixture pass covers the tablet layout.

## Public website and Slack

| Surface | Observation and disposition |
| --- | --- |
| Public home | The local Astro build opens with the product proposition and **Read the docs**. Parallel work, approval, and result sections appear further down. Bring one complete review example and its result into the first screen. Keep the docs reachable in the header. [Screen](evidence/public-home.png) |
| Terms, missing page, deployment entry | Terms and the missing page render in the local build. Deployment follows its redirect to the [GCP deployment guide](https://docs.withhumagen.com/guides/deploy-gcp-vm/). Preserve these plain entry points and use the product’s shared navigation on public pages. |
| Slack messages, home, threads, forms | The [Slack fixture inventory](slack-fixtures.csv) covers 163 representations. The local preview renders 136, fails on 25, and skips two without blocks. In the failing branch, the preview treats every action element as a button. [Preview source](../../../packages/renderslack/src/preview.tsx#L124) Render each supported element by type so mixed-action blocks are available for review. |
| Posting and connected results | Show destination, draft, approval, attempt, and receipt in order. Use the same request ID across Console and Slack. Retry delivery with the same operation key and return the original receipt on success. Exercise this with one authorized sandbox post and one draft GitHub review. |

## Implementation and verification order

1. Separate pause from settings persistence. Add a browser check for a dirty draft, a denied pause, and a version conflict. Update the two stale session scenarios before using the suite as a release gate.
2. Finish the session decision loop. Seed two questions and a file approval during parallel work. Verify keyboard and touch selection, draft retention, stop boundaries, retries, and one result for one write.
3. Finish navigation from project action item to agent run, then to artifact and receipt. Cover inaccessible deep links and refresh. Check the open workbench at 1024 pixels and verify shared controls in each role.
4. Exercise Browser start, empty, reconnect, takeover, and teardown. Capture the active and parked pod counts for two sessions. Test a denied takeover before adding a Desktop surface. Follow the [compute and environment plan](../2026-12-humagen-experience.md).
5. Repair the Slack preview and compare the same decision and result across the console and sandbox Slack. Check first-paint public proof and the return path to docs.

## Verification record

- **Console** · 120 route cases, 480 captures, light and dark at 390 × 844 and 1280 × 800. The route sweep recorded zero uncaught page errors and zero document overflow flags. Follow-up samples covered signed-out and viewer views, the keyboard composer, Health after loading, and the 1024-pixel split.
- **Screen suite** · The unfiltered suite failed on the retired `[data-pane-row="post-only"]` selector. The next run failed waiting for an **Ask a Question** button in the file-approval fixture. The file approval rendered. End-to-end question delivery remains unverified. The other 38 scenarios passed at 390, 768, and 1280 pixels in both themes, for 228 captures and zero failed layout checks.
- **Public site** · 16 captures from the local production build and its deployment redirect. The audit does not establish the state of the deployed home or Terms page.
- **Coverage limits** · Chromium phone emulation and seeded records. Populated source and corpus tabs, authenticated GitHub repository details, native phone browsers, live Slack delivery, OAuth, and real GitHub writes remain unverified. The Browser capture does not establish continuity or session isolation.
