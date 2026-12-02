import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";
import {
  AgentInitials,
  AgentOrb,
  configureEntryAgent,
  entryAgent,
  glanceOffset,
  HUMAGEN_MARK_IDLE_MS,
  HumagenMark,
  markMotionOf,
  type OrbState,
} from "@humagen/web";
import { cleanup, render } from "@testing-library/react";
import { brandCopy, servedBranding, setEntryAgent } from "./branding.ts";
import { AgentMark, setAgentHues } from "./ui.tsx";

afterEach(() => {
  cleanup();
  configureEntryAgent();
  setEntryAgent("", "");
});

const STATES: OrbState[] = [
  "idle",
  "thinking",
  "searching",
  "calling",
  "delegating",
  "composing",
  "waiting",
  "done",
  "error",
  "stopped",
];
const markOf = (el: ParentNode) => el.querySelector("svg.hm-mark");
const motionOf = (el: ParentNode) => markOf(el)?.getAttribute("data-motion") ?? null;

const phaseOf = (el: ParentNode) =>
  (markOf(el) as SVGElement | null)?.style.getPropertyValue("--hm-mark-phase") ?? "";

test("each state has one motion: thinking grades, work hops, idle hops now and then, the rest hold still", () => {
  const want: Record<OrbState, string | undefined> = {
    idle: "idle",
    thinking: "thinking",
    searching: "working",
    calling: "working",
    delegating: "working",
    composing: "working",
    waiting: undefined,
    done: undefined,
    error: undefined,
    stopped: undefined,
  };
  for (const state of STATES) assert.equal(markMotionOf(state), want[state], state);
});

test("the mark is the logo as drawn, and only a motion marks its squares to move", () => {
  const still = render(<HumagenMark size={26} />);
  const svg = markOf(still.container);
  assert.equal(svg?.getAttribute("viewBox"), "0 0 32 32");
  assert.equal(svg?.hasAttribute("data-motion"), false, "a still mark has no motion");
  const squares = [...(svg?.querySelectorAll("rect") ?? [])].map((r) =>
    ["class", "x", "y", "width", "height", "rx"].map((a) => r.getAttribute(a)).join(" "),
  );
  assert.deepEqual(squares, [
    "tl 5 5 9 9 2.5",
    "tr 18 5 9 9 2.5",
    "bl 5 18 9 9 2.5",
    "br 18 18 9 9 2.5",
  ]);
  still.unmount();

  const thinking = render(<HumagenMark size={28} motion="thinking" />);
  assert.equal(motionOf(thinking.container), "thinking");
  assert.equal(markOf(thinking.container)?.hasAttribute("data-small"), false);
  assert.equal(thinking.container.querySelectorAll("rect").length, 4);
  thinking.unmount();

  // At 24px and under, thinking moves in the narrower range.
  for (const size of [12, 24]) {
    const small = render(<HumagenMark size={size} motion="thinking" />);
    assert.equal(markOf(small.container)?.hasAttribute("data-small"), true, `${size}px`);
    small.unmount();
  }
  const hop = render(<HumagenMark size={12} motion="working" />);
  assert.equal(motionOf(hop.container), "working");
  assert.equal(markOf(hop.container)?.hasAttribute("data-small"), false);
});

test("an idle mark hops now and then, each agent's at its own moment, and never while it waits or has ended", () => {
  // The phase is the place in the loop the mark starts at, from the agent's name.
  const idle = render(<HumagenMark size={28} motion="idle" phase={0.25} />);
  assert.equal(motionOf(idle.container), "idle");
  assert.equal(phaseOf(idle.container), "0.250");
  idle.unmount();
  // Only an idle mark carries one.
  const busy = render(<HumagenMark size={28} motion="working" phase={0.25} />);
  assert.equal(phaseOf(busy.container), "");
  busy.unmount();

  // The activity mark and the entry agent's face take it from the agent, as a mascot's glance does.
  configureEntryAgent({ agent: "humagen", name: "Humagen" });
  const want = (name: string) => glanceOffset(name).toFixed(3);
  assert.notEqual(want("oncall"), want("billing"), "two agents do not hop in unison");
  for (const name of ["oncall", "billing"]) {
    const orb = render(<AgentOrb state="idle" size="xs" agent={name} />);
    assert.equal(motionOf(orb.container), "idle", name);
    assert.equal(phaseOf(orb.container), want(name), name);
    orb.unmount();
  }
  const face = render(<AgentInitials name="Humagen" state="idle" size={28} />);
  assert.equal(motionOf(face.container), "idle");
  assert.equal(phaseOf(face.container), want("humagen"), "the handle's, under any shown name");
  assert.ok(!face.container.querySelector("[data-live]"), "idle is not work");
  face.unmount();

  // Waiting on a person, and every outcome, has no motion at all, at any size.
  for (const state of ["waiting", "done", "error", "stopped"] as const)
    for (const size of [12, 28, 48]) {
      const orb = render(<AgentOrb state={state} size={size} agent="oncall" />);
      assert.equal(motionOf(orb.container), null, `${state} ${size}px`);
      orb.unmount();
      const still = render(<AgentInitials name="humagen" state={state} size={size} />);
      assert.equal(motionOf(still.container), null, `${state} ${size}px`);
      assert.equal(phaseOf(still.container), "", `${state} ${size}px`);
      still.unmount();
    }
});

