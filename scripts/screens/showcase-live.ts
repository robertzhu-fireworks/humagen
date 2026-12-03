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
 * Records the live console on real models, shortens idle stretches longer
 * than MAX_GAP and holds a still of the completed session at the end.
 * Needs Chrome and ffmpeg. HUMAGEN_URL defaults to http://127.0.0.1:8080.
 *
 * SHOWCASE_PARTS picks what to make: any of light, dark and stills, comma
 * separated (all three by default). Each recording should start from an empty
 * Recent list, so restart the preview before each one:
 *   SHOWCASE_PARTS=light make showcase      # then restart make dev-live
 *   SHOWCASE_PARTS=dark,stills make showcase  # stills show the completed run
 */
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { type Browser, chromium } from "playwright-core";

const base = process.env.HUMAGEN_URL ?? "http://127.0.0.1:8080";
const repo = new URL("../../", import.meta.url).pathname;
const showcase = join(repo, "showcase");
const siteAssets = join(repo, "apps/site/src/assets/console");
const sitePublic = join(repo, "apps/site/public/demo");
const viewport = { width: 1280, height: 800 };
const MAX_GAP = 0.9;
const parts = (process.env.SHOWCASE_PARTS ?? "light,dark,stills").split(",");
const HOLD = 4;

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

async function record(browser: Browser, scheme: "light" | "dark", dir: string) {
  const ctx = await browser.newContext({ viewport, deviceScaleFactor: 2, colorScheme: scheme });
  try {
    const page = await ctx.newPage();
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
    await cdp.send("Page.startScreencast", {
      format: "png",
      maxWidth: viewport.width * 2,
      maxHeight: viewport.height * 2,
      everyNthFrame: 1,
    });
    await page.waitForTimeout(1200);
    const box = page.getByRole("textbox", { name: "Message", exact: true });
    await box.click();
    await box.pressSequentially(mention, { delay: 90 });
    await page.getByRole("option", { name: /^@lead / }).click();
    await box.pressSequentially(prompt, { delay: 22 });
    const [created] = await Promise.all([
      page.waitForResponse(
        (response) =>
          new URL(response.url()).pathname === "/api/sessions" &&
          response.request().method() === "POST",
      ),
      page.getByRole("button", { name: "Send message", exact: true }).click(),
    ]);
    if (!created.ok()) throw new Error(`showcase session creation: HTTP ${created.status()}`);
    const { id } = await created.json();
    // A called agent can finish before the next one starts. Wait for the
    // whole session to finish and for all three answers to reach the thread.
    await page.waitForFunction(
      async (sessionId) => {
        const response = await fetch(`/api/sessions/${encodeURIComponent(sessionId)}`);
        if (!response.ok) return false;
        const { status } = await response.json();
        if (["failed", "stopped"].includes(status)) {
          throw new Error(`showcase session ended in ${status}`);
        }
        return status === "done";
      },
      id,
      { polling: 250, timeout: 120_000 },
    );
    await cdp.send("Page.stopScreencast");
    if (!frames.length) throw new Error(`${scheme}: no full-viewport frames recorded`);

    // Open the completed session independently of the live stream. Its
    // persisted answers make the final frame and poster.
    const finished = await browser.newContext({
      viewport,
      colorScheme: scheme,
      reducedMotion: "reduce",
    });
    try {
      const answer = await finished.newPage();
      await answer.goto(`${base}/messages/${encodeURIComponent(id)}`);
      await answer.locator("#boot").waitFor({ state: "hidden" });
      for (const name of ["Lead", "Researcher", "Writer"]) {
        const message = answer.getByRole("article", { name: `${name} message`, exact: true });
        await message.getByRole("button", { name: "Helpful", exact: true }).last().waitFor();
      }
      await answer.evaluate(() => document.fonts.ready);
      const jump = answer.locator('[data-layer="thread-jump"]');
      if (await jump.isVisible()) await jump.click();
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
    return frames;
  } finally {
    await ctx.close();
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
  for (const scheme of ["light", "dark"] as const) {
    if (!parts.includes(scheme)) continue;
    const dir = mkdtempSync(join(tmpdir(), `humagen-demo-${scheme}-`));
    try {
      const frames = await record(browser, scheme, dir);
      encode(scheme, dir, frames);
      console.log(`${scheme}: ${frames.length} frames`);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }
  if (parts.includes("stills")) await capture(browser);
} finally {
  await browser.close();
}
