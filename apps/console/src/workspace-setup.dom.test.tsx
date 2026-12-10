import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { defaultCopy } from "@humagen/components";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { Me, Preferences } from "./api.ts";
import { BillingSettings } from "./Billing.tsx";
import { stubFetch } from "./dom.ts";
import { HomePage } from "./HomePage.tsx";
import { knowReadiness } from "./readiness.ts";
import { workspaceSettingsRoute } from "./settingsLinks.tsx";
import { corePackage } from "./store.fixtures.ts";
import { WorkspaceSetup } from "./WorkspaceSetup.tsx";

// The loader runs this file in a process of its own (workspace-setup.test.ts);
// a hook still acts only on what this file set up.
let net: ReturnType<typeof stubFetch> | undefined;
afterEach(() => {
  if (!net) return;
  cleanup();
  net.restore();
  net = undefined;
  knowReadiness({ permissions: [] });
  localStorage.clear();
});

const home = defaultCopy.home;
const tell = defaultCopy.supervision.fix;
const words = defaultCopy.workspaceSetup;
const at = "2026-12-09T10:00:00Z";

const who = (roles: string[], permissions: string[]): Me => ({
  principal: { subject: "ada", tenant: "acme", kind: "user", name: "Ada", roles },
  permissions,
});
const member = who(["member"], ["runs:read", "runs:write", "agents:read"]);
const admin = who(
  ["admin"],
  [
    "runs:read",
    "runs:write",
    "agents:read",
    "agents:write",
    "billing:read",
    "billing:write",
    "clients:read",
    "clients:write",
    "people:read",
  ],
);

function homePage() {
  render(
    <HomePage greeting={home.askLabel} canRun hasAgents>
      <form aria-label="Message" />
    </HomePage>,
  );
}

test("Home: while agents cannot answer, the composer's slot says so, and Set Up opens Set up for someone who may fix it", async () => {
  net = stubFetch({});
  knowReadiness({ ...admin, ready: { ok: false, cause: "no_provider" } });
  homePage();
  assert.ok(await screen.findByText(home.notReady));
  const setUp = screen.getByRole("link", { name: home.setUp });
  assert.equal(setUp.getAttribute("href"), "/settings/setup");
  assert.equal(screen.queryByRole("form", { name: "Message" }), null);
  // One title and one action, and nothing else on Home.
  assert.equal(screen.queryAllByRole("button").length, 0);
  assert.equal(net.seen.length, 0, "what the session read is not read again at once");
});

test("Home: a sandbox that cannot start sends someone who may fix it to Health", async () => {
  net = stubFetch({});
  knowReadiness({ ...admin, ready: { ok: false, cause: "sandbox_down" } });
  homePage();
  assert.equal(
    (await screen.findByRole("link", { name: home.setUp })).getAttribute("href"),
    "/settings/health",
  );
});

test("Home: anyone else may Tell an Admin, and is told once it is done", async () => {
  net = stubFetch({ "POST /api/me/tell-admin": () => ({ cause: "key_unreadable", at }) });
  knowReadiness({ ...member, ready: { ok: false, cause: "key_unreadable" } });
  homePage();
  assert.ok(await screen.findByText(home.notReady));
  assert.equal(screen.queryByRole("link", { name: home.setUp }), null);
  fireEvent.click(screen.getByRole("button", { name: tell.tellAdmin }));
  await screen.findByText(tell.told);
  assert.equal(screen.queryByRole("button", { name: tell.tellAdmin }), null);
  assert.deepEqual(
    net.seen.map((r) => `${r.method} ${r.path}`),
    ["POST /api/me/tell-admin"],
  );
});

test("Home: agents that can answer by the time someone tells the admins give the composer back", async () => {
  net = stubFetch({
    "POST /api/me/tell-admin": () =>
      new Response(JSON.stringify({ error: "agents can answer" }), { status: 409 }),
    "GET /api/me": () => ({ ...member, ready: { ok: true } }),
  });
  knowReadiness({ ...member, ready: { ok: false, cause: "no_provider" } });
  homePage();
  fireEvent.click(await screen.findByRole("button", { name: tell.tellAdmin }));
  await screen.findByRole("form", { name: "Message" });
  assert.equal(screen.queryByText(home.notReady), null);
});

