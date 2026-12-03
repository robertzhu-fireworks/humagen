/**
 * Records the README and website demo from a live local preview on real
 * models, and the gallery stills beside it.
 *
 *   make dev-live            # in one terminal, after building the console
 *   make showcase            # in another
 *
 * Writes, for each of light and dark:
 *   showcase/demo-<scheme>.gif           the README hero (1200 wide)
 *   apps/site/public/demo/demo-<scheme>.mp4 and .jpg   the website hero and its poster
 *   apps/site/src/assets/console/answer-<scheme>.png   the answer the demo ends on
 *   showcase/<page>-<scheme>.png and the site's copy   agents, usage, policies
 *
 * Records one live session on real models in light and dark at once, so the
 * two films show the same run: the light page types and sends, and the dark
 * page types the same words and is given the light page's session when it
 * sends. Shortens idle stretches longer than MAX_GAP and holds a still of the
 * completed session at the end. Needs Chrome and ffmpeg. HUMAGEN_URL
 * defaults to http://127.0.0.1:8080.
 *
 * SHOWCASE_PARTS picks what to make: films (light and dark) and stills, comma
 * separated (both by default). The films should start from an empty Recent
 * list, so restart the preview before each run:
 *   SHOWCASE_PARTS=films make showcase       # then restart make dev-live
 *   SHOWCASE_PARTS=stills make showcase      # stills show the completed run
 */
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
  type Browser,
  type BrowserContext,
  type CDPSession,
  chromium,
  type Page,
} from "playwright-core";

const base = process.env.HUMAGEN_URL ?? "http://127.0.0.1:8080";
const repo = new URL("../../", import.meta.url).pathname;
const showcase = join(repo, "showcase");
const siteAssets = join(repo, "apps/site/src/assets/console");
const sitePublic = join(repo, "apps/site/public/demo");
const viewport = { width: 1280, height: 800 };
const MAX_GAP = 0.9;
const parts = (process.env.SHOWCASE_PARTS ?? "films,stills").split(",");
const HOLD = 2.5;
const schemes = ["light", "dark"] as const;
type Scheme = (typeof schemes)[number];

const mention = "@lea";
const prompt =
  "Draft a release handoff from two notes: staging passed; maintainer approval is pending. Pass both notes to researcher and writer. Return the blocker and next step.";

const stills = [
  { name: "agents", path: "/agents", heading: "Agents" },
  { name: "usage", path: "/settings/usage", heading: "Work by day" },
  { name: "policies", path: "/operations/policies", heading: "Action policy" },
];

type Frame = { name: string; t: number };

const ffmpeg = (...args: string[]) => execFileSync("ffmpeg", ["-loglevel", "error", "-y", ...args]);

type Created = { status: number; body: string };
type Take = { ctx: BrowserContext; page: Page; cdp: CDPSession; frames: Frame[]; dir: string };

/** Lead's own answer, after the replies it asked for: the run's last message. */
const leadAnswer = (page: Page) =>
  page
    .getByRole("article", { name: "Answered by Lead", exact: true })
    .getByRole("button", { name: "Helpful", exact: true })
    .last();

async function open(browser: Browser, scheme: Scheme, dir: string, created: Promise<Created>) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, colorScheme: scheme });
  const page = await ctx.newPage();
  if (scheme === "dark") {
    // The dark page sends the same words; it is given the light page's
    // session so that no second run starts.
    await page.route("**/api/sessions", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      const { status, body } = await created;
      await route.fulfill({ status, contentType: "application/json", body });
    });
  }
  await page.goto(base, { waitUntil: "load" });
  await page.getByRole("textbox", { name: "Message", exact: true }).waitFor();
  await page.locator("#boot").waitFor({ state: "hidden" });
  await page.evaluate(() => document.fonts.ready);
  const cdp = await ctx.newCDPSession(page);
  const frames: Frame[] = [];
  cdp.on("Page.screencastFrame", async (f) => {
    const png = Buffer.from(f.data, "base64");
    const width = png.readUInt32BE(16);
    const height = png.readUInt32BE(20);
    // Chrome can send a frame from before the viewport override took effect.
    if (width * viewport.height === height * viewport.width) {
      const name = `f${String(frames.length).padStart(5, "0")}.png`;
      writeFileSync(join(dir, name), png);
      frames.push({ name, t: f.metadata.timestamp ?? 0 });
    }
    await cdp.send("Page.screencastFrameAck", { sessionId: f.sessionId }).catch(() => {});
  });
  // The screencast sees the window, not Playwright's emulated viewport, so it
  // is given the same size and scale here; otherwise frames come out at 1x
  // and cropped to the window.
  await cdp.send("Emulation.setDeviceMetricsOverride", {
    width: viewport.width,
    height: viewport.height,
    deviceScaleFactor: 2,
    mobile: false,
  });
  return { ctx, page, cdp, frames, dir } satisfies Take;
}

