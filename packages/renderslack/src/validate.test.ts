import { describe, expect, it } from "vitest";
import { createValidator } from "./validate";

/** A clock that only moves when the validator sleeps. */
function clock() {
  let t = 0;
  return {
    now: () => t,
    sleep: async (ms: number) => {
      t += ms;
    },
    get t() {
      return t;
    },
  };
}

function answer(body: object, status = 200, retryAfter?: number) {
  return new Response(JSON.stringify(body), {
    status,
    headers: retryAfter === undefined ? {} : { "retry-after": String(retryAfter) },
  });
}

describe("createValidator", () => {
  it("waits out Slack's Retry-After and asks again", async () => {
    const c = clock();
    const replies = [answer({ ok: false, error: "ratelimited" }, 200, 7), answer({ ok: true })];
    let calls = 0;
    const validate = createValidator({
      ...c,
      fetch: async () => {
        calls++;
        return replies.shift() as Response;
      },
    });
    expect(await validate([{ type: "divider" }])).toEqual({ ok: true });
    expect(calls).toBe(2);
    expect(c.t).toBe(7000);
  });

  it("retries HTTP 429, 5xx and network errors", async () => {
    const c = clock();
    const replies: (() => Response)[] = [
      () => answer({}, 429, 1),
      () => answer({}, 503),
      () => {
        throw new TypeError("fetch failed");
      },
      () => answer({ ok: true }),
    ];
    const validate = createValidator({
      ...c,
      fetch: async () => (replies.shift() as () => Response)(),
    });
    expect(await validate([])).toEqual({ ok: true });
  });

  it("returns Slack's rejection at once", async () => {
    const c = clock();
    const rejected = {
      ok: false,
      error: "invalid_blocks",
      errors: [{ message: "bad", pointer: "/0" }],
    };
    const validate = createValidator({ ...c, fetch: async () => answer(rejected) });
    expect(await validate([{ type: "nope" }])).toEqual(rejected);
    expect(c.t).toBe(0);
  });

  it("asks once per distinct payload", async () => {
    const c = clock();
    let calls = 0;
    const validate = createValidator({
      ...c,
      fetch: async () => {
        calls++;
        return answer({ ok: true });
      },
    });
    await Promise.all([validate([{ type: "divider" }]), validate([{ type: "divider" }])]);
    await validate([{ type: "divider" }], { type: "home", blocks: [] });
    expect(calls).toBe(2);
  });

  it("reports a payload as unchecked once its deadline passes", async () => {
    const c = clock();
    const validate = createValidator({
      ...c,
      deadlineMs: 60_000,
      fetch: async () => answer({ ok: false, error: "ratelimited" }, 200, 20),
    });
    const res = await validate([]);
    expect(res.ok).toBe(false);
    expect(res.error).toMatch(/^unchecked: .*ratelimited/);
    expect(c.t).toBe(60_000);
  });

  it("stops at its deadline when Slack asks for a longer wait", async () => {
    const c = clock();
    const fetch = async () => answer({}, 429, 120);
    const validate = createValidator({ ...c, deadlineMs: 1000, fetch });
    expect(await validate([])).toEqual({
      ok: false,
      error: "unchecked: Slack did not answer within 1s (HTTP 429)",
    });
    expect(c.t).toBe(1000);
  });

  it("holds every later call behind a rate limit", async () => {
    const c = clock();
    const at: number[] = [];
    const replies = [
      answer({ ok: false, error: "ratelimited" }, 200, 5),
      answer({ ok: true }),
      answer({ ok: true }),
    ];
    const validate = createValidator({
      ...c,
      fetch: async () => {
        at.push(c.t);
        return replies.shift() as Response;
      },
    });
    await Promise.all([validate([{ type: "divider" }]), validate([])]);
    expect(at).toEqual([0, 5000, 5000]);
  });

  it("gives up on an unreachable Slack and answers later payloads at once", async () => {
    const c = clock();
    let calls = 0;
    const validate = createValidator({
      ...c,
      fetch: async () => {
        calls++;
        throw new TypeError("fetch failed");
      },
    });
    const first = await validate([]);
    expect(first.error).toBe("unchecked: cannot reach Slack (fetch failed)");
    const second = await validate([{ type: "divider" }]);
    expect(second.error).toBe("unchecked: cannot reach Slack (fetch failed)");
    expect(calls).toBe(3);
  });
});
