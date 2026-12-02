import assert from "node:assert/strict";
import { test } from "node:test";
import { MarkAct, markActNames } from "@humagen/web/MarkAct";
import { renderToStaticMarkup } from "react-dom/server";

// The mark's acts as drawn. Their motion is held in mark-acts.test.ts.

/** The stylesheets a piece of markup carries. */
const styles = (html: string) =>
  [...html.matchAll(/<style>([\s\S]*?)<\/style>/g)].map((m) => m[1] ?? "");
/** The markup without its stylesheets. */
const drawn = (html: string) => html.replace(/<style>[\s\S]*?<\/style>/g, "");

test("every act draws four boxes, each with a side, a face, two eyes and a shadow", () => {
  for (const act of markActNames) {
    const html = drawn(renderToStaticMarkup(<MarkAct act={act} />));
    assert.match(html, new RegExp(`^<svg class="mark-act mark-act-${act}"`));
    assert.equal((html.match(/<g class="mark-act-box /g) ?? []).length, 4, `${act}: boxes`);
    assert.equal((html.match(/<ellipse class="mark-act-shadow /g) ?? []).length, 4);
    assert.equal((html.match(/class="mark-act-side"/g) ?? []).length, 4);
    assert.equal((html.match(/class="mark-act-face"/g) ?? []).length, 4);
    assert.equal((html.match(/<g class="mark-act-eyes /g) ?? []).length, 4);
    assert.equal((html.match(/width="1.3" height="2" rx="0.65"/g) ?? []).length, 8, "eyes");
    // Every shadow is under every box.
    assert.ok(html.lastIndexOf("<ellipse") < html.indexOf("<g"), `${act}: a shadow is over a box`);
    // The side is drawn before the face, so the face covers all of it but its foot.
    assert.ok(html.indexOf("mark-act-side") < html.indexOf("mark-act-face"));
  }
});

test("at rest the boxes are the mark: its four squares, in their places", () => {
  for (const act of markActNames) {
    const html = drawn(renderToStaticMarkup(<MarkAct act={act} />));
    // The squares of HumagenMark, on the same grid.
    for (const [x, y] of [
      [5, 5],
      [18, 5],
      [5, 18],
      [18, 18],
    ])
      assert.ok(
        html.includes(
          `<rect class="mark-act-face" x="${x}" y="${y}" width="9" height="9" rx="2.5">`,
        ),
        `${act}: no face at ${x}, ${y}`,
      );
    // Nothing in the markup moves a box: only the stylesheet does, in its query.
    assert.doesNotMatch(html, /transform=|style=|<animate/);
  }
});

test("leapfrog is seen from further off, and its leaper is drawn over the others", () => {
  const near = drawn(renderToStaticMarkup(<MarkAct act="chase" />));
  const far = drawn(renderToStaticMarkup(<MarkAct act="leapfrog" />));
  assert.match(near, /viewBox="-12 -8 56 48"/);
  assert.match(far, /viewBox="-16 -11.4 64 54.86"/);
  const order = (html: string) =>
    [...html.matchAll(/<g class="mark-act-box mark-act-box-(\w+)"/g)].map((m) => m[1]);
  assert.deepEqual(order(near), ["tl", "tr", "bl", "br"]);
  assert.deepEqual(order(far), ["tr", "br", "bl", "tl"]);
});

test("an act carries its own stylesheet and no other act's", () => {
  for (const act of markActNames) {
    const blocks = styles(renderToStaticMarkup(<MarkAct act={act} />));
    assert.equal(blocks.length, 1);
    const names = [...(blocks[0] ?? "").matchAll(/@keyframes ([\w-]+)\{/g)].map((m) => m[1]);
    assert.equal(names.length, 12);
    for (const name of names) assert.ok(name?.startsWith(`mark-act-${act}-`), `${act}: ${name}`);
  }
});

test("it is named for a screen reader when it has a label, and hidden when it has none", () => {
  const named = renderToStaticMarkup(<MarkAct act="blink" label="The mark, blinking" />);
  assert.match(named, /<svg [^>]*role="img"/);
  assert.match(named, /<svg [^>]*aria-label="The mark, blinking"/);
  assert.doesNotMatch(named, /aria-hidden/);
  const bare = renderToStaticMarkup(<MarkAct act="blink" />);
  assert.match(bare, /<svg [^>]*aria-hidden="true"/);
  assert.doesNotMatch(bare, /role=|aria-label/);
});

test("a host's class and style reach the drawing", () => {
  const html = renderToStaticMarkup(
    <MarkAct act="spread" className="mx-auto" style={{ width: "100%" }} />,
  );
  assert.match(html, /^<svg class="mark-act mark-act-spread mx-auto" style="width:100%"/);
});
