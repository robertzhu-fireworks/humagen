import { useSyncExternalStore } from "react";

/**
 * The agent that answers when a person names none: the product itself. Its
 * mark is the product's own mark, not a mascot, and where no mascot is drawn
 * the same mark shows what an agent is doing.
 */
export interface EntryAgent {
  /** The entry agent's handle. Empty when the host named none. */
  agent: string;
  /** The name people see it by, which a host may draw its mark from. */
  name: string;
  /**
   * The workspace's own logo, when it has one: its address, and the one for
   * the dark theme. A workspace with a logo never shows Humagen's mark.
   */
  logo?: { src: string; dark?: string };
}

const NONE: EntryAgent = { agent: "", name: "" };
let entry: EntryAgent = NONE;
const listeners = new Set<() => void>();

/**
 * Tell every mark which agent is the entry agent and whether the workspace
 * has a logo of its own. The surface host calls it once its branding is
 * read (the console from `brandCopy`). Nothing, or an empty handle, forgets
 * it: then no agent is the entry agent and the mark is Humagen's.
 */
export function configureEntryAgent(next?: EntryAgent): void {
  entry = next?.agent ? { ...next } : next?.logo ? { ...NONE, logo: next.logo } : NONE;
  for (const l of listeners) l();
}

/** The entry agent as configured, for code outside a component. */
export function entryAgent(): EntryAgent {
  return entry;
}

/** The entry agent as configured, kept current. */
export function useEntryAgent(): EntryAgent {
  return useSyncExternalStore(
    (changed) => {
      listeners.add(changed);
      return () => listeners.delete(changed);
    },
    entryAgent,
    entryAgent,
  );
}

/**
 * The handle a mark's name stands for. A host may draw the entry agent
 * under the name people see (the workspace's), so that name is its handle's.
 */
export function entryHandle(name: string, entry: EntryAgent): string {
  return entry.agent && name === entry.name ? entry.agent : name;
}
