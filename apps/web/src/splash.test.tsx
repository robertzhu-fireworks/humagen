import assert from "node:assert/strict";
import { test } from "node:test";
import { defaultCopy } from "@humagen/components";
import { renderToStaticMarkup } from "react-dom/server";
import type { Me } from "./api.ts";
import { servedBranding } from "./branding.ts";
import { Splash } from "./Splash.tsx";

const nell = {
  principal: { subject: "mock-nobody", tenant: "default", kind: "user", name: "Nell Nobody" },
  permissions: [],
  first_admin: false,
} as unknown as Me;
const noop = () => {};
const text = (s: string) => s.replace(/<style>[\s\S]*?<\/style>/g, "").replace(/<[^>]+>/g, " ");

test("the splash names the product, says its one line, and offers the way out", () => {
  const html = renderToStaticMarkup(
    <Splash me={nell} branding={servedBranding("Humagen")} onSignOut={noop} />,
  );
  assert.match(html, /<h1[^>]*>Humagen<\/h1>/);
  assert.equal((html.match(/<h1/g) ?? []).length, 1, "the name is one heading, not two");
  assert.match(text(html), new RegExp(defaultCopy.splash.soon.replace(".", "\\.")));
  assert.match(text(html), /Signed in as Nell Nobody\./);
  assert.match(html, /<button[^>]*>Sign Out<\/button>/);
});

test("Humagen's own mark arrives as four boxes, hidden from a screen reader", () => {
  const html = renderToStaticMarkup(
    <Splash me={nell} branding={servedBranding("Humagen")} onSignOut={noop} />,
  );
  assert.equal((html.match(/class="splash-box"/g) ?? []).length, 4);
  const boxes = html.slice(html.indexOf("splash-boxes"));
  assert.match(html, /<div class="[^"]*splash-boxes[^"]*" aria-hidden="true"/);
  assert.ok(boxes.includes("splash-eyes"), "each box has its eyes");
});

test("nothing moves for someone who asked for less motion", () => {
  const html = renderToStaticMarkup(
    <Splash me={nell} branding={servedBranding("Humagen")} onSignOut={noop} />,
  );
  const css = html.match(/<style>([\s\S]*?)<\/style>/)?.[1] ?? "";
  assert.ok(css.length > 0, "the intro carries its own motion");
  const query = "@media (prefers-reduced-motion: no-preference) {";
  const start = css.indexOf(query);
  assert.ok(start >= 0);
  // The query's block ends where the first @keyframes rule begins.
  const end = css.indexOf("@keyframes");
  const outside = css.slice(0, start) + css.slice(end);
  assert.doesNotMatch(outside, /animation\s*:/, "an animation is set outside the query");
  assert.doesNotMatch(
    outside,
    /clip-path\s*:\s*inset\(-50% 100%/,
    "the name is hidden outside the query",
  );
  // The boxes are not drawn at all without the query: the flat mark is the page.
  assert.match(html, /<div class="[^"]*splash-boxes[^"]*hidden[^"]*"/);
  assert.doesNotMatch(css, /infinite/, "the intro plays once");
});

test("a workspace with its own logo shows that logo, and no intro", () => {
  const acme = { ...servedBranding("Acme"), logo: "/branding/logo.svg", logo_alt: "Acme" };
  const html = renderToStaticMarkup(<Splash me={nell} branding={acme} onSignOut={noop} />);
  assert.match(html, /<img[^>]*src="\/branding\/logo\.svg"/);
  assert.doesNotMatch(html, /splash-box|<style>|splash-flat|splash-after/);
  assert.match(html, /<h1[^>]*>Acme<\/h1>/);
});

test("a person with no name is named by their address, then by their subject", () => {
  const by = (principal: object) =>
    text(
      renderToStaticMarkup(
        <Splash
          me={{ ...nell, principal: { ...nell.principal, name: undefined, ...principal } } as Me}
          branding={servedBranding("Humagen")}
          onSignOut={noop}
        />,
      ),
    );
  assert.match(by({ email: "nell@example.test" }), /Signed in as nell@example\.test\./);
  assert.match(by({}), /Signed in as mock-nobody\./);
});
