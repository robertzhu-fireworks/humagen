# AI UX Playground cross-check

**Use Human in the loop as the acceptance model for Humagen’s first project review.** An agent proposes a specific change, a person makes a decision, and the session shows the outcome. The [experience audit](README.md) supplies the Humagen baseline.

## Patterns and product evidence

| Reference | Humagen check |
| --- | --- |
| [Human in the loop](https://aiuxplayground.com/pattern/human-in-the-loop) | The demo page names the audience, shows the email, states why confirmation is required, and presents send, edit, and decline. Humagen’s [file approval](evidence/approval-phone.png) shows the payload and file path. Add the policy reason and a meaningful diff. Keep one actionable copy. Test that changing the file revision invalidates the previous decision. |
| [Human-in-the-loop teardown](https://aiuxplayground.com/teardowns/compare/human-in-the-loop) | The comparison documents three jobs that need different treatment. Ask for missing information in the conversation. Set standing connector permissions in settings. Approve a specific file change or post at the point of action. |
| [Agentic UX](https://www.aiuxplayground.com/frameworks/agentic/) and [Per-Action Autonomy](https://www.aiuxplayground.com/pattern/per-action-autonomy) | Use the Confirm model for consequential actions. Let policy bound routine work by capability. Show which policy applies to the workspace, project, agent, or connector. Keep workspace pause separate from reminder edits and per-run stop. [Pause request](evidence/pause-check.json) |
| [Tool Use](https://aiuxplayground.com/pattern/tool-use) and [Agents category](https://www.aiuxplayground.com/patterns/agents/) | Use task rows when several agents are active and a person needs their status. The catalog folds the old Task Queue link into Tool Use. Humagen already bounds [Active runs](../../../apps/console/src/ActiveRuns.tsx#L195) and links to transcript evidence. Show the task or decision target without relying on hover. Keep detailed calls expandable. |
| [Interrupt and Resume](https://aiuxplayground.com/pattern/interrupt-and-resume) | Keep the work already recorded when a person stops a run. Label which run stopped and show what can continue. In Humagen, Escape with an empty composer can stop session work. Use Escape for dismissal and a named control for the run. [Composer source](../../../apps/console/src/Composer.tsx#L608) |
| [Context Chip Management](https://aiuxplayground.com/pattern/context-chip-management) | Show which files and explicitly selected sources the next message includes. Make explicit inputs removable before sending. Keep inherited project context and the coordinator’s context budget inspectable in the Sources pane. |
| [Sandbox Preview](https://aiuxplayground.com/pattern/sandbox-preview) and [Audit Trail](https://aiuxplayground.com/pattern/audit-trail) | Review the actual file diff, destination, or affected records before approval. Show the actor, result, and receipt after execution. A Chromium frame shows browser state. The preview and receipt must describe effects the runtime can verify. |

## Skills and local checks

The catalog publishes review instructions as `SKILL.md` files. The pattern pages describe product behavior. Use the published checks with Humagen’s existing design guidance. [Skill vs prompt](https://aiuxplayground.com/guides/skill-vs-prompt) · [Humagen design requirements](../../reference/design-requirements.md)

| Skill reviewed | Check on Humagen |
| --- | --- |
| [Web Design Guidelines](https://aiuxplayground.com/skills/web-interface-guidelines) | Retain the shared confirmation dialog for destructive actions. Watching opened the dialog and Escape dismissed it in the local audit. Add an explicit scope and confirmation to Pause All. Use stable links for pending decisions and unavailable results. I checked these rules in the [upstream Vercel guidelines](https://raw.githubusercontent.com/vercel-labs/web-interface-guidelines/main/command.md). [Alert dialog](evidence/alert-modal-phone.png) |
| [WCAG Accessibility](https://www.aiuxplayground.com/skills/wcag-accessibility) | Verify that keyboard focus stays visible above the dock, dialog focus returns, run controls have useful names, updates are announced without repetition, and touch targets meet the criterion. The current evidence covers selected keyboard paths. Screen-reader announcements and conformance remain unverified. [Upstream skill](https://github.com/addyosmani/web-quality-skills) · [WCAG 2.2](https://www.w3.org/TR/WCAG22/) |
| [Better Layout](https://aiuxplayground.com/skills/better-layout) | Resize the split workbench with the navigation open. The title clipped to a few letters at 1024 pixels even though the document fit. Keep the title and primary action reachable and move secondary controls as the pane narrows. [Workbench screen](evidence/workbench-1024.png) |
| [Impeccable](https://aiuxplayground.com/skills/impeccable) | Its audit and polish guidance covers hierarchy, layout, and accessibility. Humagen’s existing design guidance already covers that work. Keep the existing review process and verify the documented empty, loading, failure, and ready states in the browser. [Upstream source](https://github.com/pbakaus/impeccable) |

## First verification scenario

1. Start a project session with three agents. Show task names, active states, and one stop action for each running agent.
2. Ask a decision question while another agent proposes a file change. Keep both discoverable above the composer and link each from its originating message.
3. Answer the question and review the file diff. Change the proposed revision and confirm it requires a new decision.
4. Approve the current revision. Simulate a failed write and then a delivery retry. Confirm one resulting artifact and one receipt for the successful operation.
5. Repeat on a phone and in the 1024-pixel workbench. Check keyboard focus, touch targets, and screen-reader announcements.

I checked the published demo state and pattern descriptions. The browser host was unavailable for interactive testing of the external demo. The comparison uses local audit screenshots and source checks. It does not certify WCAG conformance or live provider delivery.
