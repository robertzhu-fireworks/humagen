# Humagen baseline design critique

Expert review of commit `1f4ace5f1` using Owl-Listener's `designer-skills` at `42241ae`. I applied heuristic evaluation, affordance, density, and hierarchy checks. I inspected the three routes at 1280×800 and 390×844 in light and dark. I also opened the Sessions loading, empty, and failure views and the scrolled phone settings.

The tasks are to find a session, reply in it, and configure a built-in agent. Severity 3 is major, 2 is minor, and 1 is cosmetic.

| Severity | Finding | Evidence | Recommended change and tradeoff |
|---|---|---|---|
| 3 · Error recovery | Sessions shows “Request failed (503)” and “No sessions match these filters” together. The page cannot tell the person whether to retry or change filters. The desktop sidebar has its own retry, outside the results area. | `home-failure-1280-light.png`, `home-failure-390-dark.png` | Show “Couldn't load sessions” and one Retry in the failed results area. Reserve “No sessions match” for a successful search. If a refresh fails, retain the current rows and say they may be out of date. |
| 2 · Density and scan order | The phone list wraps filters onto four rows. Status and Updated still claim space from names. The urgent session is shortened to “Review the pa…”. Unfiltered loading uses shorter, variable-width bars, while loaded rows use equal-width surfaces and a column header. | `home-390-light.png`, `home-loading-390-light.png` | Fit Place and Project on one row, use short relative times, and give names two lines. Keep the table and reserve its row geometry in SkeletonRows. Two-line names cost some vertical space. |
| 2 · Empty-state recovery | “No sessions match these filters” gives no recovery action in the results. The search field's clear button only addresses the search query. | `home-empty-390-dark.png`, `home-empty-1280-light.png` | Provide one Clear Filters action if it resets the whole filter set. Keep the search field's clear button scoped to the query. |
| 2 · Workspace hierarchy | The infrastructure explanation precedes the agent controls. Lengthy policy copy separates Memory from Triage. At 390×844, Triage appears only after scrolling. | `settings-390-light.png`, `settings-agents-390-light.png` | Place Title, Memory, and Triage agent selectors together before the infrastructure note. Nest the approval toggle under Memory and keep its policy text available. The policy still needs to be visible before an administrator turns it on. |
| 1 · Composer affordance | Reply stays visible, but the phone composer shows Settings as an icon where desktop shows Manual. The first view gives no text cue to the current mode. | `session-390-dark.png`, `session-1280-dark.png` | Check mode recognition with a short draft and a mode change. If people miss it, label the same settings control with the active mode. Preserve the single-line reply area and its fixed position. |
| 1 · Status consistency | Text keeps Done and Failed understandable in both themes. Both use a dot while Urgent uses a pill in the same list. The brief asks for status pills. | `home-1280-dark.png`, `home-390-light.png` | Use the existing status pill with current semantic colors. Reserve room for the longest state so the title column stays steady across updates. |

**Keep:** The desktop table puts comparable fields on one line. The transcript clearly separates the person's prompt and the agent's reply. The composer stays at the bottom.

**First fix:** Give Sessions its own retry and show empty results only after a successful request.

**Outside the evidence:** Keyboard focus, touch target dimensions, draft and send behavior, settings persistence, live status changes, and the exact loading-to-ready transition.
