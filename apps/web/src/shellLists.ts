import type { Route } from "./route.ts";

/**
 * The workspace's lists the console reads for the pages that show them,
 * besides what every page has (the sidebar's sessions and projects, the
 * agents). A page that shows none of them, such as a session, reads none of
 * them: a slow link then carries only what is on screen.
 */
export type ShellList = "analytics" | "alerts" | "schedules" | "suites" | "sources";

/** The lists the page at `route` shows. */
export function shellLists(route: Route): ReadonlySet<ShellList> {
  switch (route.page) {
    case "agents":
      return new Set(["analytics"]);
    case "customize":
      return new Set(route.section === "agents" ? ["analytics"] : []);
    case "agent":
      return new Set(["analytics", "alerts", "suites", "sources"]);
    case "monitor":
      return new Set(route.tab === "health" ? [] : ["alerts"]);
    case "automations":
    case "schedules":
      return new Set(["schedules"]);
    case "assignments":
    case "knowledge":
    case "corpus":
      return new Set(["sources"]);
    case "context":
      return new Set(["suites", "sources"]);
    case "library":
      return new Set(route.section === "sources" ? ["suites", "sources"] : []);
    default:
      return new Set();
  }
}
