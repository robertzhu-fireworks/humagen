import { defaultCopy } from "@humagen/components";
import { agentShown } from "./branding.ts";
import type { Alert } from "./sessionCenter.ts";

/*
 * An alert in the words a person reads it in: the agent it is about by the
 * name people see, never its handle, and where it came from in plain words,
 * never its kind's handle.
 */

/**
 * An alert's title with the agent it is about called by its shown name, as
 * the platform's titles that start with the agent's handle read: "lead
 * failed" is "Lead failed". Any other title is as it was written.
 */
export function alertTitle(a: Pick<Alert, "title" | "agent">): string {
  const agent = a.agent;
  if (!agent || !a.title.startsWith(agent)) return a.title;
  const rest = a.title.slice(agent.length);
  // A handle that only begins a longer word is not the agent.
  if (rest && !/^[\s:,]/.test(rest)) return a.title;
  return `${agentShown(agent)}${rest}`;
}

/** Where an alert came from, by its kind, in plain words; a kind this console does not know is said as written. */
export function alertSource(kind: string): string {
  const known: Record<string, string> = defaultCopy.supervision.alertSources;
  if (Object.hasOwn(known, kind)) return known[kind] as string;
  return `${kind[0]?.toUpperCase() ?? ""}${kind.slice(1).replaceAll("_", " ")}`;
}
