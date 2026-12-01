import assert from "node:assert/strict";
import { afterEach, test } from "node:test";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { RouterSettings as Router } from "./api.ts";
import { stubFetch } from "./dom.ts";
import { RouterSettings } from "./RouterSettings.tsx";

// Workspace settings › Workspace › Routing: the model that asks agents
// whether to take a message that names none. Off until turned on.

let net: ReturnType<typeof stubFetch> | undefined;
afterEach(() => {
  if (!net) return;
  cleanup();
  net.restore();
  net = undefined;
});

const setup = {
  providers: [
    { name: "anthropic", declared: true, source: "deployment" },
    { name: "small", declared: true, source: "workspace", kind: "openai" },
    { name: "openai", declared: false },
  ],
  kinds: ["anthropic", "google", "openai"],
};

const toggle = () =>
  screen.getByRole("switch", { name: "Let agents join on their own" }) as HTMLButtonElement;
const provider = () => screen.getByLabelText("Router provider") as HTMLSelectElement;
const model = () => screen.getByLabelText("Router model") as HTMLInputElement;

test("the router is off, and cannot be turned on until a provider and a model are chosen", async () => {
  net = stubFetch({ "GET /api/model-providers": () => setup });
  const saved: Router[] = [];
  const { rerender } = render(
    <RouterSettings router={undefined} canEdit onSave={(r) => saved.push(r)} />,
  );
  assert.equal(toggle().getAttribute("aria-checked"), "false");
  assert.ok(toggle().disabled, "on with nothing to run on");
  // Only providers that are set up are offered.
  await waitFor(() => assert.ok(screen.getByRole("option", { name: "small" })));
  assert.equal(screen.queryByRole("option", { name: "openai" }), null);

  fireEvent.change(provider(), { target: { value: "small" } });
  assert.deepEqual(saved.at(-1), { enabled: false, provider: "small", model: "" });
  rerender(<RouterSettings router={saved.at(-1)} canEdit onSave={(r) => saved.push(r)} />);
  fireEvent.blur(model(), { target: { value: " tiny-1 " } });
  assert.deepEqual(saved.at(-1), { enabled: false, provider: "small", model: "tiny-1" });
  rerender(<RouterSettings router={saved.at(-1)} canEdit onSave={(r) => saved.push(r)} />);
  assert.ok(!toggle().disabled);
  fireEvent.click(toggle());
  assert.deepEqual(saved.at(-1), { enabled: true, provider: "small", model: "tiny-1" });

  // Taking the provider away turns it off.
  rerender(<RouterSettings router={saved.at(-1)} canEdit onSave={(r) => saved.push(r)} />);
  fireEvent.change(provider(), { target: { value: "" } });
  assert.deepEqual(saved.at(-1), { enabled: false, provider: "", model: "tiny-1" });
});

test("someone who cannot manage model providers sees the router and is told why it is off", async () => {
  net = stubFetch({ "GET /api/model-providers": () => setup });
  const saved: Router[] = [];
  render(
    <RouterSettings
      router={{ enabled: true, provider: "gone", model: "tiny-1" }}
      canEdit={false}
      onSave={(r) => saved.push(r)}
    />,
  );
  assert.equal(toggle().getAttribute("aria-checked"), "true");
  assert.ok(toggle().disabled && provider().disabled && model().disabled);
  // A saved provider no longer offered is still shown as saved.
  assert.equal(provider().value, "gone");
  assert.ok(screen.getByText(/Only someone who can manage model providers can change routing/));
  await waitFor(() => assert.ok(net?.seen.some((r) => r.path === "/api/model-providers")));
  assert.equal(saved.length, 0);
});
