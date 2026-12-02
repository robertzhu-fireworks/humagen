import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import {
  deepestOverlap,
  drawn,
  HOME,
  type MarkActName,
  markActFrames,
  markActNames,
  markActStyles,
  markActs,
  type Pose,
  slotNames,
  slots,
} from "../../../packages/web/src/markActs.ts";

// The mark's acts as arithmetic: what the prototype that the motion was
// approved in checked of each act, held here for good. The acts as drawn are
// in mark-act.test.tsx.

/** Where a box's body is: what must not jump where a loop joins. */
const body = ["gx", "gy", "h", "sx", "sy"] as const;

test("there are six acts, and each lasts as long as it was approved at", () => {
  assert.deepEqual([...markActNames], ["blink", "chase", "leapfrog", "line", "spread", "story"]);
  const seconds = Object.fromEntries(markActNames.map((a) => [a, markActs[a].seconds]));
  assert.equal(seconds.blink, 6);
  assert.equal(seconds.chase, 4);
  assert.equal(seconds.line, 5.6);
  assert.equal(seconds.spread, 3.6);
  assert.ok(Math.abs((seconds.leapfrog ?? 0) - 10.8) < 1e-9, "leapfrog is twelve steps of 0.9s");
  assert.ok(Math.abs((seconds.story ?? 0) - 13.2) < 1e-9, "the whole act is its three parts");
});

test("every loop joins without a jump", () => {
  for (const act of markActNames) {
    const frames = markActFrames(act);
    const first = frames[0]?.poses ?? [];
    const last = frames.at(-1)?.poses ?? [];
    assert.equal(frames.at(-1)?.t, markActs[act].seconds, `${act} is sampled to its end`);
    for (const i of slots)
      for (const key of body) {
        const jump = Math.abs((first[i]?.[key] ?? NaN) - (last[i]?.[key] ?? NaN));
        assert.ok(jump < 0.02, `${act}: ${slotNames[i]} ${key} jumps ${jump} where the loop joins`);
      }
  }
});

test("every act starts on the mark, so the boxes at rest are its first frame", () => {
  for (const act of markActNames) {
    const first = markActFrames(act)[0]?.poses ?? [];
    for (const i of slots) {
      const rest: Record<(typeof body)[number], number> = {
        gx: HOME[i].x,
        gy: HOME[i].y,
        h: 0,
        sx: 1,
        sy: 1,
      };
      for (const key of body) {
        const off = Math.abs((first[i]?.[key] ?? NaN) - rest[key]);
        assert.ok(off < 0.02, `${act}: ${slotNames[i]} ${key} starts ${off} from the mark`);
      }
    }
  }
});

test("in no act do two boxes overlap as drawn", () => {
  for (const act of markActNames) {
    const { depth, at } = deepestOverlap(markActFrames(act));
    console.log(`${act}: deepest overlap ${depth.toFixed(2)} at ${at.toFixed(2)}s`);
    assert.ok(depth <= 0.05, `${act}: boxes overlap by ${depth.toFixed(2)} units at ${at}s`);
  }
});

test("an overlap would be caught", () => {
  const at = (gx: number, over: Partial<Pose> = {}): Pose => ({
    ...{ gx, gy: 9.5, h: 0, sx: 1, sy: 1, ex: 0, ey: 0, es: 1 },
    ...over,
  });
  // A box at rest is 9 wide and 11 tall, its side included, on its feet.
  assert.deepEqual(drawn(at(9.5)), { left: 5, top: 5, right: 14, bottom: 16 });
  // Two boxes 13 apart, as in the mark, are 4 apart as drawn.
  const apart = [at(9.5), at(22.5), at(9.5, { gy: 22.5 }), at(22.5, { gy: 22.5 })];
  assert.equal(deepestOverlap([{ t: 0, poses: apart }]).depth, 0);
  // Moved 6 toward its neighbour, one covers 2 of the other.
  const over = [at(15.5), ...apart.slice(1)];
  assert.deepEqual(deepestOverlap([{ t: 1.5, poses: over }]), { depth: 2, at: 1.5 });
  // A box off the floor is drawn that much higher.
  assert.equal(drawn(at(9.5, { h: 3 })).bottom, 13);
});

test("the whole act is chase, then line, then spread", () => {
  const { chase, line, spread, story } = markActs;
  const keys = [...body, "ex", "ey", "es"] as const;
  const same = (a: Pose, b: Pose, what: string) => {
    for (const key of keys) assert.ok(Math.abs(a[key] - b[key]) < 1e-6, `${what}: ${key}`);
  };
  for (const i of slots) {
    for (const t of [0, 1.3, 3.4])
      same(story.pose(i, t), chase.pose(i, t), `chase at ${t}s, ${slotNames[i]}`);
    for (const t of [0.1, 0.9, 2.2, 5.5])
      same(story.pose(i, chase.seconds + t), line.pose(i, t), `line at ${t}s, ${slotNames[i]}`);
    for (const t of [0.25, 1.4, 3.1])
      same(
        story.pose(i, chase.seconds + line.seconds + t),
        spread.pose(i, t),
        `spread at ${t}s, ${slotNames[i]}`,
      );
  }
});

