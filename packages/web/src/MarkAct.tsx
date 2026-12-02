import type { CSSProperties } from "react";
import { HOME, type MarkActName, markActStyles, markActs, SIDE, slotNames } from "./markActs.ts";

/*
 * The Humagen mark as four boxes with eyes, playing one act over and over:
 *
 *   blink     They stand still and blink, each in its own time.
 *   chase     They run round a ring after each other, each one larger than
 *             the one in front. Two laps, then home.
 *   leapfrog  One goes round the ring, round the outside of each neighbour
 *             in turn.
 *   line      They form a line, a wave goes along it, and they build the
 *             mark again.
 *   spread    They pull in tight, burst apart to four sizes, and come home.
 *   story     The whole act: chase, then line, then spread.
 *
 * Every act starts and ends on the mark. The motion is in markActs.ts.
 *
 * It is markup and a stylesheet, with no script, so a page of static HTML
 * can hold it. Anyone who asked for less motion sees the boxes at rest as
 * the mark, eyes open, and still.
 *
 * The colours are the system's own: the face in the theme's foreground, the
 * eyes in its background, the side a mix of the two, and a faint black
 * shadow. So the boxes are black on a light page and white on a dark one.
 * A host may set --mark-act-ink, --mark-act-ground and --mark-act-shade.
 *
 * --mark-act-size is the size of the mark itself (6rem when unset). The
 * drawing is wider than the mark, since the boxes leave it: 1.75 marks, or
 * 2 for leapfrog. --mark-act-pace stretches the loop (2 is half speed).
 *
 * An act loops for as long as it is on the page, so it does not belong
 * where something waits on a person.
 */

export type { MarkActName } from "./markActs.ts";
export { markActNames } from "./markActs.ts";

/** The mark as boxes, playing one act. With no label it is hidden from a screen reader. */
export function MarkAct({
  act,
  label,
  className,
  style,
}: {
  act: MarkActName;
  /** What the picture is, for someone who cannot see it. */
  label?: string;
  className?: string;
  style?: CSSProperties;
}) {
  const { view, order } = markActs[act];
  const name = `mark-act mark-act-${act}`;
  return (
    <svg
      className={className ? `${name} ${className}` : name}
      style={style}
      viewBox={view.join(" ")}
      role={label ? "img" : undefined}
      aria-label={label}
      aria-hidden={label ? undefined : true}
    >
      <style>{markActStyles(act)}</style>
      {order.map((i) => (
        <ellipse
          key={slotNames[i]}
          className={`mark-act-shadow mark-act-shadow-${slotNames[i]}`}
          cx={HOME[i].x}
          cy={HOME[i].y + 4.5 + SIDE + 0.3}
          rx="4.5"
          ry="1.25"
        />
      ))}
      {order.map((i) => {
        const x = HOME[i].x - 4.5;
        const y = HOME[i].y - 4.5;
        return (
          <g key={slotNames[i]} className={`mark-act-box mark-act-box-${slotNames[i]}`}>
            <rect className="mark-act-side" x={x} y={y + SIDE} width="9" height="9" rx="2.5" />
            <rect className="mark-act-face" x={x} y={y} width="9" height="9" rx="2.5" />
            <g className={`mark-act-eyes mark-act-eyes-${slotNames[i]}`}>
              <rect x={x + 2.35} y={y + 3} width="1.3" height="2" rx="0.65" />
              <rect x={x + 5.35} y={y + 3} width="1.3" height="2" rx="0.65" />
            </g>
          </g>
        );
      })}
    </svg>
  );
}
