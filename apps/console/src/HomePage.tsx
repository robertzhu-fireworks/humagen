import { defaultCopy } from "@humagen/components";
import {
  HOME_NEEDS,
  type HomeModel,
  type HomeNotification,
  type HomeUpdate,
  orderNotifications,
  orderUpdates,
} from "@humagen/core";
import { ChevronDownIcon, XIcon } from "@humagen/renderweb";
import { type ReactNode, useState } from "react";
import type { Run } from "./adapter.ts";
import { ApiError, api } from "./api.ts";
import { BrandMark } from "./BrandMark.tsx";
import type { Branding } from "./branding.ts";
import { follow } from "./cards.tsx";
import { type Readiness, rereadReadiness, useReadiness } from "./readiness.ts";
import { href } from "./route.ts";
import { ago, button, primary, RowButton, Section, textAction } from "./ui.tsx";

/** The urgency word's tint, the same tones the Notifications list uses. */
const URGENCY_TINT: Partial<Record<string, string>> = {
  critical: "text-aui-bad",
  warning: "text-aui-warn",
};

export type HomeSuggestion = { thread: string; summary: string; action: string };

/** Use the latest coordinator reply in each of the reader's own conversations. */
export function coordinatorSuggestions(
  runs: readonly Run[],
  coordinator: string,
  subject: string,
): HomeSuggestion[] {
  const own = runs
    .filter(
      (run) =>
        run.agent === coordinator &&
        run.actor?.user === subject &&
        !run.parent &&
        run.origin === "api",
    )
    .sort((a, b) => b.updated_at.localeCompare(a.updated_at));
  const seen = new Set<string>();
  const suggestions: HomeSuggestion[] = [];
  for (const run of own) {
    if (!run.thread || seen.has(run.thread)) continue;
    seen.add(run.thread);
    const outcome = run.outcome;
    const action = outcome?.next_action?.trim();
    if (run.status !== "completed" || outcome?.kind !== "recommendation" || !action) continue;
    suggestions.push({ thread: run.thread, summary: outcome.summary, action });
    if (suggestions.length === 3) break;
  }
  return suggestions;
}

function SuggestedActions({
  suggestions,
  onDraft,
}: {
  suggestions: readonly HomeSuggestion[];
  onDraft: (suggestion: HomeSuggestion) => void;
}) {
  const first = suggestions[0];
  if (!first) return null;
  const copy = defaultCopy.home;
  return (
    <details className="group w-full max-w-lg rounded-aui-lg border border-aui-border bg-aui-surface text-left">
      <summary className="list-none cursor-pointer rounded-aui-lg px-4 py-3 text-aui-sm focus-visible:outline-2 focus-visible:outline-aui-accent [&::-webkit-details-marker]:hidden">
        <span className="flex items-center justify-between gap-2">
          {copy.suggestedActions}
          <ChevronDownIcon
            size={16}
            aria-hidden
            className="shrink-0 text-aui-muted group-open:rotate-180"
          />
        </span>
        <span className="block truncate pt-1 text-aui-muted group-open:hidden">{first.action}</span>
      </summary>
      <ul className="divide-y divide-aui-border border-aui-border border-t">
        {suggestions.map((suggestion) => (
          <li key={suggestion.thread} className="flex min-w-0 flex-col items-start gap-2 p-4">
            <p className="w-full break-words font-medium text-aui-sm">{suggestion.action}</p>
            <p className="w-full break-words text-aui-xs text-aui-muted">{suggestion.summary}</p>
            <button
              type="button"
              className={`${button} pointer-coarse:min-h-11`}
              onClick={() => onDraft(suggestion)}
            >
              {copy.draftAction}
            </button>
          </li>
        ))}
      </ul>
    </details>
  );
}

/**
 * In the composer's place while agents cannot answer: one title and one
 * action. Set Up opens the page that fixes it for someone who may fix it
 * there; anyone else may Tell an Admin, once a day, and is told once it is
 * done. It is still: it waits on a person.
 */
function NotReady({ ready }: { ready: Readiness }) {
  const tell = defaultCopy.supervision.fix;
  const [state, setState] = useState<"busy" | "told" | "failed">();
  return (
    <div className="flex flex-col items-center gap-3 px-6 text-center">
      <p className="font-medium text-aui-base text-aui-fg">{defaultCopy.home.notReady}</p>
      {ready.fix ? (
        <a href={href(ready.fix)} onClick={(event) => follow(event)} className={primary}>
          {defaultCopy.home.setUp}
        </a>
      ) : state === "told" ? (
        <output className="text-aui-sm text-aui-muted">{tell.told}</output>
      ) : (
        <>
          <button
            type="button"
            className={button}
            disabled={state === "busy"}
            onClick={() => {
              setState("busy");
              api.tellAdmin().then(
                () => setState("told"),
                (error) => {
                  // 409: they can answer by now. Read it again, and the composer comes back.
                  const answers = error instanceof ApiError && error.status === 409;
                  if (answers) void rereadReadiness(true);
                  setState(answers ? undefined : "failed");
                },
              );
            }}
          >
            {tell.tellAdmin}
          </button>
          {state === "failed" && (
            <p role="alert" className="text-aui-bad text-aui-xs">
              {tell.tellFailed}
            </p>
          )}
        </>
      )}
    </div>
  );
}

