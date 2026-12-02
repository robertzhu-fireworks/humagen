import { defaultCopy } from "@humagen/components";
import { HumagenMark } from "@humagen/web/HumagenMark";
import { type CSSProperties, useEffect } from "react";
import type { Branding, Me } from "./api.ts";
import { BrandMark } from "./BrandMark.tsx";
import { syncThemeColor } from "./standalone.ts";
import { button } from "./ui.tsx";

/*
 * What a person sees in place of the console when they are signed in and no
 * rule grants them a role: a title card. The mark, the product's name and one
 * line stand on the page's centre line, and the way out is at its foot.
 *
 * Humagen's own mark arrives first, once, as a film title does. Its four
 * squares are cubes with eyes, four small people:
 *
 *   1. They fly in from behind the viewer, turning, and hover in front of
 *      the page.
 *   2. They turn to look at each other, and blink.
 *   3. They go once round clockwise, further apart, still looking in.
 *   4. They come together and land on the page, face on, one after another.
 *   5. A flare of light crosses them. Behind it they are the flat mark.
 *
 * The name is then drawn up under the mark, the card settles, and after that
 * nothing moves. A workspace with a logo of its own shows that logo, still.
 * So does anyone who asked for less motion.
 */

/**
 * The mark's four squares on its 32 by 32 grid. ox and oy are a square's
 * centre from the mark's centre. Each cube comes from its own side of the
 * viewer (dx, dy, in hundredths of the shorter side of the page) and turns
 * that much on the way (rx, ry, rz, in degrees).
 */
const cubes = [
  { x: 5, y: 5, ox: -6.5, oy: -6.5, dx: -34, dy: -22, rx: 150, ry: -210, rz: -40 },
  { x: 18, y: 5, ox: 6.5, oy: -6.5, dx: 38, dy: -26, rx: -170, ry: 190, rz: 55 },
  { x: 5, y: 18, ox: -6.5, oy: 6.5, dx: -30, dy: 28, rx: 200, ry: 160, rz: 35 },
  { x: 18, y: 18, ox: 6.5, oy: 6.5, dx: 36, dy: 24, rx: -140, ry: -230, rz: -60 },
];

/** A cube is as deep as it is wide: this many sheets behind its face, close enough to read as one solid. */
const SHEETS = 16;
const DEPTH = 9;

/*
 * The act, in milliseconds. A cube's part is one function of time (pose), and
 * the keyframes are samples of it, so the cube, its turn, its eyes and its
 * shadow cannot drift apart.
 */
const FLY = 1300; // every cube has arrived and hovers
const LOOK = 1500; // they start to turn to each other
const SPIN = 2300; // the round starts
const ROUND = 1600; // and takes this long
const LAND = 3950; // the first cube starts down
const ACT = 5800; // the cubes' keyframes end here
const FLARE = 4900; // the flare starts across
const FLARE_FOR = 1400;
const HOVER = 0.85; // how far in front of the page they hover, in marks
const FAR = 6.3; // where they start: just behind the viewer, who is 6 marks away
const APART = 0.9; // how much further apart they go round

const clamp = (p: number) => (p < 0 ? 0 : p > 1 ? 1 : p);
const span = (t: number, from: number, to: number) => clamp((t - from) / (to - from));
const ease = (p: number) => (p < 0.5 ? 4 * p ** 3 : 1 - (-2 * p + 2) ** 3 / 2);
const out = (p: number) => 1 - (1 - p) ** 3;
const mix = (a: number, b: number, p: number) => a + (b - a) * p;
const n = (v: number) => Number(v.toFixed(2));

/** How far round the group has gone at a moment, in degrees. */
const turned = (t: number) => 360 * ease(span(t, SPIN, SPIN + ROUND));

