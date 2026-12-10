import { defaultCopy } from "@humagen/components";
import { api, type Preferences } from "./api.ts";

/** A kind of suggestion in words, such as Flagged answers; the kind itself when this console does not know it. */
export function kindWords(kind: string): string {
  const words = defaultCopy.suggestions.kinds;
  return Object.hasOwn(words, kind) ? (words[kind] as string) : kind;
}

/** The kinds a person muted, as the server keeps them. */
export function mutedKinds(p: Pick<Preferences, "muted_suggestions">): string[] {
  return p.muted_suggestions ?? [];
}

/**
 * Of the kinds just dismissed, those these dismissals muted: muted now and
 * not in `before`, the kinds muted before them. A third dismissal of a kind
 * mutes it on the server, and the page says so once, beside Undo, whose
 * turning it on again must never reach a kind the person muted earlier.
 */
export async function mutedBy(kinds: string[], before: readonly string[]): Promise<string[]> {
  if (kinds.length === 0) return [];
  const muted = mutedKinds(await api.preferences());
  return [...new Set(kinds)].filter((kind) => muted.includes(kind) && !before.includes(kind));
}

/**
 * Turns kinds on again; the server counts only dismissals after now toward
 * muting them. Only these kinds are named, so a kind muted meanwhile stays muted.
 */
export async function turnOn(kinds: string[]): Promise<Preferences> {
  const p = await api.preferences();
  return api.savePreferences({
    display_name: p.display_name,
    theme: p.theme,
    accent: p.accent,
    unmute_suggestions: kinds,
  });
}
