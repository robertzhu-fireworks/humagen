export const signalField = {
  seed: 71953,
  strands: 72,
  spread: 0.26,
  drift: 0.17,
};

// Two directional bundles share the same geometry. The seed changes the
// local drift and branch spacing while the main channels remain legible.
export function paintSignalField(sketch, params, palette) {
  sketch.randomSeed(params.seed);
  sketch.noiseSeed(params.seed);
  sketch.clear();

  const context = sketch.drawingContext;
  const narrow = sketch.width < 600;
  const steps = narrow ? 76 : 132;
  const strands = narrow ? Math.round(params.strands * 0.66) : params.strands;
  const width = sketch.width;
  const height = sketch.height;

  context.save();
  context.lineCap = "round";
  context.lineJoin = "round";

  for (let channel = 0; channel < 2; channel++) {
    const noiseOffset = sketch.random(12, 80);
    const phase = sketch.random(-0.24, 0.24);

    for (let index = 0; index < strands; index++) {
      const lateral = index / (strands - 1) - 0.5;
      const strandOffset = sketch.random(-0.018, 0.018);
      const signal = index % 13 === 5;

      context.strokeStyle = signal ? palette.accent : palette.ink;
      context.globalAlpha = signal ? 0.42 : sketch.random(0.075, 0.27);
      context.lineWidth = signal ? 1.4 : sketch.random(0.43, 0.92);
      context.beginPath();

      for (let segment = 0; segment <= steps; segment++) {
        const t = segment / steps;
        const arch = Math.sin(Math.PI * t);
        const orbit = 0.065 * Math.cos((t + phase) * 2 * Math.PI);
        const wake = sketch.noise(noiseOffset + t * 2.9, lateral * 0.72 + 1) - 0.5;
        const widthAlongPath = params.spread * (0.28 + arch * 0.9);
        const boundary = 0.025 + arch * 0.19 + orbit;
        const y = boundary + widthAlongPath * lateral + wake * params.drift + strandOffset;
        const x = -0.055 + t * 1.11;
        const drawX = (channel === 0 ? x : 1 - x) * width;
        const drawY = (channel === 0 ? y : 1 - y) * height;

        if (segment === 0) context.moveTo(drawX, drawY);
        else context.lineTo(drawX, drawY);
      }

      context.stroke();
    }
  }

  context.restore();
}