async function type(page: Page) {
  const box = page.getByRole("textbox", { name: "Message", exact: true });
  await box.click();
  await box.pressSequentially(mention, { delay: 90 });
  await page.getByRole("option", { name: /^@lead / }).click();
  await box.pressSequentially(prompt, { delay: 22 });
}

/** Records the light and the dark film of one session. */
async function record(browser: Browser, dirs: Record<Scheme, string>) {
  let give: (created: Created) => void = () => {};
  const created = new Promise<Created>((resolve) => {
    give = resolve;
  });
  const takes = {} as Record<Scheme, Take>;
  try {
    for (const scheme of schemes)
      takes[scheme] = await open(browser, scheme, dirs[scheme], created);
    for (const scheme of schemes) {
      await takes[scheme].cdp.send("Page.startScreencast", {
        format: "png",
        maxWidth: viewport.width * 2,
        maxHeight: viewport.height * 2,
        everyNthFrame: 1,
      });
    }
    const { light, dark } = takes;
    await light.page.waitForTimeout(1200);
    await Promise.all([type(light.page), type(dark.page)]);
    const send = (page: Page) =>
      page.getByRole("button", { name: "Send message", exact: true }).click();
    const [response] = await Promise.all([
      light.page.waitForResponse(
        (r) => new URL(r.url()).pathname === "/api/sessions" && r.request().method() === "POST",
      ),
      send(light.page),
      send(dark.page),
    ]);
    const body = await response.text();
    if (!response.ok()) throw new Error(`showcase session creation: HTTP ${response.status()}`);
    give({ status: response.status(), body });
    const { id } = JSON.parse(body);
    // A session can read done between Lead's call and Lead's answer, so wait
    // for the answer itself on both pages, then for the session to be done.
    await leadAnswer(light.page).waitFor({ timeout: 180_000 });
    await leadAnswer(dark.page).waitFor({ timeout: 60_000 });
    // The films end when the answer is drawn. The composer's meter
    // keeps sending frames after that, which would only lengthen the hold.
    const settled = Date.now() / 1000;
    await light.page.waitForFunction(
      async (sessionId) => {
        const r = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}`);
        if (!r.ok) return false;
        const { status } = await r.json();
        if (["failed", "stopped"].includes(status)) {
          throw new Error(`showcase session ended in ${status}`);
        }
        return status === "done";
      },
      id,
      { polling: 250, timeout: 60_000 },
    );
    await light.page.waitForTimeout(1000);
    for (const scheme of schemes) {
      await takes[scheme].cdp.send("Page.stopScreencast");
      const { frames } = takes[scheme];
      frames.splice(0, frames.length, ...frames.filter((f) => f.t <= settled));
      if (!takes[scheme].frames.length)
        throw new Error(`${scheme}: no full-viewport frames recorded`);
    }

    // Open the completed session independently of the live stream. Its
    // persisted answers make the final frame and poster.
    for (const scheme of schemes) {
      const finished = await browser.newContext({
        viewport,
        deviceScaleFactor: 2,
        colorScheme: scheme,
        reducedMotion: "reduce",
      });
      try {
        const answer = await finished.newPage();
        await answer.goto(`${base}/messages/${encodeURIComponent(id)}`);
        await answer.locator("#boot").waitFor({ state: "hidden" });
        await leadAnswer(answer).waitFor();
        await answer.evaluate(() => document.fonts.ready);
        const jump = answer.locator('[data-layer="thread-jump"]');
        if (await jump.isVisible()) await jump.click();
        const { dir, frames } = takes[scheme];
        const raw = join(dir, "answer.png");
        await answer.screenshot({ path: raw, animations: "disabled" });
        frames.push({ name: "answer.png", t: frames.at(-1)?.t ?? 0 });
        ffmpeg(
          "-i",
          raw,
          "-vf",
          "scale=1600:-1:flags=lanczos",
          join(siteAssets, `answer-${scheme}.png`),
        );
      } finally {
        await finished.close();
      }
    }
    return takes;
  } finally {
    for (const take of Object.values(takes)) await take.ctx.close();
  }
}

function encode(scheme: string, dir: string, frames: Frame[]) {
  const lines = frames.map((f, i) => {
    const next = frames[i + 1];
    const dur = next ? Math.max(0.02, Math.min(next.t - f.t, MAX_GAP)) : HOLD;
    return `file '${f.name}'\nduration ${dur.toFixed(3)}`;
  });
  lines.push(`file '${frames.at(-1)?.name}'`);
  writeFileSync(join(dir, "concat.txt"), `${lines.join("\n")}\n`);
  mkdirSync(sitePublic, { recursive: true });
  const mp4 = join(sitePublic, `demo-${scheme}.mp4`);
  ffmpeg(
    ...["-f", "concat", "-safe", "0", "-i", join(dir, "concat.txt")],
    ...["-vf", "scale=1600:-2:flags=lanczos,fps=30,format=yuv420p"],
    ...["-c:v", "libx264", "-crf", "20", "-preset", "slow", "-movflags", "+faststart", mp4],
  );
  ffmpeg(
    ...["-i", mp4, "-vf"],
    "fps=12,scale=1200:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=128:stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle",
    join(showcase, `demo-${scheme}.gif`),
  );
  ffmpeg(
    "-sseof",
    "-0.1",
    "-i",
    mp4,
    "-frames:v",
    "1",
    "-update",
    "1",
    "-q:v",
    "3",
    join(sitePublic, `demo-${scheme}.jpg`),
  );
}

async function capture(browser: Browser) {
  for (const scheme of ["light", "dark"] as const) {
    const ctx = await browser.newContext({
      viewport,
      deviceScaleFactor: 1.25,
      colorScheme: scheme,
      reducedMotion: "reduce",
    });
    const page = await ctx.newPage();
    for (const { name, path, heading } of stills) {
      await page.goto(base + path, { waitUntil: "load" });
      await page.getByRole("heading", { name: heading, exact: true }).first().waitFor();
      await page.locator("#boot").waitFor({ state: "hidden" });
      await page.evaluate(() => document.fonts.ready);
      const out = join(showcase, `${name}-${scheme}.png`);
      await page.screenshot({ path: out });
      copyFileSync(out, join(siteAssets, `${name}-${scheme}.png`));
    }
    await ctx.close();
  }
}

const browser = await chromium.launch({
  channel: "chrome",
  args: ["--window-size=1536,1000"],
});
try {
  if (parts.includes("films")) {
    const dirs = {
      light: mkdtempSync(join(tmpdir(), "humagen-demo-light-")),
      dark: mkdtempSync(join(tmpdir(), "humagen-demo-dark-")),
    };
    try {
      const takes = await record(browser, dirs);
      for (const scheme of schemes) {
        encode(scheme, dirs[scheme], takes[scheme].frames);
        console.log(`${scheme}: ${takes[scheme].frames.length} frames`);
      }
    } finally {
      for (const dir of Object.values(dirs)) rmSync(dir, { recursive: true, force: true });
    }
  }
  if (parts.includes("stills")) await capture(browser);
} finally {
  await browser.close();
}