/**
 * Before the first message, the prompt is the page. Chat owns its controls and submission.
 *
 * The headline mark is the product at rest: Humagen's mark, in the brand's
 * own ink, makes one small hop about every 7 seconds, and it thinks from
 * Send until the conversation opens (`sending`). It is the one thing on Home
 * that moves while Home waits on the person, by the owner's exception
 * (DES-094). A workspace's own logo is still, and so is reduced motion.
 */
export function HomePage({
  greeting,
  branding,
  sending = false,
  canRun,
  hasAgents,
  banner,
  below,
  suggestions = [],
  onSuggestion,
  children,
}: {
  banner?: HomeAnnouncement;
  greeting: string;
  branding?: Branding;
  /** A first message is on its way: the mark thinks until its conversation opens. */
  sending?: boolean;
  canRun: boolean;
  hasAgents: boolean;
  /** Optional project and artifact shortcuts under the prompt. */
  below?: ReactNode;
  suggestions?: readonly HomeSuggestion[];
  onSuggestion?: (suggestion: HomeSuggestion) => void;
  children: ReactNode;
}) {
  // Agents cannot answer yet: the composer's slot says so instead (RFC 0019).
  const ready = useReadiness();
  return (
    <section
      aria-label="New session"
      className="humagen-home aui-scroll humagen-fade relative min-h-0 flex-1 overflow-y-auto"
    >
      <div className="humagen-home-layout mx-auto flex w-full max-w-2xl flex-col md:max-w-3xl">
        <div className="humagen-home-stage">
          {banner && <AnnouncementBanner announcement={banner} />}
          <div className="humagen-home-greeting flex flex-col items-center justify-center gap-4 px-4 pb-7">
            {branding && (
              <span aria-hidden className="flex shrink-0 text-aui-fg">
                <BrandMark branding={branding} size={44} motion={sending ? "thinking" : "idle"} />
              </span>
            )}
            <h1 className="humagen-display text-balance text-center text-[clamp(1.5rem,3vw,2.25rem)] font-medium leading-tight text-aui-fg">
              {greeting}
            </h1>
            {canRun && onSuggestion && (
              <SuggestedActions suggestions={suggestions} onDraft={onSuggestion} />
            )}
          </div>
          <div className="humagen-home-prompt">
            {!canRun ? (
              <p className="px-6 text-center text-aui-sm text-aui-muted">
                You do not have permission to start conversations in this workspace.
              </p>
            ) : ready?.ok === false ? (
              <NotReady ready={ready} />
            ) : !hasAgents ? (
              <p className="px-6 text-center text-aui-sm text-aui-muted">
                An agent needs to be configured before you can start a conversation.
              </p>
            ) : (
              children
            )}
          </div>
        </div>
        {below && <div className="max-md:pb-6">{below}</div>}
      </div>
    </section>
  );
}

/** Something Home reads from the server: not read yet, could not be read, or read. */
export type Loaded<T> = { state: "loading" } | { state: "failed" } | { state: "ready"; value: T };

/**
 * Under the chat bar, two boxes from the shared Home model: Needs you (the
 * newest few things waiting on the person, from whom, with how many there are
 * in all) and What's new (announcements in their projects, unread marked,
 * where each was posted). Every row opens where it lives. A box with nothing
 * in it says so; a person with nothing in either is told what Home is for, in
 * one box. A box left out is one the person may not read. Nothing in these
 * boxes moves: they wait on the person. The one thing on Home that moves is
 * its headline mark (`HomePage`).
 */