/** Where one cube is at a moment, and how it is turned. */
function pose(c: (typeof cubes)[number], i: number, t: number) {
  const arrive = out(span(t, i * 120, i * 120 + FLY - 360));
  const angle = turned(t);
  const apart =
    APART * (ease(span(t, SPIN, SPIN + 500)) - ease(span(t, SPIN + ROUND - 500, SPIN + ROUND)));
  const down = span(t, LAND + i * 110, LAND + i * 110 + 420);
  // The cube's place on the page while the group turns, as a direction from the centre.
  const a = (angle * Math.PI) / 180;
  const ux = (c.ox * Math.cos(a) - c.oy * Math.sin(a)) / Math.hypot(c.ox, c.oy);
  const uy = (c.ox * Math.sin(a) + c.oy * Math.cos(a)) / Math.hypot(c.ox, c.oy);
  // Down to the page with a small press into it, then level.
  const height =
    down < 0.8 ? mix(HOVER, -0.04, ease(down / 0.8)) : mix(-0.04, 0, out((down - 0.8) / 0.2));
  const bob = 0.025 * Math.sin((t / 1000) * 2.4 + i) * arrive * (1 - clamp(down * 3));
  // How much it looks at the others: not on the way in, not once it is down.
  const looking = ease(span(t, LOOK, LOOK + 400)) * (1 - ease(clamp(down * 1.4)));
  // The flare comes from the left: once down, the eyes meet it and follow it.
  const meet = ease(span(t, FLARE - 150, FLARE + 250));
  const follow = span(t, FLARE + 250, FLARE + FLARE_FOR * 0.66);
  return {
    far: 1 - arrive,
    z: mix(FAR, height + bob, arrive),
    apart,
    angle,
    // Tumbling on the way in, then turned to the centre. A positive turn about
    // the upright axis faces right, and one about the level axis faces up.
    rx: c.rx * (1 - arrive) + 24 * uy * looking,
    ry: c.ry * (1 - arrive) - 28 * ux * looking,
    rz: c.rz * (1 - arrive),
    ex: -0.95 * ux * looking + meet * mix(-0.85, 0.85, ease(follow)),
    ey: -0.8 * uy * looking,
    lift: clamp((height + bob) / HOVER) * arrive,
    seen: arrive,
  };
}

/** One @keyframes rule from samples, keeping only the two ends of each hold. */
function track(name: string, frames: string[]) {
  const last = frames.length - 1;
  const body = frames
    .map((f, k) => [n((100 * k) / last), f] as const)
    .filter(([, f], k) => k === 0 || k === last || f !== frames[k - 1] || f !== frames[k + 1])
    .map(([pc, f]) => `${pc}%{${f}}`)
    .join("");
  return `@keyframes ${name}{${body}}`;
}

/** The cubes' keyframes: for each, where it is, its counter-turn, its own turn, its eyes and its shadow. */
function act() {
  const steps = Math.round((ACT / 1000) * 24);
  const times = Array.from({ length: steps + 1 }, (_, k) => (ACT * k) / steps);
  const rules = [
    track(
      "splash-orbit",
      times.map((t) => `transform:rotateZ(${n(turned(t))}deg)`),
    ),
  ];
  cubes.forEach((c, i) => {
    const poses = times.map((t) => pose(c, i, t));
    const place = (p: (typeof poses)[number]) =>
      `calc(${n(p.far * c.dx)}vmin + var(--u)*${n(p.apart * c.ox)}),calc(${n(p.far * c.dy)}vmin + var(--u)*${n(p.apart * c.oy)})`;
    rules.push(
      track(
        `splash-arm-${i}`,
        poses.map((p) => `transform:translate3d(${place(p)},calc(var(--splash-mark)*${n(p.z)}))`),
      ),
      track(
        `splash-upright-${i}`,
        poses.map((p) => `transform:rotateZ(${n(-p.angle)}deg)`),
      ),
      track(
        `splash-turn-${i}`,
        poses.map(
          (p) => `transform:rotateX(${n(p.rx)}deg) rotateY(${n(p.ry)}deg) rotateZ(${n(p.rz)}deg)`,
        ),
      ),
      track(
        `splash-eyes-${i}`,
        poses.map((p) => `translate:calc(var(--u)*${n(p.ex)}) calc(var(--u)*${n(p.ey)})`),
      ),
      // The shadow stays on the page under the cube: wide and faint while the
      // cube is high, close and firm when it is down.
      track(
        `splash-shadow-${i}`,
        poses.map(
          (p) =>
            `transform:translate3d(calc(var(--u)*${n(p.apart * c.ox)}),calc(var(--u)*${n(p.apart * c.oy + 0.8)}),calc(var(--u)*${-DEPTH})) rotateZ(${n(-p.angle)}deg) scale(${n(1 + 0.5 * p.lift)});opacity:${n(p.seen * (0.34 - 0.2 * p.lift))}`,
        ),
      ),
    );
  });
  return rules.join("\n");
}

// The flare crosses a path 4.2 marks long, and the mark is the part of it
// from 1.6 to 2.6. The cubes give way to the flat mark exactly while the
// flare's core is over the mark.
const CROSS_AT = FLARE + (FLARE_FOR * 1.6) / 4.2;
const CROSS_FOR = FLARE_FOR / 4.2;

/*
 * The intro's motion. It is here, not in the console's stylesheet, so it is
 * read only by someone who sees this page. Every rule is inside the
 * no-preference query: without it the page is its last frame.
 */
