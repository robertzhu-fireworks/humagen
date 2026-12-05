# Humagen side-by-side design review

## Live comparison

Storybook opens the baseline and updated console builds with matching fixture data. Use **Screen** to explore the audited routes and **Viewport** to compare desktop and phone widths. Both builds follow the browser’s color scheme. **Open console** opens either build at full size.

| Compare | What to try |
| --- | --- |
| [Composer controls](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--composer-controls) | Open **+**. Change **Approval mode** directly. **Talk Live** includes an enable link when the deployment has no voice provider. |
| [File approval](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--file-approval) | Select the pending run to jump to the approval in the conversation. |
| [Agent activity](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--agent-activity) and [Workbench](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--workbench) | Inspect activity in context. Switch Workbench to 1024 pixels to try the compact header. |
| [Agent assignments](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--agent-assignments) | Find Coordinator, Approval, and automation assignments at the top of one list. Open an agent’s settings or requirements from its row. |
| [Workspace controls](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--workspace-controls) | Edit a reminder and pause agents. The reminder stays in the form until you save it. |
| [Unavailable artifact](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--unavailable-artifact) | Open a missing artifact and return to the list. |

Build both consoles from their respective checkouts. The baseline in this review is `be16d3aa183fd617be5c39a04314ce27f641ece7`.

```sh
# Run in the baseline checkout
pnpm --filter @humagen/console exec vite build --outDir /tmp/humagen-review-before

# Run in the updated checkout
pnpm --filter @humagen/console exec vite build --outDir /tmp/humagen-review-after
SCREENS_REVIEW_BASELINE=/tmp/humagen-review-before HUMAGEN_WEB=/tmp/humagen-review-after \
  node --experimental-strip-types scripts/screens/run.ts

# Start Storybook in another terminal after the fixtures are ready
pnpm --filter @humagen/console storybook
```

The fixture command starts two isolated local services and seeds the same scenarios in both. Keep it running while using Storybook. Changes made in a panel apply only to that panel’s local service.

### Live screenshots

| Screen | Desktop dark | Desktop light | Phone dark | Phone light |
| --- | --- | --- | --- | --- |
| Composer controls | [View](live-evidence/composer-controls-dark-desktop.webp) | [View](live-evidence/composer-controls-light-desktop.webp) | [View](live-evidence/composer-controls-dark-phone.webp) | [View](live-evidence/composer-controls-light-phone.webp) |
| File approval | [View](live-evidence/file-approval-dark-desktop.webp) | [View](live-evidence/file-approval-light-desktop.webp) | [View](live-evidence/file-approval-dark-phone.webp) | [View](live-evidence/file-approval-light-phone.webp) |
| Agent activity | [View](live-evidence/agent-activity-dark-desktop.webp) | [View](live-evidence/agent-activity-light-desktop.webp) | [View](live-evidence/agent-activity-dark-phone.webp) | [View](live-evidence/agent-activity-light-phone.webp) |
| Workbench | [View](live-evidence/workbench-dark-desktop.webp) | [View](live-evidence/workbench-light-desktop.webp) | [View](live-evidence/workbench-dark-phone.webp) | [View](live-evidence/workbench-light-phone.webp) |
| Agent assignments | [View](live-evidence/agent-assignments-dark-desktop.webp) | [View](live-evidence/agent-assignments-light-desktop.webp) | [View](live-evidence/agent-assignments-dark-phone.webp) | [View](live-evidence/agent-assignments-light-phone.webp) |
| Workspace controls | [View](live-evidence/workspace-controls-dark-desktop.webp) | [View](live-evidence/workspace-controls-light-desktop.webp) | [View](live-evidence/workspace-controls-dark-phone.webp) | [View](live-evidence/workspace-controls-light-phone.webp) |
| Unavailable artifact | [View](live-evidence/unavailable-artifact-dark-desktop.webp) | [View](live-evidence/unavailable-artifact-light-desktop.webp) | [View](live-evidence/unavailable-artifact-dark-phone.webp) | [View](live-evidence/unavailable-artifact-light-phone.webp) |

[Workbench at 1024 pixels](live-evidence/workbench-split.webp) · [Pause confirmation](live-evidence/workspace-confirmation.webp)

## Conversation decisions

The decision card puts the request, proposed change, and actions in the conversation. Active runs opens the specific request. File approvals show the destination and preserve the proposed contents line by line. The receipt keeps the decision separate from the tool’s result.

A Yes or No question sends the answer as soon as the person clicks. Other choices start empty, support the arrow keys, and submit through **Send Answer**. Written answers accept `@agent` references. After a failed send, the draft stays in the card and the person can retry.

