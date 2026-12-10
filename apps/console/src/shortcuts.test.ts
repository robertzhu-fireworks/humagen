import assert from "node:assert/strict";
import { test } from "node:test";
import { defaultCopy } from "@humagen/components/copy";
import {
  ariaKeys,
  globalShortcut,
  keysOf,
  SHORTCUT_SCOPES,
  SHORTCUTS,
  shortcut,
} from "./shortcuts.ts";

const press = (key: string, held: Partial<Record<string, boolean>> = {}) =>
  ({
    key,
    metaKey: false,
    ctrlKey: false,
    altKey: false,
    shiftKey: false,
    isComposing: false,
    defaultPrevented: false,
    target: null,
    ...held,
  }) as unknown as KeyboardEvent;

test("the registry is the one list: every listed key has its words and a place in the list", () => {
  const words = defaultCopy.keyboardShortcuts;
  assert.deepEqual(SHORTCUTS.map((s) => s.id).sort(), Object.keys(words.labels).sort());
  assert.deepEqual([...SHORTCUT_SCOPES].sort(), Object.keys(words.scopes).sort());
  for (const s of SHORTCUTS) assert.ok(SHORTCUT_SCOPES.includes(s.scope), s.id);
  // No two keys in one place do the same thing.
  const seen = new Set<string>();
  for (const s of SHORTCUTS) {
    const id = `${s.scope}:${!!s.mod}:${!!s.shift}:${s.keys.join("+")}`;
    assert.ok(!seen.has(id), `${s.id} repeats ${id}`);
    seen.add(id);
  }
});

test("keys print the way the device names them, never a Mac's on another", () => {
  assert.equal(keysOf(shortcut("search"), true), "⌘ K");
  assert.equal(keysOf(shortcut("search"), false), "Ctrl K");
  assert.equal(keysOf(shortcut("shortcuts"), false), "?");
  assert.equal(keysOf(shortcut("move"), false), "↑ ↓");
  assert.equal(keysOf(shortcut("newLine"), true), "⇧ ↵");
  assert.equal(keysOf(shortcut("newLine"), false), "Shift Enter");
  assert.equal(keysOf(shortcut("sendNow"), false), "Ctrl Enter");
  assert.equal(ariaKeys(shortcut("search"), true), "Meta+K");
  assert.equal(ariaKeys(shortcut("search"), false), "Control+K");
  assert.equal(ariaKeys(shortcut("shortcuts"), false), "?");
});

test("only the anywhere keys are the shell's: search with Command or Control, the list with ?", () => {
  assert.equal(globalShortcut(press("k", { metaKey: true })), "search");
  assert.equal(globalShortcut(press("K", { ctrlKey: true, shiftKey: true })), "search");
  assert.equal(globalShortcut(press("?", { shiftKey: true })), "shortcuts");
  // A bare letter is text, a held Alt is the system's, and a composing key is not yet a key.
  assert.equal(globalShortcut(press("k")), null);
  assert.equal(globalShortcut(press("k", { metaKey: true, altKey: true })), null);
  assert.equal(globalShortcut(press("k", { metaKey: true, isComposing: true })), null);
  assert.equal(globalShortcut(press("?", { ctrlKey: true })), null);
  // A key something else already took is left to it.
  assert.equal(globalShortcut(press("k", { metaKey: true, defaultPrevented: true })), null);
  // The composer's and the editor's keys belong to them.
  assert.equal(globalShortcut(press("Enter")), null);
  assert.equal(globalShortcut(press("s", { metaKey: true })), null);
});
