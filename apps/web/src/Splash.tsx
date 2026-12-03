import { defaultCopy } from "@humagen/components";
import type { Branding, Me } from "./api.ts";
import { TitleCard } from "./TitleCard.tsx";
import { IntroCard } from "./TitleIntro.tsx";
import { button } from "./ui.tsx";

/*
 * What a person sees in place of the console when they are signed in and no
 * rule grants them a role: a title card (TitleCard.tsx). The mark, the
 * product's name and one line stand on the page's centre line, and the way
 * out is at its foot.
 *
 * Humagen's own mark arrives first, once, as a film title does: the friendly
 * intro (TitleIntro.tsx). Then the name and the line; the way out is at the
 * foot from the first frame. A workspace with a logo of its own shows that
 * logo, still. So does anyone who asked for less motion.
 */

export function Splash({
  me,
  branding,
  onSignOut,
}: {
  me: Me;
  branding: Branding;
  onSignOut: () => void;
}) {
  const words = defaultCopy.splash;
  const who = me.principal.name || me.principal.email || me.principal.subject;
  const out = (
    <>
      <span>{words.signedInAs(who)}</span>
      <button type="button" className={button} onClick={onSignOut}>
        {words.signOut}
      </button>
    </>
  );
  return branding.logo ? (
    <TitleCard branding={branding} line={words.soon}>
      {out}
    </TitleCard>
  ) : (
    <IntroCard branding={branding} line={words.soon}>
      {out}
    </IntroCard>
  );
}