Use the fixture command above with `f3db0615135944f20849f058bef31b036eca61b0` as the baseline checkout to reproduce this comparison. Both consoles use the same approval, Yes or No question, and written question. [Human in the loop pattern](https://aiuxplayground.com/pattern/human-in-the-loop)

| Live Storybook | Desktop dark | Desktop light | Phone dark | Phone light |
| --- | --- | --- | --- | --- |
| [File approval](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--file-approval) | [View](decision-evidence/file-approval-dark-desktop.webp) | [View](decision-evidence/file-approval-light-desktop.webp) | [View](decision-evidence/file-approval-dark-phone.webp) | [View](decision-evidence/file-approval-light-phone.webp) |
| [Yes or No question](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--yes-or-no-question) | [View](decision-evidence/yes-or-no-question-dark-desktop.webp) | [View](decision-evidence/yes-or-no-question-light-desktop.webp) | [View](decision-evidence/yes-or-no-question-dark-phone.webp) | [View](decision-evidence/yes-or-no-question-light-phone.webp) |
| [Written reply](http://127.0.0.1:6006/?path=/story/humagen-live-comparison--written-reply) | [View](decision-evidence/written-reply-dark-desktop.webp) | [View](decision-evidence/written-reply-light-desktop.webp) | [View](decision-evidence/written-reply-dark-phone.webp) | [View](decision-evidence/written-reply-light-phone.webp) |

[Approved proposal](decision-evidence/approved-action.webp) · [Declined proposal](decision-evidence/declined-approval.webp) · [Recorded choice](decision-evidence/recorded-choice.webp) · [Recorded reply](decision-evidence/recorded-reply.webp) · [Failed reply with draft](decision-evidence/reply-error.webp)

The Yes or No screenshots compare the one-click card with the previous draft at `0c4f91a205cfc53d638a537b87629f1af0ad05e6`.

## Design concept archive

[Open the concept gallery](http://127.0.0.1:4754/docs/plans/humagen-side-by-side/) · [Experience audit](../humagen-experience-audit-2026-12-04/README.md) · [AI UX Playground cross-check](../humagen-experience-audit-2026-12-04/ai-ux-playground.md)

**Review 24 proposed layouts against captured screens.** Choose a design area, then switch the width and theme. Use **Audited view** to select a related current screen. Open either panel at full size when you need to read its details.

- **Current** contains captured console screens, the public site build, and a local Slack fixture. The proposals use illustrative records for the same tasks. The names and data can differ from the captures.
- **Proposed** is an interactive design preview. Actions simulate approval, posting, assignment, cancellation, and environment state within the preview.
- The local server can show all 120 audited console views. The branch includes 112 representative baseline captures and a route-to-proposal index. Several routes share a single proposal when they use the same layout and controls.

## Decisions for review

| Area | Proposed layouts | Status |
| --- | --- | --- |
| Session | Approval and questions, parallel runs, composer, activity and sources, workbench, session files, sharing and related sessions | Pending review |
| Projects | New, project action items, sessions and assignments, alerts, automations | Pending review |
| Agents and library | Agent directory and Store, agent settings, artifacts and formats, knowledge and memory | Pending review |
| Settings | Agent assignments, pause and policies, personal settings, environments, apps, usage and audit | Pending review |
| Connected surfaces | Public website and Slack receipts | Pending review |

### Concept screenshots

- [Session comparisons](evidence/session.webp)
- [Projects and navigation comparisons](evidence/projects.webp)
- [Agents and library comparisons](evidence/library.webp)
- [Settings and connected surfaces comparisons](evidence/settings.webp)
- [Phone approval comparison](evidence/approval-phone.webp)
- [Gallery on a phone](evidence/gallery-mobile.webp)

### Open the archive from a checkout

From the repository root, start a local server and open the gallery URL. The representative captures work from a fresh checkout.

```sh
python3 -m http.server 4754 --bind 127.0.0.1
```

[Open the gallery](http://127.0.0.1:4754/docs/plans/humagen-side-by-side/)

To expose the full audit archive, serve the captured routes under the gallery’s optional `all/` path. Provide an `available.json` manifest there. Use the original folders named `dark-390`, `light-390`, `dark-1280`, and `light-1280`.

The [proposal catalog](scenes.js), [route index](archive.json), and mock screens in this folder are the review source. Record approved directions here before changing the product.

Chromium rendered 96 matching comparisons at 390 × 844 and 1280 × 800, in light and dark. The browser check covered nine interactive paths and checked the workbench header at 1024 pixels. It also opened alternate comparisons for questions, the knowledge graph, action policies, model providers, and an unavailable page.
