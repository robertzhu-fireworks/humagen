import { defaultCopy } from "@humagen/components/copy";

/*
 * The one list of keys the console answers to, shown by Keyboard Shortcuts
 * (ShortcutHelp.tsx). A key is listed only where a handler exists: the
 * anywhere keys in `globalShortcut`, the rest in search (QuickSwitcher.tsx),
 * the composer (Composer.tsx) and the file editor (CodeEditor.tsx).
 */

export type ShortcutScope = keyof typeof defaultCopy.keyboardShortcuts.scopes;
export type ShortcutId = keyof typeof defaultCopy.keyboardShortcuts.labels;

export interface Shortcut {
  id: ShortcutId;
  scope: ShortcutScope;
  /** The keys, as `KeyboardEvent.key` names them. More than one means either works. */
  keys: string[];
  /** Command on a Mac, Control elsewhere. */
  mod?: boolean;
  shift?: boolean;
}

export const SHORTCUTS: readonly Shortcut[] = [
  { id: "search", scope: "anywhere", keys: ["k"], mod: true },
  { id: "shortcuts", scope: "anywhere", keys: ["?"] },
  { id: "move", scope: "search", keys: ["ArrowUp", "ArrowDown"] },
  { id: "open", scope: "search", keys: ["Enter"] },
  { id: "dismiss", scope: "search", keys: ["Escape"] },
  { id: "send", scope: "composer", keys: ["Enter"] },
  { id: "newLine", scope: "composer", keys: ["Enter"], shift: true },
  { id: "sendNow", scope: "composer", keys: ["Enter"], mod: true },
  { id: "plus", scope: "composer", keys: ["/"], mod: true },
  { id: "save", scope: "editor", keys: ["s"], mod: true },
  { id: "find", scope: "editor", keys: ["f"], mod: true },
];

/** Where keys work, in the order the list shows them. */
export const SHORTCUT_SCOPES = Object.keys(
  defaultCopy.keyboardShortcuts.scopes,
) as readonly ShortcutScope[];

/** A shortcut by its id. */
export function shortcut(id: ShortcutId): Shortcut {
  return SHORTCUTS.find((s) => s.id === id) as Shortcut;
}

/** Whether keys are printed the Mac's way. */
export function appleKeys(): boolean {
  return typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform);
}

/** A shortcut's keys as they are printed: `⌘ K` on a Mac, `Ctrl K` elsewhere. */
export function keysOf(s: Shortcut, mac = appleKeys()): string {
  const k = defaultCopy.keyboardShortcuts.keys;
  const name = (key: string) =>
    key === "Enter"
      ? k.enter(mac)
      : key === "Escape"
        ? k.escape
        : key === "ArrowUp"
          ? k.up
          : key === "ArrowDown"
            ? k.down
            : key.toUpperCase();
  return [
    ...(s.mod ? [k.mod(mac)] : []),
    ...(s.shift ? [k.shift(mac)] : []),
    ...s.keys.map(name),
  ].join(" ");
}

/** A shortcut as `aria-keyshortcuts` names it, such as `Meta+K` or `Control+K`. */
export function ariaKeys(s: Shortcut, mac = appleKeys()): string {
  const held = `${s.mod ? (mac ? "Meta+" : "Control+") : ""}${s.shift ? "Shift+" : ""}`;
  return s.keys.map((key) => `${held}${key.length === 1 ? key.toUpperCase() : key}`).join(" ");
}

/** Where typing goes: a key pressed there is text, not a shortcut. */
function typing(target: EventTarget | null): boolean {
  return (
    typeof Element !== "undefined" &&
    target instanceof Element &&
    target.closest(
      'input, textarea, select, [contenteditable=""], [contenteditable="true"], [role="textbox"], dialog',
    ) !== null
  );
}

/** The anywhere key pressed, if any. A bare key typed into a field or a dialog stays text. */
export function globalShortcut(event: KeyboardEvent): ShortcutId | null {
  if (event.isComposing || event.altKey || event.defaultPrevented) return null;
  const mod = event.metaKey || event.ctrlKey;
  const key = event.key.length === 1 ? event.key.toLowerCase() : event.key;
  for (const s of SHORTCUTS) {
    if (s.scope !== "anywhere" || !s.keys.includes(key) || !!s.mod !== mod) continue;
    if (!s.mod && typing(event.target)) continue;
    return s.id;
  }
  return null;
}
