import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { afterEach, test } from "node:test";
import {
  AgentInitials,
  AgentOrb,
  configureEntryAgent,
  entryAgent,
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

test("each state has one motion: thinking grades, work hops, and the rest hold still", () => {
  const want: Record<OrbState, string | undefined> = {
    idle: undefined,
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
  for (const name of ["hm-mark-grade", "hm-mark-grade-small", "hm-mark-hop"])
    assert.equal(css.split(`@keyframes ${name} {`).length - 1, 1, name);
  assert.match(
    css,
    /@media \(prefers-reduced-motion: reduce\) \{\s*\.hm-mark rect \{\s*animation: none !important;/,
  );
  // Only a mark with a motion animates: a still mark matches no animation rule.
  for (const rule of css.match(/^\s*\.hm-mark[^{]*\{[^}]*animation(-name)?:[^}]*\}/gm) ?? []) {
    if (/animation: none/.test(rule)) continue;
    assert.match(rule, /\.hm-mark\[data-motion="(thinking|working)"\]/, rule.trim());
  }
  assert.match(css, /\.hm-mark\[data-motion="thinking"\] rect \{\s*animation: hm-mark-grade 1\.6s/);
  assert.match(css, /\.hm-mark\[data-motion="working"\] rect \{[^}]*animation: hm-mark-hop 1\.5s/);
});
