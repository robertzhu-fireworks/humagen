import { defaultCopy } from "@humagen/components";
import type { Failure, FailureCause } from "@humagen/core";
import { buttonClass } from "@humagen/renderweb";
import { cn } from "@humagen/renderweb/lib/utils";
import { type ReactNode, useEffect, useState } from "react";
import { api } from "./api.ts";
import { follow } from "./cards.tsx";
import { href, type Route } from "./route.ts";

const words = defaultCopy.supervision.fix;

/**
 * The page that does what a failure's cause says needs doing, and the
 * permission that page takes to do it. A cause missing here names no page:
 * waiting and Retry, or asking for less, is all there is to do.
 */
const FIXES: Partial<
  Record<
    FailureCause,
    { label: keyof typeof words; permission: string; route: (agent: string) => Route }
  >
> = {
  no_model_provider: {
    label: "providers",
    permission: "clients:write",
    route: () => ({ page: "settings", section: "providers" }),
  },
  provider_credential: {
    label: "providers",
    permission: "clients:write",
    route: () => ({ page: "settings", section: "providers" }),
  },
  budget: {
    label: "limits",
    permission: "billing:write",
    route: () => ({ page: "settings", section: "limits" }),
  },
  credential: {
    label: "apps",
    permission: "clients:write",
    route: () => ({ page: "connections", scope: "apps" }),
  },
  undeliverable: {
    label: "apps",
    permission: "clients:write",
    route: () => ({ page: "connections", scope: "apps" }),
  },
  permission_denied: {
    label: "access",
    permission: "agents:write",
    route: (agent) => ({ page: "agent", name: agent, tab: "access" }),
  },
};

let held: Promise<readonly string[]> | undefined;

/** The reader's permissions, read once for every failure the page draws. */
function permissions(): Promise<readonly string[]> {
  held ??= api.me().then(
    (me) => me.permissions,
    (error) => {
      held = undefined;
      throw error;
    },
  );
  return held;
}

/** Forget the permissions read, as a new sign-in or a test's new server would. */
export function forgetFailureFixes() {
  held = undefined;
}

/**
 * A failed answer's next action, for its failure row: a link to the page
 * that does what its cause says needs doing, such as Open Model Providers,
 * shown only to a reader who may do it there. Anyone else is told who can by
 * the cause's own sentence, and is offered nothing they could not finish.
 * Null until the reader's permissions are read, and for a cause no page fixes.
 */
export function useFailureFix(failure: Failure | undefined, agent: string): ReactNode {
  const fix = failure?.cause ? FIXES[failure.cause] : undefined;
  const [may, setMay] = useState(false);
  useEffect(() => {
    setMay(false);
    if (!fix) return;
    let live = true;
    permissions().then(
      (granted) => {
        if (live) setMay(granted.includes(fix.permission));
      },
      () => {},
    );
    return () => {
      live = false;
    };
  }, [fix]);
  if (!fix || !may) return null;
  const to = fix.route(agent);
  return (
    <a
      href={href(to)}
      data-failure-fix=""
      onClick={(event) => follow(event)}
      className={cn(buttonClass("default"), "h-6 px-2 py-0 text-aui-xs pointer-coarse:min-h-11")}
    >
      {words[fix.label]}
    </a>
  );
}