const motion = `
@media (prefers-reduced-motion: no-preference) {
  .splash-card { animation: splash-settle 1100ms cubic-bezier(0.65, 0, 0.35, 1) ${CROSS_AT}ms both; }
  .splash-solid {
    display: block;
    animation:
      splash-focus 1300ms cubic-bezier(0.33, 1, 0.68, 1) both,
      splash-leave ${CROSS_FOR}ms linear ${CROSS_AT}ms forwards;
  }
  .splash-orbit { animation: splash-orbit ${ACT}ms linear both; }
${cubes
  .map(
    (_, i) => `  .splash-arm-${i} { animation: splash-arm-${i} ${ACT}ms linear both; }
  .splash-upright-${i} { animation: splash-upright-${i} ${ACT}ms linear both; }
  .splash-turn-${i} { animation: splash-turn-${i} ${ACT}ms linear both; }
  .splash-shadow-${i} { animation: splash-shadow-${i} ${ACT}ms linear both; }
  .splash-eyes-${i} {
    animation:
      splash-eyes-${i} ${ACT}ms linear both,
      splash-blink 240ms ease-in-out ${LOOK + 420 + i * 70}ms,
      splash-blink 240ms ease-in-out ${LAND + 780 + i * 45}ms;
  }`,
  )
  .join("\n")}
  .splash-flat { clip-path: inset(-50% 100% -50% 0); animation: splash-arrive ${CROSS_FOR}ms linear ${CROSS_AT}ms forwards; }
  .splash-flare { animation: splash-flare ${FLARE_FOR}ms linear ${FLARE}ms both; }
  .splash-name { animation: splash-draw 1100ms cubic-bezier(0.22, 1, 0.36, 1) ${CROSS_AT + 80}ms both; }
  .splash-soon { animation: splash-rise 700ms cubic-bezier(0.22, 1, 0.36, 1) ${CROSS_AT + 950}ms both; }
  .splash-foot { animation: splash-rise 700ms cubic-bezier(0.22, 1, 0.36, 1) ${CROSS_AT + 1450}ms both; }
}
${act()}
@keyframes splash-blink { 50% { scale: 1 0.1; } }
@keyframes splash-focus { from { filter: blur(12px); } to { filter: blur(0); } }
@keyframes splash-leave {
  from { clip-path: inset(-100vmax -100vmax -100vmax 0); }
  to { clip-path: inset(-100vmax -100vmax -100vmax 100%); }
}
@keyframes splash-arrive { to { clip-path: inset(-50% 0 -50% 0); } }
@keyframes splash-flare {
  0% { left: -160%; opacity: 0; }
  14%, 86% { opacity: 1; }
  100% { left: 260%; opacity: 0; }
}
@keyframes splash-settle { from { translate: 0 var(--splash-shift); } }
@keyframes splash-draw {
  from { opacity: 0; letter-spacing: 0.42em; text-indent: 0.42em; filter: blur(10px); }
}
@keyframes splash-rise { from { opacity: 0; translate: 0 6px; } }
`;

/**
 * One sheet of a cube: its face in front, and the sheets of its depth behind
 * it. Each sheet is lighter at the top than at the foot, so the top of the
 * cube reads as lit and its underside as in shade.
 */
function sheet(k: number): CSSProperties {
  const tone = (pc: number) => `color-mix(in oklab, var(--aui-fg) ${pc}%, var(--aui-bg))`;
  return {
    transform: `translateZ(calc(var(--u) * ${n((-DEPTH * k) / (SHEETS - 1))}))`,
    background:
      k === 0
        ? "var(--aui-fg)"
        : `linear-gradient(180deg, ${tone(74 - k)}, ${tone(54 - k)} 45%, ${tone(34 - k)})`,
  };
}

const solid = "absolute inset-0 [transform-style:preserve-3d]";

