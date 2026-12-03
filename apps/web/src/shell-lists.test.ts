import assert from "node:assert/strict";
import { test } from "node:test";
import { answeredAt } from "./format.ts";
import { parse } from "./route.ts";
import { shellLists } from "./shellLists.ts";

const lists = (path: string) => [...shellLists(parse(path, ""))].sort();

test("a session's page reads none of the workspace's lists: only what it shows", () => {
  assert.deepEqual(lists("/messages/s_abc"), []);
  assert.deepEqual(lists("/"), []);
  assert.deepEqual(lists("/sessions"), []);
});

test("each list is read on the pages that show it", () => {
  assert.deepEqual(lists("/agents"), ["analytics"]);
  assert.deepEqual(lists("/automations"), []); // Automations reads its own schedules on demand.
  assert.deepEqual(lists("/knowledge"), ["sources"]);
});

test("an answer is shown at the time it ended, not when the message it answers was sent", () => {
  const run = {
    created_at: "2026-12-02T12:02:45Z",
    updated_at: "2026-12-02T12:03:25Z",
  };
  assert.equal(answeredAt({ ...run, status: "completed" }), "2026-12-02T12:03:25Z");
  assert.equal(answeredAt({ ...run, status: "failed" }), "2026-12-02T12:03:25Z");
  // Still working, it has no answer yet: it shows when it started.
  assert.equal(answeredAt({ ...run, status: "running" }), "2026-12-02T12:02:45Z");
});
