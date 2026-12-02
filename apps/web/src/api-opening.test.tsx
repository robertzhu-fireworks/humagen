import assert from "node:assert/strict";
import { test } from "node:test";
import { api, call, forgetReads, opening } from "./api.ts";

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
