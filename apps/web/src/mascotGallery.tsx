import { Mascot, type MascotPersona, mascotPersonas, type OrbState } from "@humagen/web";
import { MarkAct, type MarkActName } from "@humagen/web/MarkAct";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "@humagen/render-web/fonts.css";
import "./styles.css";

/**
 * Humagen's mascots: each persona in each pose, moving as it would at work.
 * Open /mascot-gallery.html on the dev server; add `?theme=light` for the
 * light theme. It calls nothing on the platform and is not part of the built
 * console.
 *
 * Under them, Humagen's own mark as four boxes with eyes, in each of its acts
 * (MarkAct). No page of the console shows an act yet: this is where they are
 * seen.
 */
const states: [OrbState, string][] = [
  ["idle", "Idle"],
  ["searching", "Investigating"],
  ["thinking", "Thinking"],
  ["calling", "Using a tool"],
  ["composing", "Writing"],
  ["delegating", "Handing off"],
  ["waiting", "Waiting for you"],
];
const looks: Record<MascotPersona, [string, string]> = {
  detective: ["Researcher", "oklch(0.62 0.14 40)"],
  writer: ["Writer", "oklch(0.7 0.13 190)"],
  engineer: ["Engineer", "oklch(0.68 0.15 135)"],
  scientist: ["Analyst", "oklch(0.66 0.15 300)"],
  inspector: ["QA Reviewer", "oklch(0.66 0.14 250)"],
  spy: ["Humagen", "oklch(0.64 0.19 25)"],
  plain: ["Helper", "oklch(0.72 0.13 85)"],
};
/** Each act of the mark: its name, and what it shows for someone who cannot see it. */
const acts: [MarkActName, string, string][] = [
  ["blink", "Blink", "They stand still and blink."],
  [
    "chase",
    "Chase",
    "They run round a ring after each other, each one larger than the one in front.",
  ],
  ["leapfrog", "Leapfrog", "One goes round the ring, round the outside of each neighbour in turn."],
  [
    "line",
    "Line and build",
    "They form a line, a wave goes along it, and they build the mark again.",
  ],
  ["spread", "Spread", "They pull in tight, burst apart to four sizes, and come home."],
  ["story", "The whole act", "They chase, form a line, build the mark, and spread."],
];
if (new URLSearchParams(location.search).get("theme") === "light")
  document.documentElement.dataset.theme = "light";

/** The mark as boxes: one cell per act, in the page's own black or white. */
function MarkActs() {
  return (
    <section data-testid="mark-acts">
      <h2 className="mt-10 mb-4 text-aui-muted text-aui-sm">The mark as boxes</h2>
      <div className="grid max-w-[60rem] grid-cols-[repeat(auto-fill,minmax(15rem,1fr))] gap-4">
        {acts.map(([act, name, shows]) => (
          <figure
            key={act}
            data-act={act}
            className="m-0 overflow-hidden rounded-aui-lg border border-[var(--humagen-rule)]"
          >
            <MarkAct
              act={act}
              label={`The Humagen mark as four boxes with eyes. ${shows}`}
              style={{ width: "100%" }}
            />
            <figcaption className="px-3 pb-3 text-aui-sm">{name}</figcaption>
          </figure>
        ))}
      </div>
    </section>
  );
}

function Gallery() {
  return (
    <main className="min-h-dvh bg-aui-bg p-8 text-aui-fg">
      <h1 className="mb-6 font-medium text-aui-lg">Humagen mascots</h1>
      <div
        className="grid items-end gap-x-4 gap-y-8"
        style={{ gridTemplateColumns: `8rem repeat(${states.length}, 9rem)` }}
      >
        <span />
        {states.map(([s, label]) => (
          <span key={s} className="text-aui-muted text-aui-xs">
            {label}
          </span>
        ))}
        {mascotPersonas.map((persona) => (
          <div key={persona} className="contents">
            <span className="self-center text-aui-sm">{looks[persona][0]}</span>
            {states.map(([state]) => (
              <Mascot
                key={state}
                persona={persona}
                state={state}
                size={110}
                color={looks[persona][1]}
              />
            ))}
          </div>
        ))}
      </div>
      <h2 className="mt-10 mb-4 text-aui-muted text-aui-sm">In a thread, at 32px</h2>
      <div className="flex items-center gap-6">
        {mascotPersonas.map((persona, i) => (
          <span key={persona} className="inline-flex items-center gap-2 text-aui-sm">
            <Mascot
              persona={persona}
              state={states[(i % 6) + 1]?.[0] ?? "idle"}
              size={32}
              color={looks[persona][1]}
            />
            {looks[persona][0]}
          </span>
        ))}
      </div>
      <MarkActs />
    </main>
  );
}

const root = document.getElementById("root");
if (root)
  createRoot(root).render(
    <StrictMode>
      <Gallery />
    </StrictMode>,
  );
