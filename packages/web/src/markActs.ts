import { clamp, ease, mix, n, out, span, track } from "./motion.ts";

/*
 * The Humagen mark as four boxes with eyes, and the acts they play.
 *
 * The mark is four 9-unit squares on a 32-unit grid. Each square is drawn as
 * a box: a face, a 2-unit side under it, two eyes, and a shadow on the floor.
 * An act is a function of time that says, for each box, where it stands on
 * the floor, how high it is off the floor, how it is squashed, and where its
 * eyes look. Each act is sampled into three @keyframes rules per box: the
 * box, its shadow and its eyes. They are samples of one function, so the
 * three cannot drift apart.
 *
 * Every act starts and ends on the mark, so it loops without a jump, and in
 * every act no two boxes overlap as drawn (mark-acts.test.ts holds both).
 *
 * This file is the arithmetic and the stylesheet, with no React, so a test
 * can read it. MarkAct.tsx draws it.
 */

export const markActNames = ["blink", "chase", "leapfrog", "line", "spread", "story"] as const;
export type MarkActName = (typeof markActNames)[number];

/** A box, by the square of the mark it is at rest: clockwise from top left. */
export type Slot = 0 | 1 | 2 | 3;
export const slots: readonly Slot[] = [0, 1, 2, 3];
export const slotNames = ["tl", "tr", "br", "bl"] as const;

/** The centre of each square of the mark. */
export const HOME = [
  { x: 9.5, y: 9.5 },
  { x: 22.5, y: 9.5 },
  { x: 22.5, y: 22.5 },
  { x: 9.5, y: 22.5 },
] as const;
const CENTER = { x: 16, y: 16 };
const FPS = 24;
/** The height of a box's side, under its face. */
export const SIDE = 2;

/**
 * One box at one moment: where it stands on the floor (gx, gy), its height
 * off the floor (h), its squash (sx, sy), where its eyes look (ex, ey) and
 * how open they are (es).
 */
export type Pose = {
  gx: number;
  gy: number;
  h: number;
  sx: number;
  sy: number;
  ex: number;
  ey: number;
  es: number;
};

/** A box at rest on its square, eyes open, but for what an act says of it. */
const pose = (i: Slot, over: Partial<Pose> = {}): Pose => ({
  gx: HOME[i].x,
  gy: HOME[i].y,
  h: 0,
  sx: 1,
  sy: 1,
  ex: 0,
  ey: 0,
  es: 1,
  ...over,
});

/** Ease out, a little past the end, then home. */
const back = (p: number) => {
  const c = 1.9;
  return 1 + (c + 1) * (p - 1) ** 3 + c * (p - 1) ** 2;
};

/** Up and down again over a move: 0 at both ends, 1 in the middle. */
const arc = (p: number) => Math.sin(Math.PI * clamp(p));

/** How open the eyes are: 1 open, 0.1 shut, for a blink at each time. */
function lids(t: number, times: number[]) {
  let best = 1;
  for (const at of times) {
    const d = Math.abs(t - at);
    if (d < 0.1) best = Math.min(best, 0.1 + 0.9 * (d / 0.1));
  }
  return best;
}

/** A box in the air is a little taller and narrower. */
const flight = (p: number) => {
  const a = arc(p);
  return { sx: 1 - 0.07 * a, sy: 1 + 0.11 * a };
};

/** A box that has just landed is wider and shorter for a moment. */
function landing(t: number, at: number, sx = 1, sy = 1) {
  const q = span(t, at, at + 0.24);
  if (q > 0 && q < 1) {
    const a = arc(q);
    return { sx: sx * (1 + 0.12 * a), sy: sy * (1 - 0.17 * a) };
  }
  return { sx, sy };
}

// --- Blink: the mark stands still. Each box blinks in its own time. -------

const BLINK_T = 6;
const BLINK_TIMES = [[0.8, 3.9], [0.95, 4.6], [2.2, 5.3, 5.56], [2.95]] as const;

