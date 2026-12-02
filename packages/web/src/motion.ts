/*
 * The arithmetic of an animation that is written as a function of time and
 * sampled into keyframes: MarkIntro and the mark's acts (markActs.ts) share
 * it. Nothing here touches the page.
 */

/** A share of a move, held between 0 and 1. */
export const clamp = (p: number) => (p < 0 ? 0 : p > 1 ? 1 : p);

/** How far a moment is through the span from one time to another: 0 before it, 1 after. */
export const span = (t: number, from: number, to: number) => clamp((t - from) / (to - from));

/** Slow at both ends. */
export const ease = (p: number) => (p < 0.5 ? 4 * p ** 3 : 1 - (-2 * p + 2) ** 3 / 2);

/** Fast at the start, slow at the end. */
export const out = (p: number) => 1 - (1 - p) ** 3;

/** The value a share of the way from one to another. */
export const mix = (a: number, b: number, p: number) => a + (b - a) * p;

/** A number as a stylesheet carries it: two places unless told otherwise. */
export const n = (v: number, places = 2) => Number(v.toFixed(places));

/** One @keyframes rule from samples, keeping only the two ends of each hold. */
export function track(name: string, frames: string[]) {
  const last = frames.length - 1;
  const body = frames
    .map((f, k) => [n((100 * k) / last), f] as const)
    .filter(([, f], k) => k === 0 || k === last || f !== frames[k - 1] || f !== frames[k + 1])
    .map(([pc, f]) => `${pc}%{${f}}`)
    .join("");
  return `@keyframes ${name}{${body}}`;
}
