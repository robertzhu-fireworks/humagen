import assert from "node:assert/strict";
import { test } from "node:test";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { ActiveRuns } from "./ActiveRuns.tsx";
import type { Run } from "./adapter.ts";
import type { TraceNode } from "./api.ts";
import { stubEventSource, stubFetch } from "./dom.ts";

const at = "2026-12-04T10:00:00Z";

function node(run: string, agent: string, status: TraceNode["status"]): TraceNode {
  return {
    run,
    agent,
    status,
    started_at: at,
    ms: 0,
    tools: [],
    context: [],
    sources: [],
    approvals: [],
    children: [],
  };
}

const run: Run = {
  id: "parent",
  root: "parent",
  tenant: "test",
  agent: "lead",
  rev: 1,
  origin: "console",
  text: "Prepare the launch",
  depth: 0,
  thread: "s_launch",
  lease: 0,
  granted: 0,
  calls: 0,
  status: "running",
  created_at: at,
  updated_at: at,
};

test("the composer shows current calls and focuses a nested approval before working rows", async () => {
  const parent = node(run.id, run.agent, run.status);
  const scout = node("reading", "scout", "running");
  const forge = node("checking", "forge", "parked");
  const pulse = node("queued", "pulse", "accepted");
  const done = node("finished", "briefing", "completed");
  forge.approvals = [
    { id: "publish", tool: "publish-call", action: "Publish the brief", decision: "ask", at },
  ];
  parent.children = [scout, forge, pulse, done];
  parent.tools = parent.children.map((child) => ({
    id: child.run,
    name: "call_agent",
    input: { agent: child.agent, title: `Ask ${child.agent}` },
    at,
    withheld: false,
  }));
  const net = stubFetch({
    "GET /api/messages/s_launch%3Aparent/trace": () => ({
      message: "parent",
      nodes: [parent],
      hidden: 0,
      truncated: false,
    }),
  });
  const restoreEvents = stubEventSource();
  try {
    const view = render(
      <section data-docked="">
        <article data-turn-id="parent">
          <section data-call-run="checking">
            <fieldset data-run-question="publish-call">Approve the brief</fieldset>
          </section>
        </article>
        <ActiveRuns runs={[run]} />
      </section>,
    );
    const list = screen.getByRole("list", { name: "Active runs" });
    const approval = await within(list).findByRole("button", {
      name: /Forge Publish the brief Needs approval/i,
    });
    assert.equal(within(list).getAllByRole("button")[0], approval);
    assert.ok(within(list).getByRole("button", { name: /Scout Ask scout Working/i }));
    assert.ok(within(list).getByRole("button", { name: /Pulse Ask pulse Queued/i }));
    assert.equal(within(list).queryByRole("button", { name: /briefing/i }), null);
    fireEvent.click(approval);
    assert.equal(document.activeElement?.getAttribute("data-run-question"), "publish-call");

    view.rerender(<ActiveRuns runs={[{ ...run, status: "completed" }]} />);
    assert.equal(screen.queryByRole("list", { name: "Active runs" }), null);
  } finally {
    cleanup();
    restoreEvents();
    net.restore();
  }
});
