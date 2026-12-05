# Humagen side-by-side design review

[Open the local gallery](http://127.0.0.1:4754/docs/plans/humagen-side-by-side/) · [Experience audit](../humagen-experience-audit-2026-12-04/README.md) · [AI UX Playground cross-check](../humagen-experience-audit-2026-12-04/ai-ux-playground.md)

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

## Screenshots

- [Session comparisons](evidence/session.webp)
- [Projects and navigation comparisons](evidence/projects.webp)
- [Agents and library comparisons](evidence/library.webp)
- [Settings and connected surfaces comparisons](evidence/settings.webp)
- [Phone approval comparison](evidence/approval-phone.webp)
- [Gallery on a phone](evidence/gallery-mobile.webp)

## Open from a checkout

From the repository root, start a local server and open the gallery URL. The representative captures work from a fresh checkout.

```sh
python3 -m http.server 4754 --bind 127.0.0.1
```

[Open the gallery](http://127.0.0.1:4754/docs/plans/humagen-side-by-side/)

To expose the full audit archive, serve the captured routes under the gallery’s optional `all/` path. Provide an `available.json` manifest there. Use the original folders named `dark-390`, `light-390`, `dark-1280`, and `light-1280`.

The [proposal catalog](scenes.js), [route index](archive.json), and mock screens in this folder are the review source. Record approved directions here before changing the product.

Chromium rendered 96 matching comparisons at 390 × 844 and 1280 × 800, in light and dark. The browser check covered nine interactive paths and checked the workbench header at 1024 pixels. It also opened alternate comparisons for questions, the knowledge graph, action policies, model providers, and an unavailable page.
