import { defaultCopy } from "@humagen/components";
import { HumagenMark } from "@humagen/web/HumagenMark";
import { type CSSProperties, type ReactNode, useEffect, useState } from "react";
import type { Branding } from "./api.ts";
import { BrandMark } from "./BrandMark.tsx";
import { CARD_LIFT, CARD_MARK } from "./boot.ts";
import { TitleIntro } from "./pages.ts";
import { syncThemeColor } from "./standalone.ts";
import { primary } from "./ui.tsx";

/*
 * The title card: every page Humagen shows in place of the console. The
 * person has no role yet (Splash), has signed out or could not sign in
 * (SignedOut), or the platform is not reachable. One layout for all of
 * them, so they read as one family: the mark, the name and one line stand
 * on the page's centre line, and what to do is at its foot.
 *
 * The mark stands still where the first paint's mark landed (boot.ts). The
 * no-role and signed-out cards play the friendly intro once (TitleIntro.tsx).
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
  children,
}: {
  branding: Branding;
  line: string;
  markless?: boolean;
  children: ReactNode;
}) {
  const mark = markless ? null : branding.logo ? (
    <BrandMark branding={branding} fill />
  ) : (
    <HumagenMark />
  );
  return (
    <CardFrame branding={branding} line={line} mark={mark}>
      {children}
    </CardFrame>
  );
}

/** The card's layout. With `reveal`, the intro's stylesheet, its parts move. */
export function CardFrame({
  branding,
  line,
  mark,
  reveal,
  children,
}: {
  branding: Branding;
  line: string;
  mark: ReactNode;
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

  const moving = reveal !== undefined;
  return (
    <main
      className="relative flex h-full flex-col items-center justify-center overflow-clip px-6 text-center"
      // The mark is 6rem on a phone and grows with the page to 8.5rem. The
      // line keeps room for two lines, so a longer one never moves the mark:
      // every card puts it where the first paint's mark stands (CARD_LIFT).
      style={{ "--splash-mark": CARD_MARK, "--splash-lift": CARD_LIFT } as CSSProperties}
    >
      {moving && <style>{reveal}</style>}
      <div className={`${moving ? "splash-card" : ""} flex flex-col items-center`}>
        <span className="grid size-[var(--splash-mark)] place-items-center [&>svg]:size-full">
          {mark}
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
      {/* What to do is there from the first frame, below anywhere the cubes fly. */}
      <div className="absolute inset-x-6 bottom-8 flex flex-wrap items-center justify-center gap-3 text-aui-sm text-aui-muted">
        {children}
      </div>
    </main>
  );
}

/**
 * The card once a person has signed out, or a sign-in did not finish, with
 * the way back in. Still for a logo, no mark, or intro code that cannot be read.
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
  const [still, setStill] = useState(false);
  const said = line ?? words.signedOut;
  const way = (
    <a className={primary} href={signIn}>
      {words.signIn}
    </a>
  );
  if (still || markless || branding.logo)
    return (
      <TitleCard branding={branding} line={said} markless={markless}>
        {way}
      </TitleCard>
    );
  return (
    <TitleIntro branding={branding} line={said} onUnavailable={() => setStill(true)}>
      {way}
    </TitleIntro>
  );
}
