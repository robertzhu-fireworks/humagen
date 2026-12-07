---
name: humagen-experience
description: Design or review Humagen's landing page, docs, console, and agent interfaces. Use when placing information, reducing duplicate copy, linking skills or MCP tools, or keeping the product experience consistent across surfaces.
---

# Design the Humagen experience

Read `docs/brand/` and `docs/reference/design-requirements.md`. Apply the
`style-brand` web reference and, for console work, its AI workspace reference.
Use the checked-in implementation to verify a claim before writing it.

## Give each surface one job

| Surface | Decision it supports | What belongs there |
| --- | --- | --- |
| Landing page | Is this useful to my team? | One real workflow with its result. Use a focused **View on GitHub** button and direct links to the relevant docs. |
| Docs | How do I set it up or use it? | Durable concepts, versioned procedures and examples. Link from the exact step in the landing page or console. |
| Console | What is happening and what can I do? | Current state, controls, decisions and evidence. Show the next action and a status badge. Open detailed evidence on request. |
| Skills | How does an agent carry out this task? | A procedure with prerequisites, decision points and checks. Link to the matching guide for release-specific commands. |
| API and MCP | What can an agent call and what comes back? | Structured inputs, outputs, errors and permission boundaries. Read the OpenAPI contract and the MCP tool declarations for the operation. |

1. List the information the user needs in the order they need it.
2. Pick its owner in the table. Give other surfaces a short label and a direct
   link when the information becomes relevant.
3. Use the same name for each object in the console, docs and contracts. Explain
   a setting in the docs. Show its effective value and next action in the console.
4. Check the real path. For example, show an approval in a recorded session,
   link the action policy guide, and let the console show who can act and why.
   Keep the complete policy schema in its reference.

Read [API](../../../docs/api/index.md), [AI tools](../../../docs/ai/index.md), [Connections](../../../docs/reference/connections.md)
and the [Spec](../../../docs/reference/spec.md) when exposing capabilities to
agents. Check each direction of the integration. A connector that gives
Humagen access to a tool does not imply Humagen exports that tool.

## Review a workspace reference

- Separate session scope (project, environment, repositories) from actions that
  edit a draft. Show effective scope using the same pickers as the composer.
- Give discovery controls a real destination. Mentions address people and agents.
  Skills add reusable procedures to the draft. Coordinator recommendations open
  their source with an editable reply. Preserve permissions at each entry point.
- Keep the first screen about starting or resuming work. Show one compact
  recommendation preview and reveal evidence on request. Use Humagen's own mark,
  type and spacing across both themes. Test when a short screen or open pane
  leaves less room for pickers.

## Verify the result

- Check the first screen for one main action and one piece of evidence. Remove
  repeated notices, captions and actions. Put details behind a clearly named link.
- Align related elements on one grid. Use the brand's type, spacing and controls.
  Stabilize loading and empty states. Keep motion purposeful and honor reduced motion.
- Open the before and after screenshots at the same desktop and phone sizes in
  both themes. Exercise keyboard focus, loading and failure for changed controls.
  Confirm the brand fonts loaded.

Linear's [product docs](https://linear.app/docs) and
[developer reference](https://linear.app/developers/graphql) show the same
objects at different levels of detail. Follow the same placement principle.
See [progressive disclosure](https://www.nngroup.com/articles/progressive-disclosure/)
for deciding which detail to show first.
