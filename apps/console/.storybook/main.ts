import type { StorybookConfig } from "@storybook/react-vite";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";

const fixtures = fileURLToPath(
  new URL("../../../node_modules/.cache/humagen-storybook/", import.meta.url),
);

export default {
  framework: {
    name: "@storybook/react-vite",
    options: {
      // The production Vite configuration also builds the console service worker.
      builder: { viteConfigPath: ".storybook/preview-only.vite.ts" },
    },
  },
  stories: ["../stories/*.stories.tsx"],
  staticDirs: existsSync(fixtures) ? [{ from: fixtures, to: "/review" }] : [],
  typescript: { reactDocgen: false },
  core: { disableTelemetry: true },
} satisfies StorybookConfig;
