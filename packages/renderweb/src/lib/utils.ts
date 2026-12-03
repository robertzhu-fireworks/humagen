import { type ClassValue, clsx } from "clsx";
import { extendTailwindMerge } from "tailwind-merge";

const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ["aui-2xs", "aui-xs", "aui-sm", "aui-base", "aui-lg", "aui-xl"],
      radius: ["aui-sm", "aui", "aui-lg"],
      shadow: ["aui-sm", "aui-md", "aui-pop"],
      font: ["aui-sans", "aui-mono"],
    },
  },
});

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