export function HomeBoxes({
  notifications,
  updates,
  onOpen,
  onInbox,
  onUpdate,
  onUpdates,
}: {
  /** Whether the person can start a conversation above, which the welcome tells them to. */
  canStart?: boolean;
  notifications?: Loaded<HomeModel["notifications"]>;
  updates?: Loaded<NonNullable<HomeModel["updates"]>>;
  onOpen: (item: HomeNotification) => void;
  onInbox: () => void;
  onUpdate: (update: HomeUpdate) => void;
  onUpdates: () => void;
}) {
  const copy = defaultCopy;
  const c = copy.home;
  if (!notifications && !updates) return null;
  const items =
    notifications?.state === "ready"
      ? orderNotifications(notifications.value.items).slice(0, HOME_NEEDS)
      : [];
  const total =
    notifications?.state === "ready"
      ? Math.max(notifications.value.inbox?.total ?? 0, notifications.value.items.length)
      : 0;
  const news = updates?.state === "ready" ? orderUpdates(updates.value) : [];
  const marked = news.some((u) => u.unread);
  const ready = (l?: Loaded<unknown>) => l === undefined || l.state === "ready";
  const column = "mx-auto w-full max-w-4xl px-4 pt-8";
  if (ready(notifications) && ready(updates) && total === 0 && news.length === 0) return null;

  const quiet = "px-2 text-aui-sm text-aui-muted";
  const state = (l: Loaded<unknown>, failed: string, empty: string, shown: number) =>
    l.state === "loading" ? (
      <p role="status" className={quiet}>
        {c.loading}
      </p>
    ) : l.state === "failed" ? (
      <p className={quiet}>{failed}</p>
    ) : shown === 0 ? (
      <p className={quiet}>{empty}</p>
    ) : null;
  return (
    <div className={`${column} grid items-start gap-4 md:grid-cols-2`}>
      {notifications && (
        <Section
          box
          title={c.needsYou}
          count={total}
          actions={
            <button type="button" onClick={onInbox} className={textAction}>
              {c.openInbox}
            </button>
          }
        >
          {state(notifications, c.needsFailed, c.nothingWaiting, items.length) ?? (
            <ul className="-mx-2 flex flex-col">
              {items.map((n) => (
                <li key={`${n.kind}:${n.id}`}>
                  <RowButton
                    onClick={() => onOpen(n)}
                    title={
                      <>
                        <span className="font-medium">{n.from}</span> {n.summary}
                      </>
                    }
                    detail={
                      n.severity || n.at ? (
                        <>
                          {n.severity && c.urgency[n.severity] && (
                            // Said in words first; the tint matches the Notifications list.
                            <span className={`font-medium ${URGENCY_TINT[n.severity] ?? ""}`}>
                              {c.urgency[n.severity]}
                            </span>
                          )}
                          {n.severity && c.urgency[n.severity] && n.at && " "}
                          {n.at && ago(n.at)}
                        </>
                      ) : undefined
                    }
                  />
                </li>
              ))}
            </ul>
          )}
        </Section>
      )}
      {updates && (
        <Section
          box
          title={c.whatsNew}
          actions={
            <button type="button" onClick={onUpdates} className={textAction}>
              {c.seeAll}
            </button>
          }
        >
          {state(updates, c.newsFailed, c.nothingNew, news.length) ?? (
            <ul className="-mx-2 flex flex-col">
              {news.map((u) => (
                <li key={u.id}>
                  <RowButton
                    onClick={() => onUpdate(u)}
                    // The mark's column is kept only when some row is marked, so the rows line up either way.
                    lead={
                      marked ? (
                        u.unread ? (
                          <span aria-hidden className="size-1.5 rounded-full bg-aui-accent" />
                        ) : null
                      ) : undefined
                    }
                    title={
                      <>
                        {u.unread && <span className="sr-only">{copy.mailbox.unread}: </span>}
                        <span className={u.unread ? "font-medium" : undefined}>{u.subject}</span>
                      </>
                    }
                    detail={[copy.announcements.postedIn(u.projectTitle), u.at ? ago(u.at) : null]
                      .filter(Boolean)
                      .join(" ")}
                  />
                </li>
              ))}
            </ul>
          )}
        </Section>
      )}
    </div>
  );
}

/** A retained inbox announcement with that reader's own read/hide actions. */
export interface HomeAnnouncement {
  id: string;
  source: string;
  title: string;
  text: string;
  unread: boolean;
  busy?: boolean;
  onRead: () => void;
  onHide: () => void;
  onOpen?: () => void;
}
/**
 * A company announcement on Home: one quiet card at the top of the page,
 * its title, a link to open it, and X to hide it for the reader. It sits
 * over the page's top edge, so the greeting and prompt never move for it.
 */
export function AnnouncementBanner({ announcement: a }: { announcement: HomeAnnouncement }) {
  const c = defaultCopy.home.banner;
  return (
    <section
      aria-label={c.label}
      className="absolute inset-x-0 top-16 z-10 mx-auto flex w-[calc(100%_-_2rem)] max-w-xl items-center gap-3 rounded-aui-lg bg-aui-hover/70 py-1.5 pr-1.5 pl-4 text-aui-sm md:top-4"
    >
      <p className="min-w-0 flex-1 truncate text-aui-fg">{a.title}</p>
      {a.onOpen && (
        <button
          type="button"
          onClick={a.onOpen}
          className="shrink-0 rounded-aui-sm text-aui-xs text-aui-muted underline underline-offset-4 hover:text-aui-fg focus-visible:outline-2 focus-visible:outline-aui-accent"
        >
          {c.open}
        </button>
      )}
      <button
        type="button"
        aria-label={c.hide}
        title={c.hide}
        disabled={a.busy}
        onClick={() => {
          if (!a.busy) a.onHide();
        }}
        className="inline-flex size-8 pointer-coarse:size-11 shrink-0 items-center justify-center rounded-aui text-aui-muted hover:bg-aui-hover hover:text-aui-fg focus-visible:outline-2 focus-visible:outline-aui-accent disabled:opacity-50"
      >
        <XIcon size={14} aria-hidden="true" />
      </button>
    </section>
  );
}
