import { endedRunTurn } from "@humagen/adapter";
import type { Turn } from "@humagen/core";
import type { Run } from "./adapter.ts";
import { api } from "./api.ts";
import { EARLY_JOURNALS } from "./early.ts";
import { isEnded } from "./format.ts";
import { hueOf } from "./ui.tsx";

/**
 * The turns of ended runs already rebuilt from the journal, by run and when it
 * last changed. An ended run's journal does not change, so an answer shown
 * again, in this conversation or on coming back to it, is not read again.
 */
const rebuilt = new Map<string, Turn>();
const MOST_REBUILT = 300;
/** Rebuilds in flight, so an answer drawn while its journal is read waits on the same read. */
const reading = new Map<string, Promise<Turn | undefined>>();

const keyOf = (run: Pick<Run, "id" | "updated_at">) => `${run.id}:${run.updated_at}`;

/** An ended run's turn, if its journal was read already. */
export function rebuiltTurn(run: Run): Turn | undefined {
  return isEnded(run) ? rebuilt.get(keyOf(run)) : undefined;
}

/**
 * An ended run's turn, rebuilt from its journal once: its steps, and the
 * answers of the agents it called, each where it happened. Undefined when the
 * journal no longer holds the run whole, and the record stands instead.
 */
export function rebuildTurn(run: Run): Promise<Turn | undefined> {
  const key = keyOf(run);
  const kept = rebuilt.get(key);
  if (kept) return Promise.resolve(kept);
  const was = reading.get(key);
  if (was) return was;
  const read = endedRunTurn(run, api.runEvents, { hue: hueOf })
    .then((turn) => {
      if (turn) {
        rebuilt.set(key, turn);
        if (rebuilt.size > MOST_REBUILT) rebuilt.delete(rebuilt.keys().next().value ?? key);
      }
      return turn;
    })
    .finally(() => reading.delete(key));
  reading.set(key, read);
  return read;
}

/** How long a conversation's first screen waits on its last answers' journals, at most. */
export const JOURNAL_WAIT_MS = 2500;

/**
 * Rebuilds the last ended answers of a conversation, the ones its first
 * screen shows, and reads their traces, so they are drawn whole: what an
 * answer did, what the agents it called answered (CallThreads) and what it
 * cites (AnswerRefs) are in place when it appears rather than pushed into it
 * after. Resolves when they are, or after `wait` at most:
 * an answer whose journal is slower shows from its record, as before.
 */
export function rebuildLast(runs: readonly Run[], wait = JOURNAL_WAIT_MS): Promise<void> {
  const last = runs.filter(isEnded).slice(-EARLY_JOURNALS);
  if (!last.length) return Promise.resolve();
  let timer: ReturnType<typeof setTimeout> | undefined;
  return Promise.race([
    Promise.allSettled([
      ...last.map(rebuildTurn),
      // The traces are the conversation's own code's to read: Home does not load it.
      import("./responseSource.ts").then(({ readTrace }) =>
        Promise.allSettled(last.map((run) => readTrace(run))),
      ),
    ]).then(() => {}),
    new Promise<void>((done) => {
      timer = setTimeout(done, wait);
    }),
  ]).finally(() => clearTimeout(timer));
}
