import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { Me, ThreadSummary } from "./api.ts";
import { stubFetch } from "./dom.ts";
import { unreadPrefs } from "./preferences.ts";
import { SessionsPage } from "./SessionsPage.tsx";
import { Sidebar } from "./Sidebar.tsx";
import type { AgentSessionSummary } from "./sessionCenter.ts";

// Supervising work from where it is listed (gap register, Supervision): what
// a session waits on, Stop on its row and on a selection, read from the
// listing the run ledger decides.

let net: ReturnType<typeof stubFetch> | undefined;
afterEach(() => {
  cleanup();
  net?.restore();
  net = undefined;
});

const now = new Date().toISOString();
function conversation(id: string, over: Partial<ThreadSummary> = {}): ThreadSummary {
  return {
    id,
    title: `Work ${id}`,
    named: true,
    origin: "api",
    project: "Personal",
    channel: "general",
    agents: ["reviewer"],
    people: ["ada"],
    visibility: "private",
    messages: 1,
    turns: 1,
    branches: 0,
    waiting_on_you: false,
    active: 0,
    waiting: 0,
    failed: 0,
    created_at: now,
    updated_at: now,
    ...over,
  };
}
function session(
  id: string,
  status: AgentSessionSummary["status"],
  over: Partial<ThreadSummary> = {},
): AgentSessionSummary {
  return {
    id,
    parent: "console:ada",
    agent: "reviewer",
    project: "Personal",
    title: `Work ${id}`,
    status,
    updated_at: now,
    // As the listing sends it: every count and waiting_on_you are present.
    conversation: conversation(id, over) as AgentSessionSummary["conversation"],
  };
}

const mine = session("s_mine", "waiting", {
  active: 1,
  waiting: 1,
  waiting_on_you: true,
  waiting_for: "plan.md",
  waiting_kind: "approval",
});
const theirs = session("s_theirs", "waiting", {
  active: 1,
  waiting: 1,
  waiting_on_you: false,
  waiting_for: "deploy",
  waiting_kind: "approval",
});
const going = session("s_going", "working", { active: 1 });
const done = session("s_done", "done");

const row = (name: string) => {
  const link = screen.getByRole("link", { name: new RegExp(`^${name}`) });
  const tr = link.closest("tr");
  assert.ok(tr, `${name} is a row`);
  return tr as HTMLElement;
};

test("Sessions says what waits on the reader, as a Needs you Pill with what for, and who else is waited on", async () => {
  net = stubFetch({
    "GET /api/sessions": () => ({ sessions: [mine, theirs, going, done], next: "" }),
  });
  render(<SessionsPage route={{ page: "sessions" }} go={() => {}} tick={0} />);
  await screen.findByRole("link", { name: /^Work s_mine/ });
  const needs = row("Work s_mine").querySelector('[data-status="needs-you"]');
  assert.ok(needs, "the row waiting on the reader says so");
  assert.equal(within(needs as HTMLElement).getByText("Needs you").textContent, "Needs you");
  assert.ok(within(needs as HTMLElement).getByText("approve plan.md"));
  const other = row("Work s_theirs").querySelector('[data-status="waiting"]');
  assert.equal(other?.textContent, "Waiting for approval: deploy");
  assert.equal(row("Work s_theirs").querySelector('[data-status="needs-you"]'), null);
  assert.match(row("Work s_going").textContent ?? "", /Working/);
  assert.match(row("Work s_done").textContent ?? "", /Done/);
});

test("the Needs you filter asks for waiting sessions and keeps the reader's, and Stopped asks for stopped ones", async () => {
  const asked: (string | null)[] = [];
  net = stubFetch({
    "GET /api/sessions": (_body, query) => {
      asked.push(query.get("status"));
      return { sessions: query.get("status") === "waiting" ? [mine, theirs] : [], next: "" };
    },
  });
  const went: unknown[] = [];
  const { rerender } = render(
    <SessionsPage route={{ page: "sessions" }} go={(r) => went.push(r)} tick={0} />,
  );
  const state = screen.getByRole("group", { name: "Session state" });
  fireEvent.click(within(state).getByRole("button", { name: "Needs you" }));
  assert.deepEqual(went.at(-1), { page: "sessions", status: "needs" });
  rerender(<SessionsPage route={{ page: "sessions", status: "needs" }} go={() => {}} tick={0} />);
  await screen.findByRole("link", { name: /^Work s_mine/ });
  assert.equal(asked.at(-1), "waiting");
  assert.equal(screen.queryByRole("link", { name: /^Work s_theirs/ }), null);
  fireEvent.click(within(state).getByRole("button", { name: "Stopped" }));
  rerender(<SessionsPage route={{ page: "sessions", status: "stopped" }} go={() => {}} tick={0} />);
  await waitFor(() => assert.equal(asked.at(-1), "stopped"));
});