/** The four cubes, placed over the mark's own squares so each lands exactly on one. */
function Cubes() {
  return (
    <div
      className="splash-solid absolute inset-0 hidden [--u:calc(var(--splash-mark)/32)]"
      aria-hidden="true"
    >
      <div className="absolute inset-0 [perspective:calc(var(--splash-mark)*6)]">
        <div className={`splash-orbit ${solid}`}>
          {cubes.map((c, i) => {
            const slot = {
              left: `calc(var(--u) * ${c.x})`,
              top: `calc(var(--u) * ${c.y})`,
            };
            return (
              <div key={`${c.x}-${c.y}`} className={solid}>
                <span
                  className={`splash-shadow-${i} absolute size-[calc(var(--u)*9)] rounded-[calc(var(--u)*2.5)] bg-black opacity-0 blur-[calc(var(--u)*1.1)]`}
                  style={slot}
                />
                <div
                  className={`splash-cube splash-arm-${i} absolute size-[calc(var(--u)*9)] [transform-style:preserve-3d]`}
                  style={slot}
                >
                  <div className={`splash-upright-${i} ${solid}`}>
                    <div className={`splash-turn-${i} ${solid}`}>
                      {Array.from({ length: SHEETS }, (_, k) => SHEETS - 1 - k).map((k) => (
                        <span
                          key={k}
                          className="absolute inset-0 rounded-[calc(var(--u)*2.5)]"
                          style={sheet(k)}
                        />
                      ))}
                      <span
                        className={`splash-eyes splash-eyes-${i} absolute inset-0 origin-[50%_44%] [transform:translateZ(0.5px)]`}
                      >
                        <i className="absolute top-[33.3%] left-[26.1%] h-[22.2%] w-[14.4%] rounded-full bg-aui-bg" />
                        <i className="absolute top-[33.3%] left-[59.4%] h-[22.2%] w-[14.4%] rounded-full bg-aui-bg" />
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

/** The flare: a bright core, a long thin streak through it, and a soft bloom round it. */
function Flare() {
  const glow = (pc: number) => `color-mix(in oklab, var(--aui-fg) ${pc}%, transparent)`;
  return (
    <span
      aria-hidden="true"
      className="splash-flare pointer-events-none absolute top-1/2 left-0 size-0 opacity-0"
    >
      <i
        className="absolute top-[calc(var(--splash-mark)*-0.7)] left-[calc(var(--splash-mark)*-0.7)] size-[calc(var(--splash-mark)*1.4)] rounded-full"
        style={{ background: `radial-gradient(closest-side, ${glow(26)}, transparent)` }}
      />
      <i
        className="absolute -top-px left-[calc(var(--splash-mark)*-2.4)] h-0.5 w-[calc(var(--splash-mark)*4.8)]"
        style={{
          background: `radial-gradient(closest-side, var(--aui-fg), ${glow(40)} 35%, transparent)`,
        }}
      />
      <i className="absolute top-[calc(var(--splash-mark)*-0.85)] -left-px h-[calc(var(--splash-mark)*1.7)] w-0.5 rounded-full bg-aui-fg shadow-[0_0_22px_2px_var(--aui-fg)]" />
    </span>
  );
}

export function Splash({
  me,
  branding,
  onSignOut,
}: {
  me: Me;
  branding: Branding;
  onSignOut: () => void;
}) {
  // The console sets the theme from a person's settings. Nobody here has
  // any to read, so the page follows the device.
  useEffect(() => {
    const root = document.documentElement;
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const apply = () => {
      root.dataset.theme = media.matches ? "dark" : "light";
      syncThemeColor(document, media.matches ? "dark" : "light");
    };
    apply();
    media.addEventListener("change", apply);
    return () => media.removeEventListener("change", apply);
  }, []);

  const words = defaultCopy.splash;
  const who = me.principal.name || me.principal.email || me.principal.subject;
  // Humagen's own mark has the intro. A workspace's logo is shown as it is.
  const intro = !branding.logo;
  return (
    // --splash-shift is half of what stands under the mark, so the card can
    // begin with the mark alone at the centre of the page.
    <main className="relative flex h-full flex-col items-center justify-center overflow-clip px-6 text-center [--splash-mark:6rem] [--splash-shift:calc(var(--splash-mark)*0.45+1.5rem)] sm:[--splash-mark:8.5rem]">
      {intro && <style>{motion}</style>}
      <div className={`${intro ? "splash-card" : ""} flex flex-col items-center`}>
        <div className="relative size-[var(--splash-mark)]">
          {intro && <Cubes />}
          {intro ? (
            <span className="splash-flat block size-full text-aui-fg [&>svg]:size-full">
              <HumagenMark />
            </span>
          ) : (
            <span className="grid size-full place-items-center">
              <BrandMark branding={branding} prominent />
            </span>
          )}
          {intro && <Flare />}
        </div>
        <h1
          className={`${intro ? "splash-name" : ""} mt-[calc(var(--splash-mark)*0.36)] text-[calc(var(--splash-mark)*0.54)] leading-none font-semibold tracking-tight text-aui-fg`}
        >
          {branding.name}
        </h1>
        <p className={`${intro ? "splash-soon" : ""} mt-6 text-aui-base leading-6 text-aui-muted`}>
          {words.soon}
        </p>
      </div>
      <div
        className={`${intro ? "splash-foot" : ""} absolute inset-x-6 bottom-8 flex flex-wrap items-center justify-center gap-3 text-aui-sm text-aui-muted`}
      >
        <span>{words.signedInAs(who)}</span>
        <button type="button" className={button} onClick={onSignOut}>
          {words.signOut}
        </button>
      </div>
    </main>
  );
}
