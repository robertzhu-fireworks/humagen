import { defaultCopy } from "@humagen/components";
import { CheckCircleIcon, CircleIcon } from "@humagen/renderweb";
import { Sheet, SheetContent, SheetHeader, SheetTitle } from "@humagen/renderweb/ui/sheet";
import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import {
  type AgentReadiness,
  ApiError,
  api,
  type Client,
  coworking,
  type Me,
  type ModelProviderChoice,
  type Policy,
  type Preferences,
  type StorePackage,
} from "./api.ts";
import { agentShown, titled } from "./branding.ts";
import { follow, Pill } from "./cards.tsx";
import { knowReadiness } from "./readiness.ts";
import { href, type Route } from "./route.ts";
import { noteSetupOpen } from "./settingsLinks.tsx";
import {
  button,
  dollars,
  MoreMenu,
  type PageAction,
  Problem,
  pageTitle,
  primary,
  SkeletonRows,
} from "./ui.tsx";

const words = defaultCopy.workspaceSetup;

/** The tip a skipped row is kept under, in the person's own marks (`pkg/marks`). */
const skipTip = (key: string) => `setup.${key}`;

/** A row's one action: quiet text, no underline, a full hit area on touch, as the project's Setup draws it. */
const quietAction =
  "inline-flex min-h-8 pointer-coarse:min-h-11 items-center rounded-aui px-2 -mr-2 text-aui-sm text-aui-muted transition-colors group-hover:text-aui-fg hover:text-aui-fg focus-visible:outline-2 focus-visible:outline-aui-accent motion-reduce:transition-none";
/** The whole row is the action's target. */
const rowTarget = "after:absolute after:inset-0 after:content-['']";

/**
 * One thing a new workspace needs, worked out from the workspace as it is:
 * done or not, with no record of its own. Its action opens the page that
 * does it, or a sheet beside the page.
 */
interface SetupItem {
  key: string;
  title: string;
  /** What it holds or why not, in a few words, or a Pill. */
  state: ReactNode;
  done: boolean;
  action?: { text: string; to?: Route; sheet?: (close: () => void) => ReactNode };
}

/**
 * One row, drawn as the project page's `SetupRow` (Projects.tsx): a mark that
 * says whether it is done, its name, a muted line on how it stands, and its
 * one action at the right. A row still open keeps Skip in its ⋯.
 */
function SetupRow({
  item,
  skipped,
  menu,
}: {
  item: SetupItem;
  skipped: boolean;
  menu?: PageAction[];
}) {
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const id = useId();
  const { action } = item;
  return (
    <li
      aria-labelledby={id}
      data-setup={item.key}
      data-done={String(item.done)}
      className="group relative flex min-h-12 min-w-0 items-center gap-3 py-2"
    >
      <span
        aria-hidden
        className={`inline-flex shrink-0 ${item.done ? "text-aui-accent" : "text-aui-muted"}`}
      >
        {item.done ? <CheckCircleIcon size={16} /> : <CircleIcon size={16} />}
      </span>
      <span className="flex min-w-0 flex-1 items-baseline gap-2">
        <span id={id} className="shrink-0 text-aui-sm text-aui-fg">
          {item.title}
        </span>
        <span className="sr-only">{item.done ? words.done : words.notDone}</span>
        <span
          className="min-w-0 truncate text-aui-xs text-aui-muted"
          title={typeof item.state === "string" ? item.state : undefined}
        >
          {skipped && !item.done ? words.skipped : item.state}
        </span>
      </span>
      {action?.to && (
        <a
          href={href(action.to)}
          onClick={(event) => follow(event)}
          className={`${quietAction} shrink-0 ${rowTarget}`}
        >
          {action.text}
        </a>
      )}
      {action?.sheet && (
        <>
          <button
            ref={opener}
            type="button"
            className={`${quietAction} shrink-0 ${rowTarget}`}
            onClick={() => setOpen(true)}
          >
            {action.text}
          </button>
          <Sheet open={open} onOpenChange={(next) => !next && setOpen(false)}>
            <SheetContent
              aria-describedby={undefined}
              onCloseAutoFocus={(event) => {
                if (opener.current?.isConnected) {
                  event.preventDefault();
                  opener.current.focus();
                }
              }}
            >
              <SheetHeader>
                <SheetTitle className="text-aui-base">{action.text}</SheetTitle>
              </SheetHeader>
              {open && action.sheet(() => setOpen(false))}
            </SheetContent>
          </Sheet>
        </>
      )}
      {menu && (
        // Above the row's own target, which covers the rest of it.
        <span className="relative z-10 shrink-0">
          <MoreMenu label={words.more(item.title)} items={menu} />
        </span>
      )}
    </li>
  );
}