function blink(i: Slot, t: number): Pose {
  const look =
    0.7 * (ease(span(t, 1.5, 1.75)) - ease(span(t, 2.35, 2.6))) -
    0.7 * (ease(span(t, 4.1, 4.35)) - ease(span(t, 4.95, 5.2)));
  const breath = 0.012 * Math.sin((2 * Math.PI * t) / 3 + i);
  return pose(i, { sy: 1 + breath, ex: look, es: lids(t, [...BLINK_TIMES[i]]) });
}

// --- Chase: they run round the ring, each one degree larger than the one
// in front of it. Two laps, then home. -----------------------------------

const CHASE_T = 4;
const GRADE = [0.74, 0.88, 1, 1.14] as const;

function chase(i: Slot, t: number): Pose {
  const p = span(t, 0.6, 3.4);
  const run = Math.min(1, arc(p) * 3.2); // how much they are running: 0 at rest
  const laps = p < 1 ? 2 * (0.15 * ease(p) + 0.85 * p) : 2;
  const a = ((-135 + 90 * i) * Math.PI) / 180 + 2 * Math.PI * laps;
  const r = 9.19 + 2.5 * run;
  const s = 1 + (GRADE[i] - 1) * run;
  const bob = 0.9 * run * Math.abs(Math.sin(Math.PI * laps * 8));
  const { sx, sy } = landing(t, 3.4, s, s);
  return pose(i, {
    gx: CENTER.x + r * Math.cos(a),
    gy: CENTER.y + r * Math.sin(a),
    h: bob,
    sx,
    sy: sy * (1 + 0.04 * bob),
    ex: -Math.sin(a) * 0.75 * run,
    ey: Math.cos(a) * 0.6 * run,
    es: lids(t, [0.2 + 0.07 * i, 3.75]),
  });
}

// --- Line and build: the top two hop down to the ends of a line. A wave
// goes along the line. Then the top two hop back up and the mark is built. --

const LINE_T = 5.6;
const LINE_X = [-1.5, 33.5, 21.5, 10.5] as const; // where each box stands in the line, by home
const LINE_Y = 22.5;
const LINE_ORDER = [0, 3, 2, 1] as const; // the boxes of the line, from the left

function line(i: Slot, t: number): Pose {
  const { x: hx, y: hy } = HOME[i];
  const top = i === 0 || i === 1;
  const order = LINE_ORDER.indexOf(i); // its place in the line, from the left
  let gx: number;
  let gy: number;
  let h = 0;
  let squash = { sx: 1, sy: 1 };
  if (top) {
    const d0 = 0.6 + 0.15 * i; // the left one goes first
    const u0 = 3 + 0.2 * i;
    const down = span(t, d0, d0 + 0.6);
    const up = span(t, u0, u0 + 0.62);
    if (t < d0 + 0.6) {
      gx = mix(hx, LINE_X[i], out(down));
      gy = mix(hy, LINE_Y, ease(down));
      h = 6 * arc(down);
      squash = flight(down);
    } else if (t < u0) {
      gx = LINE_X[i];
      gy = LINE_Y;
      squash = landing(t, d0 + 0.6);
    } else {
      gx = mix(LINE_X[i], hx, ease(up));
      gy = mix(LINE_Y, hy, out(up));
      h = 7 * arc(up);
      squash = up >= 1 ? landing(t, u0 + 0.62) : flight(up);
    }
  } else {
    const slide = ease(span(t, 0.6, 1)) - ease(span(t, 2.9, 3.25));
    gx = mix(hx, LINE_X[i], slide);
    gy = hy;
  }
  // The wave along the line.
  const w0 = 1.75 + 0.17 * order;
  const wave = span(t, w0, w0 + 0.42);
  if (wave > 0 && wave < 1 && t > 1.4 && t < 2.9) {
    h = 2.4 * arc(wave);
    squash = flight(wave);
  }
  const look = 0.7 * (ease(span(t, 1.4, 1.6)) - ease(span(t, 2.6, 2.8)));
  return pose(i, {
    gx,
    gy,
    h,
    ...squash,
    ex: look,
    es: lids(t, [0.25 + 0.05 * i, 2.5, 4.4 + 0.08 * i]),
  });
}

