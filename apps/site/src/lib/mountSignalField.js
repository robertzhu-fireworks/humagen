import P5 from "p5";
import { paintSignalField, signalField } from "./signalField.js";

/** @param {HTMLElement} host */
export function mountSignalField(host) {
  const requested = Number(new URLSearchParams(location.search).get("art-seed"));
  const seed =
    Number.isInteger(requested) && requested > 0 && requested <= 0xffffffff
      ? requested
      : signalField.seed;

  new P5((sketch) => {
    sketch.setup = () => {
      sketch.pixelDensity(Math.min(devicePixelRatio || 1, 2));
      sketch.createCanvas(host.clientWidth, host.clientHeight);
      sketch.noLoop();

      const resize = new ResizeObserver(() => {
        if (host.clientWidth !== sketch.width || host.clientHeight !== sketch.height) {
          sketch.resizeCanvas(host.clientWidth, host.clientHeight, true);
          sketch.redraw();
        }
      });
      resize.observe(host);
      matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => sketch.redraw());
    };

    sketch.draw = () => {
      const palette = getComputedStyle(host);
      paintSignalField(
        sketch,
        { ...signalField, seed },
        {
          ink: palette.color,
          accent: palette.getPropertyValue("--signal-accent").trim(),
        },
      );
      host.dataset.signalField = "ready";
      host.dataset.seed = String(seed);
    };
  }, host);
}
