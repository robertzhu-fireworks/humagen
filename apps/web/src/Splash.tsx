import { defaultCopy } from "@humagen/components";
import { MarkIntro, markIntroRest } from "@humagen/web/MarkIntro";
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
 * Humagen's own mark arrives first, once, as a film title does (MarkIntro:
 * four cubes with eyes fly in, look at each other, go round, and land as the
 * mark). It arrives at the centre of the page.
 *
 * Then the name. A line is drawn under the mark, from its middle out. The
 * line is the name seen edge on: it turns over, and the name is on it. The
 * card settles, and after that nothing moves. A workspace with a logo of its
 * own shows that logo, still. So does anyone who asked for less motion.
 */

/** When the mark stands, in milliseconds. Everything here is timed from it. */
const REST = markIntroRest;

/*
 * The card's motion. It is here, not in the console's stylesheet, so it is
 * read only by someone who sees this page. Every rule is inside the
 * no-preference query: without it the page is its last frame.
 */
const motion = `
@media (prefers-reduced-motion: no-preference) {
  .splash-card { animation: splash-settle 1100ms cubic-bezier(0.65, 0, 0.35, 1) ${REST + 150}ms both; }
  .splash-rule {
    animation:
      splash-rule 520ms cubic-bezier(0.65, 0, 0.35, 1) ${REST + 200}ms both,
      splash-edge 620ms cubic-bezier(0.5, 0, 0.2, 1) ${REST + 780}ms forwards;
  }
  .splash-name { animation: splash-flip 620ms cubic-bezier(0.5, 0, 0.2, 1) ${REST + 780}ms both; }
  .splash-soon { animation: splash-rise 700ms cubic-bezier(0.22, 1, 0.36, 1) ${REST + 1500}ms both; }
  .splash-foot { animation: splash-rise 700ms cubic-bezier(0.22, 1, 0.36, 1) ${REST + 2000}ms both; }
}
@keyframes splash-settle { from { translate: 0 var(--splash-shift); } }
/* The line is drawn from its middle out. */
@keyframes splash-rule { from { opacity: 1; scale: 0 1; } to { opacity: 1; scale: 1 1; } }
/* It turns over about its own length, away from the viewer, and is edge on to nothing. */
@keyframes splash-edge {
  from { opacity: 1; transform: perspective(40rem) rotateX(0deg); }
  to { opacity: 0; transform: perspective(40rem) rotateX(90deg); }
}
/* The name turns up about the same line, from edge on to face on. */
@keyframes splash-flip {
  0% { opacity: 0; transform: perspective(40rem) rotateX(-90deg); }
  1% { opacity: 1; transform: perspective(40rem) rotateX(-89deg); }
  100% { opacity: 1; transform: perspective(40rem) rotateX(0deg); }
}
@keyframes splash-rise { from { opacity: 0; translate: 0 6px; } }
`;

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
    <main
      className="relative flex h-full flex-col items-center justify-center overflow-clip px-6 text-center"
      style={
        {
          // The mark is 6rem on a phone and grows with the page to 8.5rem.
          "--splash-mark": "clamp(6rem, 4rem + 6vw, 8.5rem)",
          "--splash-shift": "calc(var(--splash-mark) * 0.45 + 1.5rem)",
        } as CSSProperties
      }
    >
      {intro && <style>{motion}</style>}
      <div className={`${intro ? "splash-card" : ""} flex flex-col items-center`}>
        {intro ? (
          <MarkIntro className="[--mark-intro-size:var(--splash-mark)]" />
        ) : (
          <span className="grid size-[var(--splash-mark)] place-items-center">
            <BrandMark branding={branding} prominent />
          </span>
        )}
        <div className="relative mt-[calc(var(--splash-mark)*0.36)]">
          <h1
            className={`${intro ? "splash-name" : ""} text-[calc(var(--splash-mark)*0.54)] leading-none font-semibold tracking-tight text-aui-fg`}
          >
            {branding.name}
          </h1>
          {intro && (
            <span
              aria-hidden="true"
              className="splash-rule pointer-events-none absolute inset-x-0 top-1/2 -mt-px h-0.5 rounded-full bg-aui-fg opacity-0"
            />
          )}
        </div>
        <p
          className={`${intro ? "splash-soon" : ""} mt-6 text-aui-base leading-6 text-balance text-aui-muted`}
        >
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
