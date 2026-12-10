import { defaultCopy } from "@humagen/components";
import type { MarkStop } from "@humagen/web";
import { useCallback, useEffect, useRef, useState } from "react";
import type { Run } from "./adapter.ts";
import { api } from "./api.ts";
import { cause, isEnded } from "./ui.tsx";

/** A stop request never claims completion until the run ledger records it. */
export function useRunStop(run: Run, allowed: boolean): { run: Run; stop?: MarkStop } {
  const [record, setRecord] = useState<Run>();
  const [pending, setPending] = useState(false);
  const [problem, setProblem] = useState("");
  const active = useRef(true);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
      clearTimeout(timer.current);
    };
  }, []);
  const shown = record?.id === run.id && isEnded(record) ? record : run;
  const stop = async () => {
    setPending(true);
    setProblem("");
    let attempts = 0;
    const observe = async (latest: Run) => {
      if (!active.current) return;
      setRecord(latest);
      if (isEnded(latest)) {
        setPending(false);
        return;
      }
      if (++attempts >= 60) {
        setPending(false);
        setProblem(defaultCopy.conversation.stopDelayed);
        return;
      }
      timer.current = setTimeout(() => {
        api.run(run.id).then(observe).catch(failed);
      }, 1000);
    };
    const failed = (error: unknown) => {
      if (active.current) {
        setPending(false);
        setProblem(cause(error instanceof Error ? error.message : String(error)));
      }
    };
    try {
      await observe(await api.stopRun(run.id));
    } catch (error) {
      failed(error);
    }
  };
  return {
    run: shown,
    // Stopped from the agent's mark, which shows stopping until the ledger records the end.
    stop:
      allowed && !isEnded(shown)
        ? { onStop: stop, pending, problem: problem || undefined }
        : undefined,
  };
}

/** Where one stop asked from a list stands: asked and not yet ended, or ended. */
export type RowStop = "pending" | "stopped";

/**
 * Stop for runs a list names by id, such as Active runs. Each is asked to
 * stop (`POST /api/runs/{id}/stop`) and reads Stopping until the run ledger
 * records its end, read again each second for a minute, as useRunStop does
 * for an answer's own run. A stop that fails or does not take says so once.
 */
export function useRunStops(): {
  stop: (id: string) => void;
  state: (id: string) => RowStop | undefined;
  problem: string;
} {
  const [marks, setMarks] = useState<Record<string, RowStop>>({});
  const [problem, setProblem] = useState("");
  const active = useRef(true);
  const timers = useRef(new Set<ReturnType<typeof setTimeout>>());
  useEffect(() => {
    active.current = true;
    const pending = timers.current;
    return () => {
      active.current = false;
      for (const t of pending) clearTimeout(t);
      pending.clear();
    };
  }, []);
  const mark = useCallback((id: string, to?: RowStop) => {
    if (!active.current) return;
    setMarks((all) => {
      const next = { ...all };
      if (to) next[id] = to;
      else delete next[id];
      return next;
    });
  }, []);
  const stop = useCallback(
    (id: string) => {
      mark(id, "pending");
      setProblem("");
      let attempts = 0;
      const failed = (error: unknown) => {
        mark(id);
        if (active.current)
          setProblem(
            defaultCopy.supervision.stopFailed(
              cause(error instanceof Error ? error.message : String(error)),
            ),
          );
      };
      const observe = (latest: Run) => {
        if (!active.current) return;
        if (isEnded(latest)) {
          mark(id, "stopped");
          return;
        }
        if (++attempts >= 60) {
          mark(id);
          setProblem(defaultCopy.supervision.stopDelayed);
          return;
        }
        const next = setTimeout(() => {
          timers.current.delete(next);
          api.run(id).then(observe).catch(failed);
        }, 1000);
        timers.current.add(next);
      };
      api.stopRun(id).then(observe).catch(failed);
    },
    [mark],
  );
  return { stop, state: (id) => marks[id], problem };
}

/**
 * Stop for sessions a list shows by row (Sessions, the sidebar). It asks a
 * session and its child sessions to stop (`POST /api/sessions/{id}/stop`).
 * A row reads Stopping until its own listing, which the run ledger decides,
 * has no live run (`live`), never before; a minute later, if it still has
 * one, the list says the stop has not taken yet. A refused request rejects,
 * for the caller to say why.
 */
export function useSessionStops(live: (id: string) => boolean): {
  stop: (id: string) => Promise<void>;
  stopping: (id: string) => boolean;
  problem: string;
} {
  const [asked, setAsked] = useState<ReadonlySet<string>>(() => new Set());
  const [problem, setProblem] = useState("");
  const active = useRef(true);
  const timers = useRef(new Map<string, ReturnType<typeof setTimeout>>());
  const isLive = useRef(live);
  isLive.current = live;
  useEffect(() => {
    active.current = true;
    const pending = timers.current;
    return () => {
      active.current = false;
      for (const t of pending.values()) clearTimeout(t);
      pending.clear();
    };
  }, []);
  const forget = useCallback((id: string) => {
    clearTimeout(timers.current.get(id));
    timers.current.delete(id);
    if (!active.current) return;
    setAsked((all) => {
      if (!all.has(id)) return all;
      const next = new Set(all);
      next.delete(id);
      return next;
    });
  }, []);
  // A row whose listing has nothing live has stopped, as the ledger says.
  const ended = [...asked].filter((id) => !live(id)).join("\n");
  useEffect(() => {
    if (ended) for (const id of ended.split("\n")) forget(id);
  }, [ended, forget]);
  const stop = useCallback(
    async (id: string) => {
      setProblem("");
      await api.stopSession(id);
      if (!active.current) return;
      setAsked((all) => new Set(all).add(id));
      clearTimeout(timers.current.get(id));
      timers.current.set(
        id,
        setTimeout(() => {
          timers.current.delete(id);
          if (!active.current) return;
          if (isLive.current(id)) setProblem(defaultCopy.supervision.stopDelayed);
          forget(id);
        }, 60_000),
      );
    },
    [forget],
  );
  return { stop, stopping: (id) => asked.has(id) && live(id), problem };
}