// --- Spread: they pull in tight, burst apart to four sizes, and come home. --

const SPREAD_T = 3.6;
const SPREAD_GRADE = [0.8, 0.93, 1.2, 1.06] as const;

function spread(i: Slot, t: number): Pose {
  const { x: hx, y: hy } = HOME[i];
  const ux = hx > 16 ? 1 : -1;
  const uy = hy > 16 ? 1 : -1;
  const tight = ease(span(t, 0.5, 0.95));
  const burst = out(span(t, 1.2, 1.62));
  const home = back(span(t, 2.3, 3));
  let ox: number;
  let oy: number;
  let h = 0;
  let squash: { sx: number; sy: number };
  if (t < 1.2) {
    ox = mix(6.5, 4.7, tight);
    oy = mix(6.5, 5.7, tight);
    const shiver = 0.03 * Math.sin(40 * t) * span(t, 0.95, 1.05) * (1 - span(t, 1.12, 1.2));
    squash = { sx: 1 - 0.03 * tight + shiver, sy: 1 - 0.1 * tight };
  } else if (t < 2.3) {
    ox = mix(4.7, 12, burst);
    oy = mix(5.7, 9.6, burst);
    const s = mix(1, SPREAD_GRADE[i], burst);
    h = 3 * arc(span(t, 1.2, 1.62));
    const f = flight(span(t, 1.2, 1.62));
    squash = landing(t, 1.62, s * f.sx, s * f.sy);
  } else {
    ox = mix(12, 6.5, home);
    oy = mix(9.6, 6.5, home);
    const s = mix(SPREAD_GRADE[i], 1, clamp(home));
    squash = landing(t, 3, s, s);
  }
  const looking = ease(span(t, 1.3, 1.6)) - ease(span(t, 2.2, 2.45));
  return pose(i, {
    gx: 16 + ux * ox,
    gy: 16 + uy * oy,
    h,
    ...squash,
    ex: ux * 0.7 * looking,
    ey: uy * 0.4 * looking,
    es: lids(t, [0.25, 2 + 0.06 * i, 3.3]),
  });
}

// --- Leapfrog: one box goes round the ring, round the outside of each
// neighbour in turn. The neighbour slides back into the slot it left.
// Three laps bring all home. -----------------------------------------------

const LEAP_STEP = 0.9;
const LEAP_T = LEAP_STEP * 12;

/** Which slot each box is in before a step, by home. */
function leapSlots(step: number): Slot[] {
  let at: Slot[] = [0, 1, 2, 3];
  for (let k = 0; k < step; k++) {
    const a = k % 4;
    const b = (k + 1) % 4;
    at = at.map((s) => (s === a ? b : s === b ? a : s) as Slot);
  }
  return at;
}

function leapfrog(i: Slot, t: number): Pose {
  const step = Math.min(11, Math.floor(t / LEAP_STEP));
  const at = leapSlots(step);
  const a = (step % 4) as Slot;
  const b = ((step + 1) % 4) as Slot;
  const p = span(t - step * LEAP_STEP, 0.12, 0.62);
  const { x: ax, y: ay } = HOME[a];
  const { x: bx, y: by } = HOME[b];
  const dx = (bx - ax) / 13;
  const dy = (by - ay) / 13;
  // The leaper goes round the outside of its neighbour, with a hop. Along
  // the bottom edge the outside is nearer the viewer, so it stays down.
  const ox = ((ax + bx) / 2 - CENTER.x) / 6.5;
  const oy = ((ay + by) / 2 - CENTER.y) / 6.5;
  if (at[i] === a) {
    // The one that leaps.
    const lift = oy > 0 ? 0 : 2.5;
    // Out first, then along, then in, so it is clear of the neighbour for
    // as long as the two pass each other.
    const k = 12 * ease(span(p, 0, 0.3)) * (1 - ease(span(p, 0.7, 1)));
    const e = ease(span(p, 0.15, 0.85));
    const f = flight(p);
    const squash =
      p >= 1
        ? landing(t, step * LEAP_STEP + 0.62)
        : { sx: mix(1, f.sx, lift / 2.5), sy: mix(1, f.sy, lift / 2.5) };
    return pose(i, {
      gx: mix(ax, bx, e) + ox * k,
      gy: mix(ay, by, e) + oy * k,
      h: lift * arc(p),
      ...squash,
      ex: dx * 0.7 * arc(p),
      ey: dy * 0.5 * arc(p),
      es: lids(t, [step * LEAP_STEP + 0.06]),
    });
  }
  if (at[i] === b) {
    // The one that makes room.
    const e = ease(span(p, 0.2, 0.8));
    return pose(i, {
      gx: mix(bx, ax, e),
      gy: mix(by, ay, e),
      sx: 1 + 0.04 * arc(p),
      sy: 1 - 0.1 * arc(p),
      ex: ox * 0.6 * arc(p),
      ey: oy * 0.5 * arc(p),
    });
  }
  const { x, y } = HOME[at[i] ?? i];
  return pose(i, { gx: x, gy: y, es: lids(t, [2.3 + i, 6.1 + i * 0.4]) });
}