test("where no mascot is drawn the activity mark is Humagen's, moving by state", () => {
  for (const state of STATES) {
    const { container, unmount } = render(<AgentOrb state={state} size="xs" />);
    const mark = container.querySelector(".aui-orb-mark");
    assert.ok(mark, state);
    assert.equal(motionOf(container), markMotionOf(state) ?? null, state);
    assert.equal(mark?.getAttribute("role"), "img");
    assert.ok(!container.querySelector(".aui-orb, .aui-orb-drawn, canvas"), `${state}: no orb`);
    unmount();
  }
  // Waiting on a person never animates.
  const waiting = render(<AgentOrb state="waiting" />);
  assert.equal(motionOf(waiting.container), null);
  assert.equal(
    waiting.container.querySelector(".aui-orb-mark")?.getAttribute("aria-label"),
    "Waiting for you",
  );
  waiting.unmount();
  // An outcome keeps its tone.
  const failed = render(<AgentOrb state="error" label="" />);
  const mark = failed.container.querySelector(".aui-orb-mark");
  assert.equal(mark?.getAttribute("data-tone"), "bad");
  assert.equal(mark?.getAttribute("aria-hidden"), "true");
  failed.unmount();
  const stopped = render(<AgentOrb state="stopped" />);
  assert.equal(
    stopped.container.querySelector(".aui-orb-mark")?.getAttribute("data-tone"),
    "muted",
  );
  stopped.unmount();
  // The other variants are not the mark.
  const ring = render(<AgentOrb state="thinking" variant="ring" />);
  assert.ok(ring.container.querySelector(".aui-orb[data-variant=ring]"));
  assert.ok(!markOf(ring.container));
});

test("a workspace with its own logo never shows Humagen's squares", () => {
  configureEntryAgent({ agent: "humagen", name: "Acme", logo: { src: "/acme.svg" } });
  for (const state of STATES) {
    const orb = render(<AgentOrb state={state} size="xs" />);
    assert.ok(!markOf(orb.container), `${state}: the orb is not Humagen's mark`);
    assert.ok(orb.container.querySelector(".aui-orb"), `${state}: the orb is drawn as before`);
    orb.unmount();
    const face = render(<AgentInitials name="humagen" state={state} size={28} />);
    assert.ok(!markOf(face.container), `${state}: the entry agent is not Humagen's mark`);
    const img = face.container.querySelector(".aui-entry-mark img");
    assert.equal(img?.getAttribute("src"), "/acme.svg", state);
    assert.ok(!face.container.querySelector(".aui-entry-mark[data-live]"), `${state}: still`);
    face.unmount();
  }
  // One logo per theme when the workspace gave a dark one.
  configureEntryAgent({
    agent: "humagen",
    name: "Acme",
    logo: { src: "/acme.svg", dark: "/acme-dark.svg" },
  });
  const both = render(<AgentInitials name="humagen" size={28} />);
  assert.deepEqual(
    [...both.container.querySelectorAll("img")].map((i) => i.getAttribute("src")),
    ["/acme.svg", "/acme-dark.svg"],
  );
});

test("the entry agent's face is Humagen's mark, moving as it thinks and works", () => {
  configureEntryAgent({ agent: "humagen", name: "Humagen" });
  for (const state of STATES) {
    const { container, unmount } = render(<AgentInitials name="humagen" state={state} size={28} />);
    assert.ok(container.querySelector(".aui-entry-mark"), state);
    assert.equal(motionOf(container), markMotionOf(state) ?? null, state);
    assert.ok(
      !container.querySelector(".aui-bot, .aui-initials, .aui-prop, .hm-mascot"),
      `${state}: no mascot, no initials, no prop`,
    );
    unmount();
  }
  // Drawn under the name people see, it is still the entry agent.
  for (const [name, lookOf] of [
    ["Humagen", undefined],
    ["Humagen", "humagen"],
  ] as const) {
    const shown = render(<AgentInitials name={name} lookOf={lookOf} state="thinking" />);
    assert.equal(motionOf(shown.container), "thinking");
    shown.unmount();
  }
});

