import { defaultCopy } from "@humagen/components";
import { HumagenMark } from "@humagen/web/HumagenMark";
import { type CSSProperties, useEffect } from "react";
import type { Branding, Me } from "./api.ts";
import { BrandMark } from "./BrandMark.tsx";
import { syncThemeColor } from "./standalone.ts";
import { button } from "./ui.tsx";

/*
 * What a person sees in place of the console when they are signed in and no
 * rule grants them a role: the product's name, one line, and the way out.
 *
 * Humagen's own mark arrives first, once. Its four squares are boxes that fly
 * in from behind the viewer, land in their places and blink. A line then
 * crosses the page: behind it the boxes are the flat mark, and the name is
 * written. After that nothing moves. A workspace with a logo of its own shows
 * that logo, still. So does anyone who asked for less motion.
 */

/** The mark's four squares, on its 32 by 32 grid, and where each box flies in from. */
const boxes = [
  { x: 5, y: 5, dx: -180, dy: -130 },
  { x: 18, y: 5, dx: 190, dy: -140 },
  { x: 5, y: 18, dx: -200, dy: 150 },
  { x: 18, y: 18, dx: 180, dy: 160 },
];

/** How tall a box's side is, under its face. */
const SIDE = 2;

/*
 * The intro's motion. It is here, not in the console's stylesheet, so it is
 * read only by someone who sees this page. Every rule is inside the
 * no-preference query: without it the page is its last frame.
 */
const motion = `
@media (prefers-reduced-motion: no-preference) {
  .splash-boxes { display: flex; animation: splash-leave 800ms cubic-bezier(0.65, 0, 0.35, 1) 1900ms forwards; }
  .splash-flat { clip-path: inset(-50% 100% -50% 0); animation: splash-arrive 800ms cubic-bezier(0.65, 0, 0.35, 1) 1900ms forwards; }
  .splash-line { animation: splash-cross 800ms cubic-bezier(0.65, 0, 0.35, 1) 1900ms both; }
  .splash-after { animation: splash-rise var(--aui-dur-page) var(--aui-ease-arrive) 2750ms both; }
  .splash-box, .splash-eyes, .splash-shadow { transform-box: fill-box; }
  .splash-box {
    transform-origin: 50% 100%;
    animation:
      splash-fly 900ms var(--aui-ease-arrive) calc(var(--i) * 110ms) both,
      splash-land 260ms ease-out calc(var(--i) * 110ms + 880ms);
  }
  .splash-shadow { transform-origin: center; animation: splash-shade 300ms ease-out calc(var(--i) * 110ms + 700ms) both; }
  .splash-eyes { transform-origin: center; animation: splash-blink 240ms ease-in-out calc(var(--i) * 30ms + 1480ms); }
}
@keyframes splash-fly {
  0% { translate: calc(var(--dx) * 1px) calc(var(--dy) * 1px); scale: 12; opacity: 0; }
  12% { opacity: 1; }
  100% { translate: 0 0; scale: 1; opacity: 1; }
}
@keyframes splash-land { 0%, 100% { scale: 1 1; } 40% { scale: 1.12 0.84; } }
@keyframes splash-shade { from { opacity: 0; scale: 0.4; } to { opacity: 1; scale: 1; } }
@keyframes splash-blink { 0%, 100% { scale: 1 1; } 50% { scale: 1 0.1; } }
@keyframes splash-leave {
  from { clip-path: inset(-100vmax -100vmax -100vmax 0); }
  to { clip-path: inset(-100vmax -100vmax -100vmax 100%); }
}
@keyframes splash-arrive { to { clip-path: inset(-50% 0 -50% 0); } }
@keyframes splash-cross {
  0% { left: 0; opacity: 0; }
  8%, 92% { opacity: 1; }
  100% { left: 100%; opacity: 0; }
}
@keyframes splash-rise { from { opacity: 0; translate: 0 4px; } }
`;

const lockup = "flex items-center gap-[calc(var(--splash-mark)*0.3)]";
const nameClass =
  "text-[calc(var(--splash-mark)*0.72)] leading-none font-semibold tracking-tight text-aui-fg";

/** The boxes, drawn over the mark's own squares so each lands exactly on one. */
function Boxes() {
  return (
    <svg
      viewBox="0 0 32 32"
      className="size-[var(--splash-mark)] shrink-0 overflow-visible text-aui-fg"
      aria-hidden="true"
    >
      {boxes.map((b, i) => (
        <ellipse
          key={`shadow-${b.x}-${b.y}`}
          className="splash-shadow fill-black/15 dark:fill-black/60"
          style={{ "--i": i } as CSSProperties}
          cx={b.x + 4.5}
          cy={b.y + 9 + SIDE + 0.3}
          rx="4.5"
          ry="1.25"
        />
      ))}
      {boxes.map((b, i) => (
        <g
          key={`box-${b.x}-${b.y}`}
          className="splash-box"
          style={{ "--i": i, "--dx": b.dx, "--dy": b.dy } as CSSProperties}
        >
          <rect
            x={b.x}
            y={b.y + SIDE}
            width="9"
            height="9"
            rx="2.5"
            fill="color-mix(in oklab, var(--aui-fg) 68%, var(--aui-bg))"
          />
          <rect x={b.x} y={b.y} width="9" height="9" rx="2.5" fill="currentColor" />
          <g className="splash-eyes" style={{ "--i": i } as CSSProperties} fill="var(--aui-bg)">
            <rect x={b.x + 2.35} y={b.y + 3} width="1.3" height="2" rx="0.65" />
            <rect x={b.x + 5.35} y={b.y + 3} width="1.3" height="2" rx="0.65" />
          </g>
        </g>
      ))}
    </svg>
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
    <main className="flex h-full flex-col items-center justify-center gap-5 overflow-clip px-6 text-center [--splash-mark:3.5rem] sm:[--splash-mark:5.5rem]">
      {intro && <style>{motion}</style>}
      <div className="relative grid">
        {intro && (
          <div
            className={`${lockup} splash-boxes col-start-1 row-start-1 hidden`}
            aria-hidden="true"
          >
            <Boxes />
            <span className={`${nameClass} invisible`}>{branding.name}</span>
          </div>
        )}
        <div className={`${lockup} ${intro ? "splash-flat" : ""} col-start-1 row-start-1`}>
          {intro ? (
            <span className="size-[var(--splash-mark)] shrink-0 text-aui-fg [&>svg]:size-full">
              <HumagenMark />
            </span>
          ) : (
            <BrandMark branding={branding} prominent />
          )}
          <h1 className={nameClass}>{branding.name}</h1>
        </div>
        {intro && (
          <span
            aria-hidden="true"
            className="splash-line pointer-events-none absolute -inset-y-[20%] left-0 w-0.5 rounded-full bg-aui-fg opacity-0"
          />
        )}
      </div>
      <p className={`${intro ? "splash-after" : ""} text-aui-base text-aui-muted`}>{words.soon}</p>
      <div
        className={`${intro ? "splash-after" : ""} mt-6 flex flex-wrap items-center justify-center gap-3 text-aui-sm text-aui-muted`}
      >
        <span>{words.signedInAs(who)}</span>
        <button type="button" className={button} onClick={onSignOut}>
          {words.signOut}
        </button>
      </div>
    </main>
  );
}
