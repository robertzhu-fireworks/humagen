import assert from "node:assert/strict";
import { test } from "node:test";
import { api, call, forgetReads, opening, writtenBy } from "./api.ts";

function counting(): { asked: string[]; restore: () => void } {
  const real = globalThis.fetch;
  const asked: string[] = [];
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    asked.push(`${init?.method ?? "GET"} ${String(input)}`);
    return new Response(JSON.stringify({ providers: [], agents: [] }));
  }) as typeof fetch;
  forgetReads();
  return { asked, restore: () => (globalThis.fetch = real) };
}

test("views that open together read once", async () => {
  const net = counting();
  try {
    await Promise.all([api.voice(), api.voice(), api.modelProviders(), api.modelProviders()]);
    // One that opens a moment later takes the read that just arrived.
    await api.voice();
    assert.deepEqual(net.asked, ["GET /api/voice", "GET /api/model-providers"]);
  } finally {
    net.restore();
  }
});

test("a view opening shares a read the console made, but a read for a change never shares", async () => {
  const net = counting();
  try {
    const first = call("GET", "/api/agents");
    const mounted = api.agents();
    const changed = call("GET", "/api/agents");
    await Promise.all([first, mounted, changed]);
    assert.deepEqual(net.asked, ["GET /api/agents", "GET /api/agents"]);
  } finally {
    net.restore();
  }
});

test("a write forgets what was read of what it wrote to, and nothing else", async () => {
  const net = counting();
  try {
    await opening("/api/voice");
    await opening("/api/agents");
    await call("PUT", "/api/voice", {});
    await opening("/api/voice");
    await opening("/api/agents");
    assert.deepEqual(net.asked, [
      "GET /api/voice",
      "GET /api/agents",
      "PUT /api/voice",
      "GET /api/voice",
    ]);
  } finally {
    net.restore();
  }
});

test("installing or removing a package and activating a setup change the agents", () => {
  assert.deepEqual(writtenBy("/api/store/packages/core/install"), ["/api/store", "/api/agents"]);
  assert.deepEqual(writtenBy("/api/store/packages/core?force=true"), ["/api/store", "/api/agents"]);
  assert.deepEqual(writtenBy("/api/agent-setups/lead/activate"), [
    "/api/agent-setups",
    "/api/agents",
  ]);
  assert.deepEqual(writtenBy("/api/agent-setups/lead/test"), ["/api/agent-setups"]);
  assert.deepEqual(writtenBy("/api/voice"), ["/api/voice"]);
});

test("a read begun while a write is in flight is not shared after it settles", async () => {
  const real = globalThis.fetch;
  const asked: string[] = [];
  let finish = () => {};
  globalThis.fetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const method = init?.method ?? "GET";
    asked.push(`${method} ${String(input)}`);
    if (method !== "GET") await new Promise<void>((done) => (finish = done));
    return new Response(JSON.stringify({ agents: [] }));
  }) as typeof fetch;
  forgetReads();
  try {
    const write = call("POST", "/api/store/packages/core/install");
    await api.agents();
    finish();
    await write;
    await api.agents();
    assert.deepEqual(asked, [
      "POST /api/store/packages/core/install",
      "GET /api/agents",
      "GET /api/agents",
    ]);
  } finally {
    globalThis.fetch = real;
  }
});
