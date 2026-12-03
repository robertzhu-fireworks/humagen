/**
 * Slack's own check of a Block Kit payload: `blocks.validate`. It is public,
 * so it needs no token, only the network, and it is the one check that says
 * what Slack itself accepts (`pnpm validate:slack`, `pnpm sandbox validate`).
 *
 * Slack limits how often it may be called, and CI runners share their
 * addresses, so a busy run is told to slow down. A validator therefore:
 *
 * - asks once per distinct payload: tests render the same blocks many times;
 * - makes one call at a time, and after Slack says `ratelimited` (or HTTP
 *   429) makes none until the `Retry-After` it gave has passed;
 * - retries a rate limit or a 5xx with backoff until its deadline, and only
 *   then reports the payload as unchecked;
 * - gives up on a network error after a few tries, and then answers every
 *   later payload at once: Slack cannot be reached (offline, a blocked host).
 *
 * A payload Slack rejects is returned at once, with Slack's errors. A payload
 * Slack could not check by the deadline is reported separately.
 */

export interface Validation {
  ok: boolean;
  /** Slack's error code, or `unchecked: ...` when the deadline passed first. */
  error?: string;
  errors?: { message: string; pointer: string }[];
}

export interface ValidatorOptions {
  /** How long one payload may wait on rate limits and retries. Default 5 minutes. */
  deadlineMs?: number;
  fetch?: typeof globalThis.fetch;
  sleep?: (ms: number) => Promise<void>;
  now?: () => number;
}

export type Validator = (blocks: unknown[], view?: object) => Promise<Validation>;

const ENDPOINT = "https://slack.com/api/blocks.validate";
const NETWORK_TRIES = 3;

export function createValidator(options: ValidatorOptions = {}): Validator {
  const deadlineMs = options.deadlineMs ?? 5 * 60_000;
  const doFetch = options.fetch ?? ((...a: Parameters<typeof fetch>) => globalThis.fetch(...a));
  const sleep = options.sleep ?? ((ms: number) => new Promise<void>((r) => setTimeout(r, ms)));
  const now = options.now ?? Date.now;

  const seen = new Map<string, Promise<Validation>>();
  let queue: Promise<unknown> = Promise.resolve();
  // No call before this time: Slack's last Retry-After, shared by every call.
  let notBefore = 0;
  // Set once Slack could not be reached at all: why, for every later payload.
  let unreachable: string | undefined;

  async function ask(form: Record<string, string>): Promise<Validation> {
    const deadline = now() + deadlineMs;
    let last = "no answer";
    let networkErrors = 0;
    for (let attempt = 0; ; attempt++) {
      if (unreachable) return { ok: false, error: `unchecked: ${unreachable}` };
      const wait = notBefore - now();
      if (wait > 0) await sleep(Math.min(wait, Math.max(0, deadline - now())));
      const remaining = deadline - now();
      if (remaining <= 0) {
        return {
          ok: false,
          error: `unchecked: Slack did not answer within ${deadlineMs / 1000}s (${last})`,
        };
      }
      let retryAfter: number | undefined;
      try {
        const res = await doFetch(ENDPOINT, {
          method: "POST",
          body: new URLSearchParams(form),
          signal: AbortSignal.timeout(Math.ceil(remaining)),
        });
        const header = Number(res.headers.get("retry-after"));
        if (res.status === 429 || res.status >= 500) {
          last = `HTTP ${res.status}`;
          retryAfter = Number.isFinite(header) && header > 0 ? header : undefined;
        } else {
          const body = (await res.json()) as Validation;
          if (body.error !== "ratelimited") return body;
          last = "ratelimited";
          retryAfter = Number.isFinite(header) && header > 0 ? header : undefined;
        }
      } catch (err) {
        last = err instanceof Error ? err.message : String(err);
        if (++networkErrors >= NETWORK_TRIES) {
          unreachable = `cannot reach Slack (${last})`;
          continue;
        }
      }
      // Slack's own wait when it gave one, else 1s, 2s, 4s ... up to 30s.
      const backoff =
        retryAfter !== undefined ? retryAfter * 1000 : Math.min(1000 * 2 ** attempt, 30_000);
      notBefore = Math.max(notBefore, now() + backoff);
    }
  }

  return (blocks, view) => {
    const form: Record<string, string> = view
      ? { view: JSON.stringify(view) }
      : { blocks: JSON.stringify(blocks) };
    const key = JSON.stringify(form);
    let pending = seen.get(key);
    if (!pending) {
      pending = queue.then(() => ask(form));
      queue = pending.catch(() => undefined);
      seen.set(key, pending);
    }
    return pending;
  };
}

/** The process's validator: one queue and one rate limit for every caller. */
export const validateBlocks: Validator = createValidator();
