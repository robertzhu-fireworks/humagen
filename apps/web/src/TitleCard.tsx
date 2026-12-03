import { defaultCopy } from "@humagen/components";
import { HumagenMark } from "@humagen/web/HumagenMark";
import { MarkIntro, markIntroRest } from "@humagen/web/MarkIntro";
import { type CSSProperties, type ReactNode, useEffect } from "react";
import type { Branding } from "./api.ts";
import { BrandMark } from "./BrandMark.tsx";
import { CARD_LIFT, CARD_MARK } from "./boot.ts";
import { syncThemeColor } from "./standalone.ts";
import { primary } from "./ui.tsx";

/** When the act is over and the mark stands, in milliseconds. The reveal is timed from it. */
const REST = markIntroRest;

/*
 * The friendly intro (#642), for a card a person arrives at signed out or
 * with no role: Humagen's mark arrives once, as a film title does (MarkIntro:
 * four cubes with eyes fly in, look at each other, go round clockwise, turn
 * so their blank faces land, and are the mark). It arrives at the centre of
 * the page, with nothing else on it. Then a line is drawn under the mark,
 * from its middle out; it turns over and the name is on it. The card
 * settles, and after that nothing moves. Every rule is inside the
 * no-preference query: with less motion the page is its last frame, the
 * mark still.
 */
export const introReveal = `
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
/* The card begins with the mark alone at the centre of the page. */
@keyframes splash-settle { from { translate: 0 var(--splash-lift); } }
@keyframes splash-rule { from { opacity: 1; scale: 0 1; } to { opacity: 1; scale: 1 1; } }
@keyframes splash-edge {
  from { opacity: 1; transform: perspective(40rem) rotateX(0deg); }
  to { opacity: 0; transform: perspective(40rem) rotateX(90deg); }
}
@keyframes splash-flip {
  0% { opacity: 0; transform: perspective(40rem) rotateX(-90deg); }
  1% { opacity: 1; transform: perspective(40rem) rotateX(-89deg); }
  100% { opacity: 1; transform: perspective(40rem) rotateX(0deg); }
}
@keyframes splash-rise { from { opacity: 0; translate: 0 6px; } }
`;

/*
 * The title card: every page Humagen shows in place of the console. The
 * person has no role yet (Splash), has signed out or could not sign in
 * (SignedOut), or the platform is not reachable. One layout for all of
 * them, so they read as one family: the mark, the name and one line stand
 * on the page's centre line, and what to do is at its foot.
 *
 * The mark stands still, where the first paint's mark landed (boot.ts): the
 * card continues from that frame. A card a person arrives at with no role
 * (Splash) or signed out (SignedOut) plays the friendly intro instead
 * (introReveal): the whole act once, then the name. A card waits on
 * a person, so nothing on it moves; Splash alone reveals its name once
 * (`reveal`, in its own file, so the shell carries none of it).
 *
 * A workspace with a logo of its own shows that logo, still, and never
 * Humagen's mark. Where its logo cannot be drawn (`markless`: signed out of
 * a workspace whose logo is behind sign-in, or the platform not reachable),
 * the place is kept empty.
 */
export function TitleCard({
  branding,
  line,
  markless = false,
  reveal,
  intro = false,
  children,
}: {
  branding: Branding;
  line: string;
  markless?: boolean;
  /** Play the friendly intro: the whole act, then the name (introReveal). */
  intro?: boolean;
  /** Splash's one reveal of its name: its stylesheet, and the parts take its classes. */
  reveal?: string;
  children: ReactNode;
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

  const own = Boolean(branding.logo);
  const moving = reveal !== undefined && !own && !markless;
  const acting = intro && moving;
  return (
    <main
      className="relative flex h-full flex-col items-center justify-center overflow-clip px-6 text-center"
      // The mark is 6rem on a phone and grows with the page to 8.5rem. The
      // line keeps room for two lines, so a longer one never moves the mark:
      // every card puts it where the first paint's mark stands (CARD_LIFT).
      style={{ "--splash-mark": CARD_MARK, "--splash-lift": CARD_LIFT } as CSSProperties}
    >
      {moving && <style>{reveal}</style>}
      <div className={`${acting ? "splash-card" : ""} flex flex-col items-center`}>
        <span className="grid size-[var(--splash-mark)] place-items-center [&>svg]:size-full">
          {markless ? null : own ? (
            <BrandMark branding={branding} fill />
          ) : acting ? (
            <MarkIntro className="[--mark-intro-size:var(--splash-mark)]" />
          ) : (
            <HumagenMark />
          )}
        </span>
        <div className="relative mt-[calc(var(--splash-mark)*0.36)]">
          <h1
            className={`${moving ? "splash-name" : ""} text-[calc(var(--splash-mark)*0.54)] leading-none font-semibold tracking-tight text-aui-fg`}
          >
            {branding.name}
          </h1>
          {moving && (
            <span
              aria-hidden="true"
              className="splash-rule pointer-events-none absolute inset-x-0 top-1/2 -mt-px h-0.5 rounded-full bg-aui-fg opacity-0"
            />
          )}
        </div>
        <p
          className={`${moving ? "splash-soon" : ""} mt-6 min-h-12 max-w-md text-aui-base leading-6 text-balance text-aui-muted`}
        >
          {line}
        </p>
      </div>
      <div
        className={`${moving ? "splash-foot" : ""} absolute inset-x-6 bottom-8 flex flex-wrap items-center justify-center gap-3 text-aui-sm text-aui-muted`}
      >
        {children}
      </div>
    </main>
  );
}

/**
 * The card once a person has signed out, or when a sign-in did not finish:
 * the name, the line that says which, and the way back in, still.
 */
export function SignedOut({
  branding,
  signIn,
  line,
  markless = false,
}: {
  branding: Branding;
  signIn: string;
  line?: string;
  markless?: boolean;
}) {
  const words = defaultCopy.splash;
  return (
    <TitleCard
      branding={branding}
      line={line ?? words.signedOut}
      markless={markless}
      intro
      reveal={introReveal}
    >
      <a className={primary} href={signIn}>
        {words.signIn}
      </a>
    </TitleCard>
  );
}
