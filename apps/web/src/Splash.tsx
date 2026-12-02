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
 * squares are solid blocks with eyes that come from behind the viewer,
 * turning, and settle at the centre of the page as the picture comes into
 * focus. They blink, see the line coming, and watch it cross. A block
 * that has not left yet is behind the viewer, where nothing is drawn, so it
 * needs no fade: a fade would flatten it to a tile. A line of light then crosses them: behind it the blocks
 * are the flat mark. The name is drawn up under it, the card settles, and
 * after that nothing moves. A workspace with a logo of its own shows that
 * logo, still. So does anyone who asked for less motion.
 */

/**
 * The mark's four squares on its 32 by 32 grid. Each block comes from its own
 * side of the viewer (dx, dy, in hundredths of the shorter side of the page)
 * and turns that much on the way (rx, ry, rz, in degrees).
 */
const blocks = [
  { x: 5, y: 5, dx: -34, dy: -22, rx: 150, ry: -210, rz: -40 },
  { x: 18, y: 5, dx: 38, dy: -26, rx: -170, ry: 190, rz: 55 },
  { x: 5, y: 18, dx: -30, dy: 28, rx: 200, ry: 160, rz: 35 },
  { x: 18, y: 18, dx: 36, dy: 24, rx: -140, ry: -230, rz: -60 },
];

/** How many sheets a block is made of. They sit behind its face, close enough to read as one solid. */
const SHEETS = 12;

/*
 * The intro's motion. It is here, not in the console's stylesheet, so it is
 * read only by someone who sees this page. Every rule is inside the
 * no-preference query: without it the page is its last frame.
 *
 * Times, in milliseconds: the blocks arrive from 0 to 1950 and blink at 1800,
 * the line crosses from 2150 to 3050 while they watch it, the name is drawn from 2800 and the card settles with
 * it, the line under the name comes at 3700, and the foot at 4200.
 */
const motion = `
@media (prefers-reduced-motion: no-preference) {
  .splash-card { animation: splash-settle 1100ms cubic-bezier(0.65, 0, 0.35, 1) 2750ms both; }
  .splash-solid {
    display: block;
    animation:
      splash-focus 1500ms cubic-bezier(0.33, 1, 0.68, 1) both,
      splash-leave 900ms cubic-bezier(0.65, 0, 0.35, 1) 2150ms forwards;
  }
  .splash-rig { animation: splash-drift 3050ms cubic-bezier(0.33, 1, 0.68, 1) both; }
  .splash-block { animation: splash-fly 1500ms cubic-bezier(0.25, 0.8, 0.25, 1) calc(var(--i) * 150ms) both; }
  .splash-eyes {
    animation:
      splash-blink 240ms ease-in-out calc(var(--i) * 45ms + 1800ms),
      splash-look 1150ms cubic-bezier(0.65, 0, 0.35, 1) 2000ms both;
  }
  .splash-flat { clip-path: inset(-50% 100% -50% 0); animation: splash-arrive 900ms cubic-bezier(0.65, 0, 0.35, 1) 2150ms forwards; }
  .splash-line { animation: splash-cross 900ms cubic-bezier(0.65, 0, 0.35, 1) 2150ms both; }
  .splash-name { animation: splash-draw 1100ms cubic-bezier(0.22, 1, 0.36, 1) 2800ms both; }
  .splash-soon { animation: splash-rise 700ms cubic-bezier(0.22, 1, 0.36, 1) 3700ms both; }
  .splash-foot { animation: splash-rise 700ms cubic-bezier(0.22, 1, 0.36, 1) 4200ms both; }
}
@keyframes splash-fly {
  from {
    transform:
      translate3d(calc(var(--dx) * 1vmin), calc(var(--dy) * 1vmin), calc(var(--splash-mark) * 9.6))
      rotateX(calc(var(--rx) * 1deg)) rotateY(calc(var(--ry) * 1deg)) rotateZ(calc(var(--rz) * 1deg));
  }
  to { transform: translate3d(0, 0, 0) rotateX(0deg) rotateY(0deg) rotateZ(0deg); }
}
@keyframes splash-blink { 50% { scale: 1 0.1; } }
@keyframes splash-look {
  18% { translate: calc(var(--u) * -0.7) 0; }
  100% { translate: calc(var(--u) * 0.8) 0; }
}
@keyframes splash-drift {
  from { transform: rotateX(38deg) rotateY(-58deg); }
  to { transform: rotateX(20deg) rotateY(-30deg); }
}
@keyframes splash-focus { from { filter: blur(14px); } to { filter: blur(0); } }
@keyframes splash-leave {
  from { clip-path: inset(-100vmax -100vmax -100vmax 0); }
  to { clip-path: inset(-100vmax -100vmax -100vmax 100%); }
}
@keyframes splash-arrive { to { clip-path: inset(-50% 0 -50% 0); } }
@keyframes splash-cross {
  0% { left: 0; opacity: 0; }
  10%, 90% { opacity: 1; }
  100% { left: 100%; opacity: 0; }
}
@keyframes splash-settle { from { translate: 0 var(--splash-shift); } }
@keyframes splash-draw {
  from { opacity: 0; letter-spacing: 0.42em; text-indent: 0.42em; filter: blur(10px); }
}
@keyframes splash-rise { from { opacity: 0; translate: 0 6px; } }
`;

