import { expect, test } from "vitest";
import { cn } from "./utils";

test("cn merges theme text sizes separately from text colors", () => {
  expect(cn("text-sm text-aui-fg", "text-aui-sm")).toBe("text-aui-fg text-aui-sm");
  expect(cn("text-aui-sm text-aui-fg", "text-aui-muted text-aui-base")).toBe(
    "text-aui-muted text-aui-base",
  );
});

test("cn merges theme radii, shadows and font families", () => {
  expect(
    cn("rounded-md shadow-xs font-sans font-medium", "rounded-aui shadow-aui-pop font-aui-mono"),
  ).toBe("font-medium rounded-aui shadow-aui-pop font-aui-mono");
});