// --- The whole act: chase, then line and build, then spread. --------------

const STORY_T = CHASE_T + LINE_T + SPREAD_T;

function story(i: Slot, t: number): Pose {
  if (t < CHASE_T) return chase(i, t);
  if (t < CHASE_T + LINE_T) return line(i, t - CHASE_T);
  return spread(i, t - CHASE_T - LINE_T);
}

/** What is drawn of the floor: x, y, width and height, in the mark's units. */
type View = readonly [number, number, number, number];
const NEAR: View = [-12, -8, 56, 48];
// Leapfrog goes round the outside of the mark, so it is seen from further off.
const FAR: View = [-16, -11.4, 64, 54.86];

// A box drawn later covers one drawn before it, so the bottom two come last.
const ROWS: readonly Slot[] = [0, 1, 3, 2];
// In Leapfrog one box, the top left one, does all the leaping. It is drawn
// last, so it passes in front of the others.
const RING: readonly Slot[] = [1, 2, 3, 0];

type Act = {
  /** How long one loop takes. */
  seconds: number;
  pose: (i: Slot, t: number) => Pose;
  view: View;
  /** The boxes from the first drawn to the last. */
  order: readonly Slot[];
};

export const markActs: Record<MarkActName, Act> = {
  blink: { seconds: BLINK_T, pose: blink, view: NEAR, order: ROWS },
  chase: { seconds: CHASE_T, pose: chase, view: NEAR, order: ROWS },
  leapfrog: { seconds: LEAP_T, pose: leapfrog, view: FAR, order: RING },
  line: { seconds: LINE_T, pose: line, view: NEAR, order: ROWS },
  spread: { seconds: SPREAD_T, pose: spread, view: NEAR, order: ROWS },
  story: { seconds: STORY_T, pose: story, view: NEAR, order: ROWS },
};

/** One sample of an act: the moment, and the four boxes at it. */
export type Frame = { t: number; poses: Pose[] };

/** An act sampled 24 times a second, from its first moment to its last. */
export function markActFrames(name: MarkActName): Frame[] {
  const { seconds, pose: at } = markActs[name];
  const steps = Math.round(seconds * FPS);
  return Array.from({ length: steps + 1 }, (_, k) => {
    const t = (seconds * k) / steps;
    return { t, poses: slots.map((i) => at(i, t)) };
  });
}

/** The box as drawn: left, top, right, bottom. */
export function drawn(p: Pose) {
  const bottom = p.gy - p.h + 4.5 + SIDE;
  return {
    left: p.gx - 4.5 * p.sx,
    top: bottom - (9 + SIDE) * p.sy,
    right: p.gx + 4.5 * p.sx,
    bottom,
  };
}