/** The names of the @keyframes rules a stylesheet holds. */
const keyframes = (css: string) => [...css.matchAll(/@keyframes ([\w-]+)\{/g)].map((m) => m[1]);
const query = "@media (prefers-reduced-motion: no-preference) {";

test("an act's stylesheet sets no animation for someone who asked for less motion", () => {
  for (const act of markActNames) {
    const css = markActStyles(act);
    const start = css.indexOf(query);
    assert.ok(start >= 0, `${act} has the no-preference query`);
    // The query's block ends where the first @keyframes rule begins.
    const end = css.indexOf("@keyframes");
    assert.ok(end > start);
    const outside = css.slice(0, start) + css.slice(end).replace(/@keyframes [^\n]*/g, "");
    assert.doesNotMatch(outside, /animation/, `${act} sets an animation outside the query`);
    // Inside it: the box, the shadow and the eyes of each of the four boxes.
    const inside = css.slice(start, end);
    assert.equal((inside.match(/animation:/g) ?? []).length, 12, `${act} moves twelve parts`);
    assert.equal((inside.match(/linear infinite;/g) ?? []).length, 12, `${act} loops`);
  }
});

test("every act names its own keyframes", () => {
  const seen = new Map<string, MarkActName>();
  for (const act of markActNames) {
    const css = markActStyles(act);
    const names = keyframes(css);
    assert.equal(names.length, 12, `${act} has a rule for each part of each box`);
    for (const slot of slotNames)
      for (const part of ["box", "shadow", "eyes"]) {
        const name = `mark-act-${act}-${part}-${slot}`;
        assert.ok(names.includes(name), `${act} has no ${name}`);
        assert.ok(
          css.includes(
            `.mark-act-${act} .mark-act-${part}-${slot} { animation: ${name} calc(var(--mark-act-pace, 1) * ${Number(markActs[act].seconds.toFixed(2))}s) linear infinite; }`,
          ),
          `${act}: ${part} ${slot} does not play ${name} for the act's length`,
        );
      }
    for (const name of names) {
      assert.ok(name?.startsWith(`mark-act-${act}-`), `${act} holds ${name}`);
      assert.equal(seen.get(name ?? ""), undefined, `${name} is in two acts`);
      seen.set(name ?? "", act);
    }
    // Every animation it sets is one of its own rules.
    for (const m of css.matchAll(/animation: ([\w-]+) /g))
      assert.ok(names.includes(m[1]), `${act} plays ${m[1]}, which it does not hold`);
  }
});

test("each act's keyframes are the approved ones, and its stylesheet stays within its weight", () => {
  // Keyframes kept, as the prototype printed them. A change to an act's
  // motion changes its count: then the act is to be looked at again.
  const kept: Record<MarkActName, number> = {
    blink: 663,
    chase: 955,
    leapfrog: 1205,
    line: 489,
    spread: 631,
    story: 2024,
  };
  // The most a stylesheet may weigh, in bytes: a little over what it weighs.
  const budget: Record<MarkActName, number> = {
    blink: 30_000,
    chase: 50_000,
    leapfrog: 58_000,
    line: 26_000,
    spread: 34_000,
    story: 100_000,
  };
  for (const act of markActNames) {
    const css = markActStyles(act);
    console.log(`${act}: ${markActs[act].seconds.toFixed(1)}s, ${css.length} bytes`);
    assert.equal((css.match(/%\{/g) ?? []).length, kept[act], `${act} keeps other keyframes`);
    assert.ok(css.length < budget[act], `${act} weighs ${css.length}, over ${budget[act]}`);
    assert.equal(markActStyles(act), css, "an act's stylesheet is made once and kept");
  }
});

test("the colours are the theme's own: no agent colour and no accent", () => {
  for (const act of markActNames) {
    const css = markActStyles(act);
    assert.match(css, /--ink:var\(--mark-act-ink,var\(--aui-fg\)\)/);
    assert.match(css, /--ground:var\(--mark-act-ground,var\(--aui-bg\)\)/);
    assert.match(css, /\.mark-act-face\{fill:var\(--ink\)\}/);
    assert.match(css, /\.mark-act-eyes\{fill:var\(--ground\)\}/);
    assert.match(
      css,
      /\.mark-act-side\{fill:color-mix\(in oklab,var\(--ink\) \d+%,var\(--ground\)\)\}/,
    );
    assert.match(css, /--shade:rgb\(0 0 0\/\.\d+\)/);
    const named = [...css.matchAll(/var\((--[\w-]+)/g)].map((m) => m[1]);
    for (const name of named)
      assert.match(
        name ?? "",
        /^--(mark-act-|ink$|ground$|shade$|aui-fg$|aui-bg$)/,
        `${act} reads ${name}`,
      );
    assert.doesNotMatch(css, /accent|agent|#[0-9a-f]{6}|oklch\(/i);
  }
});

test("the acts are read only where one is drawn, not with everything else", () => {
  // @humagen/web's index is loaded with Home. The acts are their own entry
  // (@humagen/web/MarkAct), as MarkIntro is, so Home does not carry them.
  const index = readFileSync(
    new URL("../../../packages/web/src/index.ts", import.meta.url),
    "utf8",
  );
  assert.doesNotMatch(index, /MarkAct|markActs|MarkIntro/);
  const pkg = JSON.parse(
    readFileSync(new URL("../../../packages/web/package.json", import.meta.url), "utf8"),
  ) as { exports: Record<string, string> };
  assert.equal(pkg.exports["./MarkAct"], "./src/MarkAct.tsx");
});