test("Home: agents that can answer, or a server that does not say, leave the composer as it is", () => {
  net = stubFetch({});
  for (const ready of [{ ok: true }, undefined]) {
    knowReadiness({ ...admin, ready });
    homePage();
    assert.ok(screen.getByRole("form", { name: "Message" }));
    assert.equal(screen.queryByText(home.notReady), null);
    cleanup();
  }
});

const prefs = (notifications: Record<string, "immediate" | "digest" | "off">): Preferences => ({
  display_name: "",
  theme: "system",
  accent: "red",
  has_photo: false,
  photo_version: 0,
  pinned: [],
  muted: [],
  personal: {
    briefing: "",
    notifications,
    quiet_start: "",
    quiet_end: "",
    timezone: "America/Vancouver",
    remember: false,
    use_personal_memory_in_projects: false,
  },
});

/** A new workspace as Set up reads it: no provider, Core not installed, no limit, two waiting. */
function newWorkspace(over: Record<string, (body: unknown, q: URLSearchParams) => unknown> = {}) {
  return stubFetch({
    "GET /api/me": () => ({ ...admin, ready: { ok: false, cause: "no_provider" } }),
    "GET /api/model-providers": () => ({ providers: [], kinds: ["anthropic", "openai", "google"] }),
    "GET /api/store/packages": () => ({ packages: [corePackage()] }),
    "GET /api/policies": () => ({ policies: [] }),
    "GET /api/preferences": () =>
      prefs({ urgent: "immediate", normal: "digest", approval: "immediate" }),
    "GET /api/clients": () => ({ clients: [], caps: { max: 10, max_per_surface: 10 } }),
    "GET /api/people": (_, q) => ({
      people: [],
      next: null,
      waiting:
        q.get("view") === "waiting"
          ? [
              { subject: "u-1", name: "Fox", first_seen: at, seen_at: at },
              { subject: "u-2", first_seen: at, seen_at: at },
            ]
          : undefined,
      grants: [],
    }),
    "GET /api/marks": () => ({ archived: [], read: {}, tips: [] }),
    ...over,
  });
}

const row = (key: string) => {
  const el = document.querySelector(`[data-setup="${key}"]`);
  assert.ok(el, key);
  return el as HTMLElement;
};

test("Set up: each row is worked out from the workspace, done or not, with the one action that does it", async () => {
  net = newWorkspace();
  render(<WorkspaceSetup me={admin} />);
  assert.ok(await screen.findByText(words.progress(1, 6)));
  assert.ok(screen.getByRole("heading", { level: 1, name: words.title }));
  const action = (key: string) => within(row(key)).getAllByRole("link")[0]?.getAttribute("href");
  // Model provider: not set, and Set Up opens Model providers.
  assert.equal(row("provider").dataset.done, "false");
  assert.ok(within(row("provider")).getByText(words.provider.notSet));
  assert.equal(within(row("provider")).getByRole("link").textContent, words.provider.setUp);
  assert.equal(action("provider"), "/settings/providers");
  // Writer and analyst: not installed, with Install Core.
  assert.ok(within(row("core")).getByText(words.core.notInstalled));
  assert.ok(within(row("core")).getByRole("button", { name: words.core.install }));
  // Spend limit: a Pill that says it is not set, and Limits with one filled in.
  assert.ok(within(row("spend")).getByText(words.spend.notSet));
  assert.equal(action("spend"), "/settings/limits?draft=spend");
  // Notifications: the person's own setting, done.
  assert.equal(row("notifications").dataset.done, "true");
  assert.match(row("notifications").textContent ?? "", /Urgent alerts: Immediately/);
  assert.equal(action("notifications"), "/settings/notifications");
  // Slack or GitHub: Connect opens Apps.
  assert.ok(within(row("apps")).getByText(words.apps.notConnected));
  assert.equal(action("apps"), "/settings/apps");
  // People: who waits, and Open People opens them.
  assert.ok(within(row("people")).getByText(words.people.waiting(2)));
  assert.equal(action("people"), "/settings/people/waiting");
  // Opened, it read no more than it shows, and changed nothing.
  assert.ok(net.seen.every((r) => r.method === "GET"));
  // A row is open, so Workspace settings opens here.
  assert.deepEqual(
    workspaceSettingsRoute(() => true, ["admin"]),
    {
      page: "settings",
      section: "setup",
    },
  );
});

