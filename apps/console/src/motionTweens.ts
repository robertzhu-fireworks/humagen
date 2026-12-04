import { gsap } from "gsap";

export type MotionCue = "filter" | "menu" | "agent";

/** Each cue belongs to one action. Never replay it when a media query changes. */
export function playMotion(cue: MotionCue, target?: HTMLElement | null, signal?: AbortSignal) {
  const preference = "(prefers-reduced-motion: no-preference)";
  if (!target?.isConnected || signal?.aborted || !window.matchMedia?.(preference).matches) return;
  const media = gsap.matchMedia(target);
  let played = false;
  media.add(preference, () => {
    if (played) return;
    played = true;

    if (cue === "filter") {
      gsap
        .timeline({ defaults: { ease: "power2.out" } })
        .to(target, { scale: 0.94, duration: 0.08 })
        .to(target, { scale: 1, duration: 0.16, clearProps: "transform" });
    } else if (cue === "menu") {
      const rows = Array.from(target.querySelectorAll("[data-pane-row]")).slice(0, 6);
      const timeline = gsap.timeline({ defaults: { ease: "power2.out" } });
      timeline.fromTo(
        target,
        { y: 6, scale: 0.98, opacity: 0.78 },
        { y: 0, scale: 1, opacity: 1, duration: 0.22, clearProps: "transform,opacity" },
      );
      if (rows.length)
        timeline.fromTo(
          rows,
          { y: 3, opacity: 0.84 },
          { y: 0, opacity: 1, duration: 0.14, stagger: 0.012, clearProps: "transform,opacity" },
          0.035,
        );
    } else {
      gsap.fromTo(
        target,
        { x: -4, opacity: 0.82 },
        {
          x: 0,
          opacity: 1,
          duration: 0.24,
          ease: "power2.out",
          clearProps: "transform,opacity",
        },
      );
    }
  });
  const stop = () => media.revert();
  signal?.addEventListener("abort", stop, { once: true });
  return stop;
}
