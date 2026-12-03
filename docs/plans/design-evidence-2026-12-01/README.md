# Humagen design evidence, December 2026

**Test whether someone can find the work that needs them, act once, and verify the result.** Humagen already supports the pieces. The largest gap is evidence that people can connect them when several agents are active.

```text
Slack or Alerts → Exact request → Decision in its session → Changed file or result
                                        ↑                         │
                                        └────── Request a change ─┘
```

## What changed

| Period | Earlier pattern | Later evidence | What to preserve or investigate |
| --- | --- | --- | --- |
| October 23–30 | A project rail, agent roster and control-plane pages organized work by object. | The workspace prototype put the conversation, proposed decision, sources and versioned deliverable side by side. | Keep the selected version visible when a person asks for a revision. [Prototype and native examples](https://github.com/urmzd/humagen/blob/main/docs/assets/workspace-prototype/README.md) |
| November 8–11 | Separate activity entries made people reconstruct which agent answered which prompt. | A message acquired a trace. Follow-up requests asked for nested tool calls and distinct status per prompt. | A summary can stay short if a person can open the exact failed child. [Message traces](https://github.com/urmzd/humagen/pull/297) |
| November 19–23 | The Alerts banner and transcript both invited action on one approval. | On the matched phone capture, removing the banner left one decision card and exposed the original request. Two waiting labels remained. | Distinguish reaching a decision, approving an action, and dismissing a notification. [Phone before](https://github.com/urmzd/humagen/blob/6188356d3311984a9a452c77ce08f55a934a7884/pr-session-approval-banner/before-light-390x844.png), [phone after](https://github.com/urmzd/humagen/blob/6188356d3311984a9a452c77ce08f55a934a7884/pr-session-approval-banner/after-light-390x844.png) |
| November 20–December 1 | People reported a late composer, an apparently silent run and a result they could not open. | Home now draws the composer before agents load. The console also measures screen changes and slow interactions. | Immediate typing, first visible progress and opening the final result are three different outcomes. [Composer change](https://github.com/urmzd/humagen/pull/462), [browser metrics](../../reference/metrics.md) |
| November 19–December 1 | A Slack answer included a work summary and a Run Details button. | The later Slack change removed that button. The historical screenshot still shows it. | Keep thread-specific results concise. Date screenshots whenever they serve as product evidence. [Earlier fixture](../../assets/slack-work-summary/after-finished-390.png), [later change](https://github.com/urmzd/humagen/pull/608) |

## What we have

| Evidence | Inventory | What it establishes |
| --- | ---: | --- |
| Design requests | 79 distinct session IDs grouped into 43 requests | Repeated owner priorities. The [request ledger](requests.csv) gives each request one primary theme. |
| Original design | 25 HTML boards, 25 captures and an index. Source PDFs contain 13 and 12 pages. | The intended workspace, including its flow map, communication diagram, permissions, forks and Slack bridge. [Original boards](https://github.com/urmzd/humagen/tree/4af2ac8288747db59678267b70a33732ec7f8115/docs/assets/control-plane/boards) |
| Interactive prototype | A seven-page walkthrough, 88 recorded browser checks and 13 file checks | A person can try clarification, inspect a result and request a slide revision. Execution in the concept is simulated. [Walkthrough and scope](https://github.com/urmzd/humagen/blob/main/docs/assets/workspace-prototype/README.md) |
| Native acceptance | Historical record of 266 responsive captures and 399 dark captures | The team verified specific flows, including a native document correction that preserved the source checksum. External-account coverage varies by integration. [Acceptance record](../2026-10-workspace-final-acceptance.md) |
| Visual collections | 57 pinned Git collections, including 51 asset branch tips and 35 historical component story files | A route back to a specific design or screenshot. Branch evidence includes proposed work. [Collection index](visual-collections.csv) |
| Local screenshot catalogue | 8,657 indexed captures across 84 groups, including 41 before/after mockup entries | Coverage across the console and references. The catalogue recorded 407 unmatched before cases and 258 byte-identical comparisons. These flags measure evidence quality. |

The local catalogue and Git collections overlap. The Git file index contains 2,161 paths and 1,971 distinct content hashes.
The private companion includes the available session transcripts, original PDF paths, restored HTML boards, November mockups and native audit.

## What the requests tell us

| Primary concern | Requests out of 43 | Recurring question |
| --- | ---: | --- |
| Visual structure | 21 | Which controls belong together, and which labels or boxes can disappear? |
| Surface continuity | 8 | Can I begin in Slack, GitHub or a project and return to the same work? |
| Attention | 7 | Which prompt needs me, what would I authorize, and where can I stop it? |
| Feedback speed | 4 | Did my message register, and has useful work started? |
| Delivery | 3 | Can I open, inspect and revise the file an agent made? |

Visual structure drew the most design requests. A failed file open can still block the entire job.
The chosen test crosses attention, surface continuity and delivery in one observable task.

## What works and what remains uncertain

| Job | Evidence of working behavior | Remaining gap |
| --- | --- | --- |
| Start | A composer accepts draft text while agent data loads. A permitted starter inserts a draft. | Time from opening Home to the first accepted message, especially on a phone. [Composer regression](../../../apps/console/src/composer-early.dom.test.tsx) |
| Supervise | The phone approval card names the agent, target path and proposed content. The workbench can show a change beside its session. | Whether people can identify the correct request under concurrency, using keyboard, touch or a screen reader. [Workbench](../../architecture/workbench.md) |
| Recover | A failed delegation can offer Retry. The console posts a follow-up naming the agent and request. | A retry of one underlying tool operation has different semantics. Measure whether people understand which work will repeat. [Retry handling](../../../apps/console/src/Room.tsx) |
| Verify delivery | The native document test opened a corrected file and checked its contents. A later session reported an unreadable result during real work. | A baseline for successful opens across file types and entry surfaces, with expired and unavailable results counted. |
| Track the design | The requirements table preserves acceptance details and specific evidence. | Its 92 DES/OPS rows use 82 distinct IDs. DES-080 occurs four times across three distinct descriptions. A completion percentage based on IDs would mix different work. [Requirements](../../reference/design-requirements.md) |

## One experiment at three scales

1. Give a participant two runs. Ask them to find one pending write, explain its consequence, decide, then open the resulting file.
2. Repeat with one run and ten runs. Vary similar titles, sibling agents, an expired request and a reconnect. Counterbalance order.
3. Compare the existing flow with a direct link to the exact decision and result. Keep content and permissions identical.
4. Start with new operators and returning reviewers. Include keyboard-only use, a phone and a Slack-originated request.
5. Count unassisted completions over all assigned tasks. Count wrong-target actions, abandoned tasks and failures to open the file separately.
6. Time from the visible notification to the correct decision and from decision to verified result. Report medians, p90 and sample sizes.
7. Investigate each wrong-target action before wider rollout. Advance when completion improves across loads without increasing wrong-target actions. Treat small samples as directional.

For production, count eligible decisions, unique decisions acted on and successful result opens. Deduplicate retries by decision.
Segment by entry surface, input device and active runs in bounded bands. Keep session IDs and message text out of metric labels.
Capture one missed or abandoned journey per segment to explain its numbers. Existing browser timing can distinguish slow UI from time spent searching.

## Scope and method

The AgentSpec search examined 1,357 indexed sessions across four connectors before December 1 at 23:47:21 UTC.
It searched user messages across working directories for product names, design language, interface elements and interaction problems.
The archive pass screened 648 saved Codex and Claude Code transcripts, including October sessions absent from the live results.
We included product-specific design requests and related public-site work. Mirrored prompts and follow-up copies share a request.
Scripted fixtures, automated reviews and infrastructure-only requests did not enter the theme counts.
Of the 79 included IDs, 53 appeared in live results and 75 had an archived transcript. Those sets overlap.

Git evidence uses main at `f14297824`, the last board snapshot before removal, and fetched asset branch tips.
Visual inspection covered both PDF contact sheets and selected prototype, native and before/after screens. The larger catalogue supplied inventory counts.
The records supply owner feedback and engineering verification. Independent participant baselines, production completion rates and customer prevalence remain unknown.