/** One sheet of a block: the face in front, and the sheets of its depth behind it, each a shade darker. */
function sheet(k: number): CSSProperties {
  return {
    transform: `translateZ(calc(var(--u) * ${(-0.6 * k).toFixed(2)}))`,
    background:
      k === 0
        ? "var(--aui-fg)"
        : `color-mix(in oklab, var(--aui-fg) ${66 - k * 3}%, var(--aui-bg))`,
  };
}

/** The four blocks, placed over the mark's own squares so each settles exactly on one. */
function Blocks() {
  return (
    <div
      className="splash-solid absolute inset-0 hidden [--u:calc(var(--splash-mark)/32)]"
      aria-hidden="true"
    >
      <div className="absolute inset-0 [perspective:calc(var(--splash-mark)*9)]">
        <div className="splash-rig absolute inset-0 [transform-style:preserve-3d]">
          {blocks.map((b, i) => (
            <div
              key={`${b.x}-${b.y}`}
              className="splash-block absolute size-[calc(var(--u)*9)] [transform-style:preserve-3d]"
              style={
                {
                  left: `calc(var(--u) * ${b.x})`,
                  top: `calc(var(--u) * ${b.y})`,
                  "--i": i,
                  "--dx": b.dx,
                  "--dy": b.dy,
                  "--rx": b.rx,
                  "--ry": b.ry,
                  "--rz": b.rz,
                } as CSSProperties
              }
            >
              {Array.from({ length: SHEETS }, (_, k) => SHEETS - 1 - k).map((k) => (
                <span
                  key={k}
                  className="absolute inset-0 rounded-[calc(var(--u)*2.5)]"
                  style={sheet(k)}
                />
              ))}
              <span
                className="splash-eyes absolute inset-0 origin-[50%_44%] [transform:translateZ(0.5px)]"
                style={{ "--i": i } as CSSProperties}
              >
                <i className="absolute top-[33.3%] left-[26.1%] h-[22.2%] w-[14.4%] rounded-full bg-aui-bg" />
                <i className="absolute top-[33.3%] left-[59.4%] h-[22.2%] w-[14.4%] rounded-full bg-aui-bg" />
              </span>
            </div>
          ))}
        </div>
      </div>
    </div>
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
          {intro && <Blocks />}
          {intro ? (
            <span className="splash-flat block size-full text-aui-fg [&>svg]:size-full">
              <HumagenMark />
            </span>
          ) : (
            <span className="grid size-full place-items-center">
              <BrandMark branding={branding} prominent />
            </span>
          )}
          {intro && (
            <span
              aria-hidden="true"
              className="splash-line pointer-events-none absolute -inset-y-[30%] left-0 w-px bg-aui-fg opacity-0 shadow-[0_0_18px_1px_var(--aui-fg)]"
            />
          )}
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