/** Install Core, asked first: each of its agents and the tools it is granted. */
function InstallCore({
  core,
  onCancel,
  onInstalled,
}: {
  core: StorePackage;
  onCancel: () => void;
  onInstalled: (pkg: StorePackage) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string | null>(null);
  return (
    <div className="flex min-w-0 flex-col gap-4">
      <h3 className="text-aui-xs text-aui-muted">{defaultCopy.agentStore.uses}</h3>
      <ul className="flex flex-col gap-3">
        {core.agents.map((agent) => (
          <li key={agent.name} className="flex min-w-0 flex-col gap-0.5">
            <span className="font-medium text-aui-sm text-aui-fg">{agentShown(agent.name)}</span>
            <span className="break-words text-aui-xs text-aui-muted">
              {words.core.tools(agent.tools)}
            </span>
          </li>
        ))}
      </ul>
      <Problem message={problem} />
      <div className="flex flex-wrap justify-end gap-2">
        <button type="button" className={button} disabled={busy} onClick={onCancel}>
          {words.core.cancel}
        </button>
        <button
          type="button"
          className={primary}
          disabled={busy}
          onClick={() => {
            setBusy(true);
            setProblem(null);
            api.installStorePackage(core.name).then(
              (out) => onInstalled(out.package),
              (error) => {
                setBusy(false);
                setProblem(error instanceof ApiError ? error.message : words.core.failed);
              },
            );
          }}
        >
          {busy ? words.core.installing : words.core.install}
        </button>
      </div>
    </div>
  );
}

/** A read for one row: undefined while it is read, null when it cannot be, which leaves the row out. */
function useRead<T>(
  read: () => Promise<T>,
  allowed: boolean,
): [T | null | undefined, (v: T) => void] {
  const [value, setValue] = useState<T | null | undefined>(allowed ? undefined : null);
  // biome-ignore lint/correctness/useExhaustiveDependencies: read once, as the section opens
  useEffect(() => {
    if (!allowed) return;
    let live = true;
    read().then(
      (v) => live && setValue(v),
      () => live && setValue(null),
    );
    return () => {
      live = false;
    };
  }, []);
  return [value, setValue];
}

const PRIORITIES = ["urgent", "normal", "low", "approval", "clarification"] as const;

/** How a provider is named on its row: Anthropic, OpenAI and Google by their own names. */
const providerTitle = (name: string) =>
  ({ anthropic: "Anthropic", openai: "OpenAI", google: "Google" })[name] ?? titled(name);

/**
 * Workspace settings > Set up (RFC 0019): what a new workspace still needs,
 * each row worked out from the workspace as it is. A row is done or not; one
 * that is not keeps Skip in its ⋯, kept in the person's own tips. Workspace
 * settings opens here while a row is open (settingsLinks.tsx).
 */
export function WorkspaceSetup({ me, onAgentsChanged }: { me: Me; onAgentsChanged?: () => void }) {
  const can = (p: string) => me.permissions.includes(p);
  const [ready] = useRead<AgentReadiness | null>(
    () =>
      api.me().then((fresh) => {
        knowReadiness(fresh);
        return fresh.ready ?? null;
      }),
    true,
  );
  const [providers] = useRead<ModelProviderChoice[]>(api.modelProviders, can("agents:read"));
  const [packages, setPackages] = useRead<StorePackage[]>(api.storePackages, can("agents:read"));
  const [policies] = useRead<Policy[]>(api.policies, can("billing:read"));
  const [prefs] = useRead<Preferences>(api.preferences, me.principal.kind === "user");
  const [clients] = useRead(() => api.clients().then((r) => r.clients), can("clients:read"));
  const [waiting] = useRead(
    () => api.peopleWaiting().then((r) => r.waiting?.length ?? 0),
    can("people:read"),
  );
  const [tips, setTips] = useRead(() => coworking.marks().then((m) => m.tips), can("runs:read"));
  const [problem, setProblem] = useState<string | null>(null);

  const items: (SetupItem | null | undefined)[] = [
    providers === undefined || ready === undefined
      ? undefined
      : (() => {
          const named = providers?.find((p) => p.declared)?.name;
          const done = ready ? ready.ok || ready.cause === "sandbox_down" : named !== undefined;
          const unreadable = ready?.cause === "key_unreadable";
          return {
            key: "provider",
            title: words.provider.title,
            done,
            state: done
              ? words.provider.answers(named ? providerTitle(named) : words.provider.title)
              : unreadable
                ? words.provider.unreadable
                : words.provider.notSet,
            action: can("clients:write")
              ? {
                  text: done || unreadable ? words.provider.change : words.provider.setUp,
                  to: { page: "settings", section: "providers" },
                }
              : undefined,
          };
        })(),
    packages &&
      (() => {
        const core = packages.find((p) => p.name === "humagen/core");
        if (!core) return null;
        return {
          key: "core",
          title: words.core.title,
          done: core.installed,
          state: core.installed ? words.core.installed : words.core.notInstalled,
          action:
            !core.installed && can("agents:write")
              ? {
                  text: words.core.install,
                  sheet: (close: () => void) => (
                    <InstallCore
                      core={core}
                      onCancel={close}
                      onInstalled={(pkg) => {
                        setPackages(packages.map((p) => (p.name === pkg.name ? pkg : p)));
                        close();
                        onAgentsChanged?.();
                      }}
                    />
                  ),
                }
              : undefined,
        };
      })(),
    policies &&
      (() => {
        const tenant = policies.find((p) => p.scope.kind === "tenant");
        const limit = tenant?.spend_limit ?? 0;
        return {
          key: "spend",
          title: words.spend.title,
          done: limit > 0,
          state:
            limit > 0 && tenant ? (
              words.spend.set(dollars(limit), tenant.period)
            ) : (
              <Pill tone="warn">{words.spend.notSet}</Pill>
            ),
          action:
            limit > 0 || !can("billing:write")
              ? undefined
              : {
                  text: words.spend.action,
                  to: { page: "settings", section: "limits", draft: "spend" },
                },
        };
      })(),
    prefs &&
      (() => {
        const p = defaultCopy.personalPreferences;
        const kinds = { ...p.priorities, ...p.events } as Record<string, string>;
        const on = PRIORITIES.flatMap((kind) => {
          const mode = prefs.personal?.notifications[kind] ?? "off";
          return mode === "off" ? [] : [`${kinds[kind]}: ${p[mode]}`];
        });
        return {
          key: "notifications",
          title: words.notifications.title,
          done: on.length > 0,
          state: on.length ? words.notifications.on(on) : words.notifications.off,
          action: {
            text: words.notifications.action,
            to: { page: "settings", section: "notifications" },
          },
        };
      })(),
    clients &&
      (() => {
        const surfaces = [...new Set(clients.map((c: Client) => c.surface))];
        return {
          key: "apps",
          title: words.apps.title,
          done: surfaces.length > 0,
          state: surfaces.length
            ? words.apps.connected(surfaces.map(defaultCopy.agentStore.surface))
            : words.apps.notConnected,
          action:
            surfaces.length === 0 && can("clients:write")
              ? { text: words.apps.action, to: { page: "connections", scope: "apps" } }
              : undefined,
        };
      })(),
    waiting === undefined || waiting === null
      ? waiting
      : {
          key: "people",
          title: words.people.title,
          done: waiting === 0,
          state: waiting ? words.people.waiting(waiting) : words.people.none,
          action: waiting
            ? {
                text: words.people.action,
                to: { page: "directory", tab: "people", view: "waiting" },
              }
            : undefined,
        },
  ];
  const reading =
    items.some((item) => item === undefined) || (tips === undefined && can("runs:read"));
  const rows = items.filter((item): item is SetupItem => !!item);
  const skipped = new Set(tips ?? []);
  const open = rows.filter((row) => !row.done && !skipped.has(skipTip(row.key)));
  const done = rows.filter((row) => row.done).length;

  // Workspace settings opens here again only while a row is open.
  useEffect(() => {
    if (!reading) noteSetupOpen(open.length > 0);
  }, [reading, open.length]);

  const skip = (key: string) => {
    setProblem(null);
    coworking.dismissTip(skipTip(key)).then(
      (marks) => setTips(marks.tips),
      (error) => setProblem(error instanceof ApiError ? error.message : null),
    );
  };

  return (
    <>
      <header className="flex flex-wrap items-baseline justify-between gap-3 pb-2">
        <h1 className={pageTitle}>{words.title}</h1>
        {!reading && rows.length > 0 && (
          <span data-progress className="text-aui-xs text-aui-muted tabular-nums">
            {words.progress(done, rows.length)}
          </span>
        )}
      </header>
      <Problem message={problem} />
      {reading ? (
        <SkeletonRows count={6} />
      ) : (
        <ul className="divide-y divide-[var(--humagen-rule)]">
          {rows.map((row) => (
            <SetupRow
              key={row.key}
              item={row}
              skipped={skipped.has(skipTip(row.key))}
              menu={
                !row.done && !skipped.has(skipTip(row.key)) && can("runs:read") && tips
                  ? [{ label: words.skip, onSelect: () => skip(row.key) }]
                  : undefined
              }
            />
          ))}
        </ul>
      )}
    </>
  );
}