/** How deep any two boxes overlap as drawn, at the worst moment, and when that is. */
export function deepestOverlap(frames: Frame[]) {
  let depth = 0;
  let at = 0;
  for (const { t, poses } of frames) {
    const boxes = poses.map(drawn);
    boxes.forEach((one, a) => {
      for (const other of boxes.slice(a + 1)) {
        const d = Math.min(
          Math.min(one.right, other.right) - Math.max(one.left, other.left),
          Math.min(one.bottom, other.bottom) - Math.max(one.top, other.top),
        );
        if (d > depth) {
          depth = d;
          at = t;
        }
      }
    });
  }
  return { depth, at };
}

/** The act's keyframes: for each box, the box, its shadow and its eyes. */
function keyframes(name: MarkActName) {
  const frames = markActFrames(name);
  return slots.flatMap((i) => {
    const { x: hx, y: hy } = HOME[i];
    const poses = frames.map((f) => f.poses[i] ?? pose(i));
    // A box off the floor has a smaller, fainter shadow.
    const lift = (p: Pose) => Math.min(1, p.h / 8);
    return [
      track(
        `mark-act-${name}-box-${slotNames[i]}`,
        poses.map(
          (p) =>
            `translate:${n(p.gx - hx)}px ${n(p.gy - hy - p.h)}px;scale:${n(p.sx, 3)} ${n(p.sy, 3)}`,
        ),
      ),
      track(
        `mark-act-${name}-shadow-${slotNames[i]}`,
        poses.map(
          (p) =>
            `translate:${n(p.gx - hx)}px ${n(p.gy - hy)}px;scale:${n(p.sx * (1 - 0.35 * lift(p)), 3)};opacity:${n(1 - 0.55 * lift(p))}`,
        ),
      ),
      track(
        `mark-act-${name}-eyes-${slotNames[i]}`,
        poses.map((p) => `translate:${n(p.ex)}px ${n(p.ey)}px;scale:1 ${n(p.es)}`),
      ),
    ];
  });
}

const parts = ["box", "shadow", "eyes"] as const;

/*
 * The stylesheet of one act. How a box is drawn is said first, for everyone.
 * What moves is all inside the no-preference query: without it the boxes
 * rest as the mark, eyes open.
 *
 * The face is the theme's foreground and the eyes its background, so the
 * boxes are black on a light page and white on a dark one. The side is a mix
 * of the two, and the shadow a faint black, darker where the page is dark.
 */
function styles(name: MarkActName) {
  const { seconds, view } = markActs[name];
  return `
.mark-act{display:block;--ink:var(--mark-act-ink,var(--aui-fg));--ground:var(--mark-act-ground,var(--aui-bg));--shade:rgb(0 0 0/.16);height:auto}
@supports (color:light-dark(#000,#fff)){.mark-act{--shade:light-dark(rgb(0 0 0/.16),rgb(0 0 0/.55))}}
.mark-act-${name}{width:calc(var(--mark-act-size,6rem)*${n(view[2] / 32, 4)})}
.mark-act-box,.mark-act-shadow,.mark-act-eyes{transform-box:fill-box}
.mark-act-box{transform-origin:50% 100%}
.mark-act-shadow,.mark-act-eyes{transform-origin:center}
.mark-act-face{fill:var(--ink)}
.mark-act-side{fill:color-mix(in oklab,var(--ink) 70%,var(--ground))}
.mark-act-eyes{fill:var(--ground)}
.mark-act-shadow{fill:var(--mark-act-shade,var(--shade))}
@media (prefers-reduced-motion: no-preference) {
${slotNames
  .flatMap((slot) =>
    parts.map(
      (part) =>
        `  .mark-act-${name} .mark-act-${part}-${slot} { animation: mark-act-${name}-${part}-${slot} calc(var(--mark-act-pace, 1) * ${n(seconds)}s) linear infinite; }`,
    ),
  )
  .join("\n")}
}
${keyframes(name).join("\n")}
`;
}

const made = new Map<MarkActName, string>();

/**
 * The stylesheet of one act, made the first time that act is drawn and kept.
 * The whole act is about 13 seconds of keyframes, so no act's stylesheet is
 * made until it is asked for.
 */
export function markActStyles(name: MarkActName): string {
  let sheet = made.get(name);
  if (sheet === undefined) {
    sheet = styles(name);
    made.set(name, sheet);
  }
  return sheet;
}