test("Set up: Install Core asks first, listing each agent's tools, and installs only on its confirm", async () => {
  let changed = 0;
  net = newWorkspace({
    "POST /api/store/packages/humagen%2Fcore/install": () => ({
      package: { ...corePackage(), installed: true, missing: [] },
      added: ["humagen-writer", "humagen-analyst"],
    }),
  });
  render(<WorkspaceSetup me={admin} onAgentsChanged={() => changed++} />);
  await screen.findByText(words.progress(1, 6));
  fireEvent.click(within(row("core")).getByRole("button", { name: words.core.install }));
  const sheet = await screen.findByRole("dialog", { name: words.core.install });
  assert.match(sheet.textContent ?? "", /file_write, file_read/);
  assert.ok(!net.seen.some((r) => r.method === "POST"), "nothing is installed before the confirm");
  // Cancel installs nothing.
  fireEvent.click(within(sheet).getByRole("button", { name: words.core.cancel }));
  await waitFor(() => assert.equal(screen.queryByRole("dialog"), null));
  assert.ok(!net.seen.some((r) => r.method === "POST"));
  fireEvent.click(within(row("core")).getByRole("button", { name: words.core.install }));
  const again = await screen.findByRole("dialog", { name: words.core.install });
  fireEvent.click(within(again).getByRole("button", { name: words.core.install }));
  await waitFor(() => assert.equal(row("core").dataset.done, "true"));
  assert.ok(within(row("core")).getByText(words.core.installed));
  assert.equal(changed, 1);
  assert.deepEqual(
    net.seen.filter((r) => r.method === "POST").map((r) => r.path),
    ["/api/store/packages/humagen%2Fcore/install"],
  );
});

test("Set up: Skip keeps a row in the person's tips, and with every row done or skipped Workspace settings opens on Workspace", async () => {
  let tips: string[] = ["setup.core", "setup.spend", "setup.people"];
  net = newWorkspace({
    "GET /api/me": () => ({ ...admin, ready: { ok: true } }),
    "GET /api/model-providers": () => ({
      providers: [{ name: "anthropic", declared: true, kind: "anthropic", source: "deployment" }],
      kinds: ["anthropic"],
    }),
    "GET /api/marks": () => ({ archived: [], read: {}, tips }),
    "POST /api/marks/tips": (body) => {
      tips = [...tips, (body as { name: string }).name];
      return { archived: [], read: {}, tips };
    },
  });
  render(<WorkspaceSetup me={admin} />);
  assert.ok(await screen.findByText(words.provider.answers("Anthropic")));
  assert.equal(within(row("provider")).getByRole("link").textContent, words.provider.change);
  assert.ok(within(row("core")).getByText(words.skipped));
  // A skipped row keeps its action, and has no Skip left.
  assert.ok(within(row("core")).getByRole("button", { name: words.core.install }));
  assert.equal(
    within(row("core")).queryByRole("button", { name: words.more(words.core.title) }),
    null,
  );
  // Slack or GitHub is the one row open, so Workspace settings opens on Set up.
  assert.deepEqual(
    workspaceSettingsRoute(() => true, ["admin"]),
    {
      page: "settings",
      section: "setup",
    },
  );
  fireEvent.click(within(row("apps")).getByRole("button", { name: words.more(words.apps.title) }));
  fireEvent.click(await screen.findByRole("menuitem", { name: words.skip }));
  await waitFor(() => assert.ok(within(row("apps")).getByText(words.skipped)));
  assert.deepEqual(
    net.seen.filter((r) => r.method === "POST").map((r) => r.body),
    [{ name: "setup.apps" }],
  );
  // Nothing is open now: Workspace settings opens on its first section.
  await waitFor(() =>
    assert.deepEqual(
      workspaceSettingsRoute(() => true, ["admin"]),
      {
        page: "settings",
        section: "workspace",
      },
    ),
  );
  // A provider that stops answering opens Set up again.
  knowReadiness({ ...admin, ready: { ok: false, cause: "key_unreadable" } });
  assert.deepEqual(
    workspaceSettingsRoute(() => true, ["admin"]),
    {
      page: "settings",
      section: "setup",
    },
  );
});

