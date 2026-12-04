import { useCallback, useEffect, useRef } from "react";
import type { MotionCue, playMotion } from "./motionTweens.ts";

let play: typeof playMotion | undefined;

function warm() {
  if (!play && window.matchMedia?.("(prefers-reduced-motion: no-preference)").matches)
    void import("./motionTweens.ts").then(
      (module) => {
        play = module.playMotion;
      },
      () => {},
    );
}

/** Read the motion engine only for views that use it. Actions never wait for it. */
export function useMotionCue(enabled = true) {
  const stop = useRef<() => void>(undefined);
  useEffect(() => {
    if (!enabled) return;
    warm();
    return () => stop.current?.();
  }, [enabled]);
  return useCallback(
    (cue: MotionCue, target?: HTMLElement | null) => {
      if (!enabled || !target) return;
      stop.current?.();
      if (!play) {
        warm();
        return;
      }
      const cancel = play(cue, target);
      stop.current = cancel;
      return cancel;
    },
    [enabled],
  );
}