test("a session row with work going has Stop in its ⋯, which reads Stopping until the listing has nothing live", async () => {
  let live = true;
  net = stubFetch({
    "GET /api/sessions": () => ({
      sessions: [live ? mine : session("s_mine", "stopped"), done],
      next: "",
    }),
    "POST /api/sessions/s_mine/stop": () => {
      live = false;
      return undefined;
    },
  });
  const { rerender } = render(
    <SessionsPage route={{ page: "sessions" }} go={() => {}} tick={0} canWrite />,
  );
  await screen.findByRole("link", { name: /^Work s_mine/ });
  // A session with nothing going has nothing to stop.
  assert.equal(screen.queryByRole("button", { name: "More for Work s_done" }), null);
  fireEvent.click(screen.getByRole("button", { name: "More for Work s_mine" }));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Stop" }));
  await waitFor(() =>
    assert.ok(
      net?.seen.some(
        (r) =>
          r.method === "POST" &&
          r.path === "/api/sessions/s_mine/stop" &&
          (r.body as { children?: boolean }).children === true,
      ),
    ),
  );
  // Asked, not ended: the listing has not said so yet.
  await waitFor(() => assert.match(row("Work s_mine").textContent ?? "", /Stopping/));
  fireEvent.click(screen.getByRole("button", { name: "More for Work s_mine" }));
  const again = await screen.findByRole("menuitem", { name: "Stopping" });
  assert.equal((again as HTMLButtonElement).disabled, true);
  // The run ledger records the end, and the next read says it.
  rerender(<SessionsPage route={{ page: "sessions" }} go={() => {}} tick={1} canWrite />);
  await waitFor(() => assert.match(row("Work s_mine").textContent ?? "", /Stopped/));
  assert.equal(screen.queryByRole("button", { name: "More for Work s_mine" }), null);
});

test("without runs:write no row offers Stop", async () => {
  net = stubFetch({ "GET /api/sessions": () => ({ sessions: [going], next: "" }) });
  render(<SessionsPage route={{ page: "sessions" }} go={() => {}} tick={0} />);
  await screen.findByRole("link", { name: /^Work s_going/ });
  assert.equal(screen.queryByRole("button", { name: "More for Work s_going" }), null);
});

test("a selection's ⋯ stops the picked sessions that have work going, and only those", async () => {
  net = stubFetch({
    "GET /api/sessions": () => ({ sessions: [going, done], next: "" }),
    "POST /api/sessions/s_going/stop": () => undefined,
  });
  render(<SessionsPage route={{ page: "sessions" }} go={() => {}} tick={0} canWrite />);
  await screen.findByRole("link", { name: /^Work s_going/ });
  fireEvent.click(screen.getByRole("checkbox", { name: "Select All Loaded" }));
  const bar = await screen.findByRole("toolbar", { name: "Session selection" });
  fireEvent.click(within(bar).getByRole("button", { name: "More selection actions" }));
  fireEvent.click(await within(bar).findByRole("menuitem", { name: "Stop 1" }));
  await screen.findByText("Asked 1 to stop.");
  const stops = net.seen.filter((r) => r.method === "POST");
  assert.deepEqual(
    stops.map((r) => r.path),
    ["/api/sessions/s_going/stop"],
  );
});

const me: Me = {
  principal: { subject: "ada", tenant: "acme", kind: "user", name: "Ada", roles: ["member"] },
  permissions: ["runs:read", "runs:write", "projects:read"],
};

function Bar({ changes, can = me.permissions }: { changes: number; can?: string[] }) {
  const noop = () => {};
  return (
    <Sidebar
      open
      onToggle={noop}
      route={{ page: "new" }}
      go={noop}
      me={me}
      prefs={{ ...unreadPrefs, display_name: "Ada", pinned: [] }}
      can={(p) => can.includes(p)}
      threads={[]}
      changes={changes}
      projects={[]}
      pinned={[]}
      onPin={async () => {}}
      inboxCount={0}
      live
      onSignOut={noop}
    />
  );
}

test("a sidebar row with work going has Stop in its menu, Stopping until the list has none", async () => {
  let active = 1;
  net = stubFetch({
    "GET /api/marks": () => ({ archived: [], read: {}, tips: [] }),
    "GET /api/threads": () => ({
      threads: [conversation("t1", { title: "Deploy the docs", active })],
      next: null,
    }),
    "POST /api/sessions/t1/stop": () => {
      active = 0;
      return undefined;
    },
  });
  const { rerender } = render(<Bar changes={0} />);
  fireEvent.click(await screen.findByRole("button", { name: "Manage Deploy the docs" }));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Stop" }));
  await waitFor(() =>
    assert.ok(net?.seen.some((r) => r.method === "POST" && r.path === "/api/sessions/t1/stop")),
  );
  await screen.findByRole("link", { name: /^Deploy the docs/, description: "Stopping" });
  fireEvent.click(screen.getByRole("button", { name: "Manage Deploy the docs" }));
  const again = await screen.findByRole("menuitem", { name: "Stopping" });
  assert.equal((again as HTMLButtonElement).disabled, true);
  // The list reads again once the ledger records the end: nothing is left to stop.
  rerender(<Bar changes={1} />);
  await waitFor(() =>
    assert.equal(
      screen.queryByRole("link", { name: /^Deploy the docs/, description: "Stopping" }),
      null,
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "Manage Deploy the docs" }));
  await screen.findByRole("menuitem", { name: "Rename" });
  assert.equal(screen.queryByRole("menuitem", { name: /^Stop/ }), null);
});

test("a sidebar row offers no Stop to a reader who may not write runs, or when nothing goes", async () => {
  net = stubFetch({
    "GET /api/marks": () => ({ archived: [], read: {}, tips: [] }),
    "GET /api/threads": () => ({
      threads: [
        conversation("t1", { title: "Running", active: 1 }),
        conversation("t2", { title: "Quiet" }),
      ],
      next: null,
    }),
  });
  render(<Bar changes={0} can={["runs:read"]} />);
  fireEvent.click(await screen.findByRole("button", { name: "Manage Running" }));
  await screen.findByRole("menuitem", { name: "Pin" });
  assert.equal(screen.queryByRole("menuitem", { name: /^Stop/ }), null);
});
