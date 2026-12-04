import { MarkIntro, markIntroRest } from "@humagen/web/MarkIntro";
import type { ReactNode } from "react";
import type { Branding } from "./api.ts";
import { CardFrame } from "./TitleCard.tsx";

/*
 * The friendly intro, on a card a person arrives at with no role or signed
 * out (the owner's call on 2026-12-02, restoring #642). Humagen's mark
 * arrives once, as a film title does (MarkIntro): four cubes with eyes fly
 * in, look at each other, go round clockwise, turn so their blank faces
 * land, and are the mark as their shadows fade. No flare; black and white.
 * Once the cubes land, the mark lifts and the name arrives on four faint
 * panels. The panels fade after the name settles, and the line appears.
 * The way out or in is at the foot from the first frame.
 *
 * Every rule is inside the no-preference query: with less motion the card is
 * its last frame, the mark still.
 */

/** When the act is over and the mark stands, in milliseconds. The reveal is timed from it. */
const REST = markIntroRest;
const SETTLE_MS = 920;
const PANELS_MS = 1320;

export const introReveal = `
@media (prefers-reduced-motion: no-preference) {
  .splash-card { animation: splash-settle ${SETTLE_MS}ms cubic-bezier(0.42, 0, 0.22, 1) ${REST}ms both; }
  .splash-name-flight { animation: splash-arrive ${SETTLE_MS}ms cubic-bezier(0.42, 0, 0.22, 1) ${REST}ms both; }
  .splash-name { position: relative; animation: splash-lettering ${SETTLE_MS}ms ease-in-out ${REST}ms both; }
  .splash-name-panels { animation: splash-panels ${PANELS_MS}ms ease-in-out ${REST}ms both; }
  .splash-soon { animation: splash-rise 440ms cubic-bezier(0.22, 1, 0.36, 1) ${REST + PANELS_MS - 100}ms both; }
}
/* The card begins with the mark alone at the centre of the page. */
@keyframes splash-settle { from { translate: 0 var(--splash-lift); } }
@keyframes splash-arrive { from { translate: 0 -0.8rem; scale: 0.95; } }
@keyframes splash-lettering { 0%, 14% { opacity: 0; } 100% { opacity: 1; } }
@keyframes splash-panels {
  0%, 100% { opacity: 0; }
  42%, 70% { opacity: 0.12; }
}
@keyframes splash-rise { from { opacity: 0; translate: 0 6px; } }
`;

/** A title card that plays the friendly intro once, then stands still. */
export function IntroCard({
  branding,
  line,
  children,
}: {
  branding: Branding;
  line: string;
  children: ReactNode;
}) {
  return (
    <CardFrame
      branding={branding}
      line={line}
      reveal={introReveal}
      mark={<MarkIntro className="[--mark-intro-size:var(--splash-mark)]" />}
    >
      {children}
    </CardFrame>
  );
}