test("an agent with a mascot of its own keeps it, and so does the entry agent that picked one", () => {
  configureEntryAgent({ agent: "humagen", name: "Humagen" });
  for (const name of ["lead", "billing", "humagen-writer"]) {
    const other = render(<AgentInitials name={name} state="thinking" size={28} />);
    assert.ok(!markOf(other.container), name);
    assert.ok(other.container.querySelector(".aui-bot, .aui-initials"), name);
    other.unmount();
  }
  const picked = render(
    <AgentInitials name="humagen" look={{ character: "detective" }} state="thinking" />,
  );
  assert.ok(!markOf(picked.container), "a picked character is drawn, not the mark");
  assert.ok(picked.container.querySelector(".aui-bot, .aui-initials"));
  picked.unmount();
  // A look with no character (a display name alone) is still the product's mark.
  const named = render(<AgentInitials name="humagen" look={{ label: "Desk" }} state="thinking" />);
  assert.equal(motionOf(named.container), "thinking");
});

test("with no entry agent named, no agent is drawn as the product's mark", () => {
  const { container } = render(<AgentInitials name="humagen" state="thinking" size={28} />);
  assert.ok(!markOf(container));
  assert.ok(container.querySelector(".aui-bot, .aui-initials"));
});

test("branding names the entry agent and the workspace's logo to every mark", () => {
  brandCopy({}, { ...servedBranding("Acme"), entry_agent: "front-desk" });
  assert.deepEqual(entryAgent(), { agent: "front-desk", name: "Acme", logo: undefined });
  brandCopy({}, { ...servedBranding("Acme"), logo: "/acme.svg", logo_dark: "/acme-dark.svg" });
  assert.deepEqual(entryAgent(), {
    agent: "humagen",
    name: "Acme",
    logo: { src: "/acme.svg", dark: "/acme-dark.svg" },
  });
  setEntryAgent("", "");
  assert.deepEqual(entryAgent(), { agent: "", name: "" });
});

test("an agent's mark: the entry agent is the product's mark at every size, others below 16px", () => {
  setAgentHues({ humagen: 255, oncall: 83 });
  setEntryAgent("humagen", "Humagen");
  for (const size of [12, 14, 16, 18, 28, 48]) {
    const { container, unmount } = render(
      <AgentMark name="humagen" size={size} state="thinking" />,
    );
    assert.equal(motionOf(container), "thinking", `${size}px`);
    assert.equal(
      markOf(container)?.hasAttribute("data-small"),
      size <= 24,
      `${size}px: the narrower range at 24px and under`,
    );
    unmount();
  }
  const small = render(<AgentMark name="oncall" size={12} state="calling" />);
  assert.equal(motionOf(small.container), "working");
  small.unmount();
  const bot = render(<AgentMark name="oncall" size={18} state="calling" />);
  assert.ok(!markOf(bot.container), "from 16px another agent is its bot");
});

test("the motion is written once, and reduced motion stops it in every state", () => {
  const css = readFileSync(
    new URL("../../../packages/render-web/src/theme.css", import.meta.url),
    "utf8",
  );
  for (const name of ["hm-mark-grade", "hm-mark-grade-small", "hm-mark-hop", "hm-mark-idle"])
    assert.equal(css.split(`@keyframes ${name} {`).length - 1, 1, name);
  assert.match(
    css,
    /@media \(prefers-reduced-motion: reduce\) \{\s*\.hm-mark rect \{\s*animation: none !important;/,
  );
  // Only a mark with a motion animates: a still mark matches no animation rule.
  for (const rule of css.match(/^\s*\.hm-mark[^{]*\{[^}]*animation(-name)?:[^}]*\}/gm) ?? []) {
    if (/animation: none/.test(rule)) continue;
    assert.match(rule, /\.hm-mark\[data-motion="(thinking|working|idle)"\]/, rule.trim());
  }
  // Idle is one loop: a hop in its first second, then rest, once in HUMAGEN_MARK_IDLE_MS.
  assert.equal(HUMAGEN_MARK_IDLE_MS, 7_000);
  assert.match(
    css,
    /\.hm-mark\[data-motion="idle"\] rect \{[^}]*animation: hm-mark-idle 7s linear infinite/,
  );
  assert.match(css, /--hm-mark-at: calc\(var\(--hm-mark-phase, 0\) \* -7s\)/);
  const idle = css.slice(
    css.indexOf("@keyframes hm-mark-idle {"),
    css.indexOf("@media", css.indexOf("@keyframes hm-mark-idle {")),
  );
  // It lands by 10.3% of 7 s (0.72 s), and the last square starts 0.39 s after the first.
  assert.match(idle, /10\.3%,\s*100% \{\s*transform: translateY\(0\) scale\(1, 1\);/);
  // Half the working hop's height.
  assert.match(idle, /translateY\(-1\.2px\)/);
  assert.match(css, /@keyframes hm-mark-hop \{[\s\S]*?translateY\(-2\.4px\)/);
  assert.match(css, /\.hm-mark\[data-motion="thinking"\] rect \{\s*animation: hm-mark-grade 1\.6s/);
  assert.match(css, /\.hm-mark\[data-motion="working"\] rect \{[^}]*animation: hm-mark-hop 1\.5s/);
});