test("Set up: shows the rows a person may read, and each action only to who may take it", async () => {
  const reader = who(["manager"], ["runs:read", "agents:read", "agents:write", "people:read"]);
  net = newWorkspace();
  render(<WorkspaceSetup me={reader} />);
  assert.ok(await screen.findByText(words.progress(1, 4)));
  // No billing or clients reads: those rows are not drawn.
  assert.equal(document.querySelector('[data-setup="spend"]'), null);
  assert.equal(document.querySelector('[data-setup="apps"]'), null);
  assert.ok(!net.seen.some((r) => r.path === "/api/policies" || r.path === "/api/clients"));
  // A manager may install Core, but sets up no provider.
  assert.equal(within(row("provider")).queryByRole("link"), null);
  assert.ok(within(row("core")).getByRole("button", { name: words.core.install }));
});

test("Limits from Set up: $50 a month, asking for approval when reached, saved only on Save", async () => {
  net = stubFetch({
    "GET /api/policies": () => ({ policies: [] }),
    "GET /api/usage": () => ({ scopes: [] }),
    "GET /api/policies/history": () => ({ changes: [] }),
    "PUT /api/policies": (body) => ({ ...(body as object), version: 1, updated_at: at }),
  });
  render(<BillingSettings projects={[]} agents={[]} canWrite draft="spend" />);
  const spend = (await screen.findAllByLabelText("Spend"))[0] as HTMLInputElement;
  assert.equal(spend.value, "50");
  assert.equal(
    (screen.getByLabelText(defaultCopy.limitApproval.whenReached) as HTMLSelectElement).value,
    "approve",
  );
  assert.ok(!net.seen.some((r) => r.method === "PUT"), "nothing is saved before Save");
  fireEvent.click(screen.getByRole("button", { name: "Save Limits" }));
  await waitFor(() => assert.ok(net?.seen.some((r) => r.method === "PUT")));
  const saved = net.seen.find((r) => r.method === "PUT")?.body as Record<string, unknown>;
  assert.deepEqual(
    { spend: saved.spend_limit, period: saved.period, action: saved.action, scope: saved.scope },
    { spend: 50_000_000, period: "month", action: "approve", scope: { kind: "tenant" } },
  );
});

test("Limits: a spend limit already set is shown as it is, not the draft", async () => {
  net = stubFetch({
    "GET /api/policies": () => ({
      policies: [
        {
          scope: { kind: "tenant" },
          period: "day",
          spend_limit: 20_000_000,
          action: "block",
          version: 3,
          updated_at: at,
        },
      ],
    }),
    "GET /api/usage": () => ({ scopes: [] }),
    "GET /api/policies/history": () => ({ changes: [] }),
  });
  render(<BillingSettings projects={[]} agents={[]} canWrite draft="spend" />);
  const spend = (await screen.findAllByLabelText("Spend"))[0] as HTMLInputElement;
  assert.equal(spend.value, "20");
  assert.equal(
    (screen.getByLabelText(defaultCopy.limitApproval.whenReached) as HTMLSelectElement).value,
    "block",
  );
});
