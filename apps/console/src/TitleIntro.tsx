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
 * It arrives at the centre of the page. Then a line is drawn under the mark,
 * from its middle out; it turns over and the name is on it. The card
 * settles, the line rises, and after that nothing moves. The way out or in
 * is at the foot from the first frame, below anywhere the cubes fly.
 *
 * Every rule is inside the no-preference query: with less motion the card is
 * its last frame, the mark still.
 */

/** When the act is over and the mark stands, in milliseconds. The reveal is timed from it. */
const REST = markIntroRest;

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
}
/* The card begins with the mark alone at the centre of the page. */
@keyframes splash-settle { from { translate: 0 var(--splash-lift); } }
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
