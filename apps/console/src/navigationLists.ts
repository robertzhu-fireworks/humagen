import { defaultCopy } from "@humagen/components/copy";
import { href, type Route, type SettingsSection, settingsSectionTitle } from "./route.ts";
import { linked } from "./settingsLinks.tsx";
import type { ShortcutId } from "./shortcuts.ts";
import { hubTabs, sidebarPlaces } from "./workspace-navigation.ts";

/*
 * The places a person may open and what they may do, built from the
 * navigation they already have: the sidebar, the Agents hub's tabs and the
 * settings list. Search's Go To and Actions groups list them, and settings
 * draws its list from the same groups, so each place has one name and one
 * permission wherever it is offered. Read only by pages opened on demand.
 */

export interface Place {
  id: string;
  label: string;
  route: Route;
}

/** The settings pages that are workspace pages, by the name `navigation` gives them. */
const LINKED: Partial<Record<Route["page"], keyof typeof defaultCopy.navigation>> = {
  directory: "people",
  usage: "usage",
  monitor: "health",
  "action-policy": "policies",
  audit: "audit",
  "agent-control": "controls",
};

/** The Agents hub's tabs, by the id their glyph is kept under (placeIcons.tsx). */
const TAB_IDS: Partial<Record<Route["page"], string>> = {
  agents: "agents",
  assignments: "assignments",
  library: "skills",
  knowledge: "knowledge",
  "agent-store": "store",
};

export interface SettingsGroup {
  id: "you" | "workspace";
  title: string;
  items: Place[];
}

/**
 * The settings list: your settings, then the workspace's. The workspace's
 * sections are for someone who can change them; its pages are for whoever
 * may read each. A group with nothing in it is left out.
 */
export function settingsGroups(
  can: (permission: string) => boolean,
  roles: readonly string[] = [],
): SettingsGroup[] {
  const nav = defaultCopy.navigation;
  const section = (id: SettingsSection): Place => ({
    id,
    label: settingsSectionTitle(id),
    route: { page: "settings", section: id },
  });
  const admin = roles.includes("admin") || can("agents:write") || can("projects:govern");
  const sections: SettingsSection[] = admin
    ? ["setup", "workspace", "providers", "images", "limits", "voice"]
    : [];
  if (admin && can("projects:govern")) sections.push("deletions");
  const pages = linked.flatMap((item): Place[] => {
    const id = LINKED[item.route.page];
    const label = id ? nav[id] : undefined;
    return id && typeof label === "string" && can(item.permission)
      ? [{ id, label, route: item.route }]
      : [];
  });
  const groups: SettingsGroup[] = [
    {
      id: "you",
      title: nav.yourSettings,
      items: [
        section("profile"),
        section("notifications"),
        section("appearance"),
        { id: "plugins", label: nav.plugins, route: { page: "connections" } },
      ],
    },
    {
      id: "workspace",
      title: nav.workspaceSettings,
      items: [
        ...sections.map(section),
        ...(can("clients:write")
          ? [
              {
                id: "apps",
                label: nav.apps,
                route: { page: "connections", scope: "apps" } as Route,
              },
            ]
          : []),
        ...pages,
      ],
    },
  ];
  return groups.filter((group) => group.items.length > 0);
}

/**
 * Every place the person may open, once each: the sidebar's, the Agents
 * hub's tabs, then the settings list, in that order.
 */
export function goToPlaces(
  can: (permission: string) => boolean,
  roles: readonly string[] = [],
): Place[] {
  const seen = new Set<string>();
  return [
    ...sidebarPlaces(can),
    ...hubTabs("agents", { page: "new" }, can).map((tab) => ({
      id: TAB_IDS[tab.route.page] ?? tab.route.page,
      label: tab.label,
      route: tab.route,
    })),
    ...settingsGroups(can, roles).flatMap((group) => group.items),
  ].filter((place) => {
    const to = href(place.route);
    if (seen.has(to)) return false;
    seen.add(to);
    return true;
  });
}

export interface SearchAction {
  id: "new-session" | "new-agent" | "shortcuts";
  label: string;
  /** Where the action goes, when it is a place. */
  route?: Route;
  /** Its keys, from the one registry (shortcuts.ts). */
  shortcut?: ShortcutId;
}

/** What search offers to do, for someone who may do each. */
export function searchActions(
  can: (permission: string) => boolean,
  { shortcuts = false }: { shortcuts?: boolean } = {},
): SearchAction[] {
  const nav = defaultCopy.navigation;
  const actions: SearchAction[] = [];
  if (can("runs:write"))
    actions.push({ id: "new-session", label: nav.newSession, route: { page: "new" } });
  if (can("agents:write"))
    actions.push({ id: "new-agent", label: nav.newAgent, route: { page: "agent-create" } });
  if (shortcuts) actions.push({ id: "shortcuts", label: nav.shortcuts, shortcut: "shortcuts" });
  return actions;
}

/** Whether every word typed is in the name. An empty query finds nothing. */
export function found(query: string, name: string): boolean {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const hay = name.toLowerCase();
  return words.length > 0 && words.every((word) => hay.includes(word));
}
