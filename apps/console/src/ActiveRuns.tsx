import { defaultCopy } from "@humagen/components";
import { allTools, foldAll, type ResponseState, type ResponseTool } from "@humagen/core";
import { ChevronRightIcon } from "@humagen/renderweb";
import { useEffect, useRef, useState } from "react";
import { type Run, turnOf } from "./adapter.ts";
import type { ThreadAsk } from "./api.ts";
import { agentShown } from "./branding.ts";
import { defaultTraceLoader, followTraces, readTrace, traceEvents } from "./responseSource.ts";
import { AgentMark } from "./ui.tsx";

const words = defaultCopy.conversation.activeRuns;
type Status = keyof typeof words.status;

interface ActiveRun {
  id: string;
  root: string;
  agent: string;
  task: string;
  status: Status;
  question?: string;
  tool?: string;
  hasDecision?: boolean;
}

const priority: Record<Status, number> = {
  approval: 0,
  input: 1,
  working: 2,
  queued: 3,
  waiting: 4,
};
const live = (run: Run) =>
  run.status === "running" || run.status === "accepted" || run.status === "parked";

function rootRow(run: Run, asks?: ThreadAsk[]): ActiveRun {
  const interrupts = turnOf(run).interrupts;
  const approval = interrupts.find(
    (i) =>
      i.type === "approval" &&
      i.decision.kind === "pending" &&
      !asks?.some((ask) => ask.question === i.id && !ask.yours),
  );
  const question = interrupts.find(
    (i) =>
      i.type === "clarification" &&
      i.answer.kind === "pending" &&
      !asks?.some((ask) => ask.question === i.id && !ask.yours),
  );
  const status = approval
    ? "approval"
    : question
      ? "input"
      : run.status === "parked"
        ? "waiting"
        : run.status === "accepted"
          ? "queued"
          : "working";
  return {
    id: run.id,
    root: run.id,
    agent: run.agent,
    task:
      approval?.type === "approval"
        ? approval.summary
        : question?.type === "clarification"
          ? question.question
          : run.text,
    status,
    question: approval?.id ?? question?.id,
    hasDecision: !!(approval ?? question),
  };
}

function ownWait(call: ResponseTool, status: "awaiting_approval" | "awaiting_input") {
  return call.content.find(
    (part): part is ResponseTool =>
      part.type === "tool" && part.kind !== "agent" && !part.hidden && part.status === status,
  );
}

function callRows(root: string, state: ResponseState): ActiveRun[] {
  return allTools(state).flatMap((call) => {
    if (call.hidden || call.kind !== "agent" || !call.agent || !call.runId) return [];
    if (
      call.status === "done" ||
      call.status === "error" ||
      call.status === "stopped" ||
      call.status === "denied"
    )
      return [];
    const approval = ownWait(call, "awaiting_approval");
    const input = ownWait(call, "awaiting_input");
    const status = approval
      ? "approval"
      : input
        ? "input"
        : call.status === "running"
          ? "working"
          : call.status === "queued"
            ? "queued"
            : "waiting";
    return [
      {
        id: call.runId,
        root,
        agent: call.agent,
        task:
          approval?.question?.prompt ||
          input?.question?.prompt ||
          call.title ||
          call.progress ||
          "",
        status,
        tool: approval?.id ?? input?.id,
        hasDecision: !!(approval ?? input)?.question,
      },
    ];
  });
}

function reveal(root: ParentNode | null, row: ActiveRun) {
  const turn = root?.querySelector<HTMLElement>(`[data-turn-id="${CSS.escape(row.root)}"]`);
  if (!turn) return;
  const call =
    row.root !== row.id
      ? turn.querySelector<HTMLElement>(`[data-call-run="${CSS.escape(row.id)}"]`)
      : undefined;
  const card = row.tool
    ? (call?.querySelector<HTMLElement>(`[data-run-question="${CSS.escape(row.tool)}"]`) ??
      call?.querySelector<HTMLElement>(`[data-tool="${CSS.escape(row.tool)}"]`))
    : row.question
      ? turn.querySelector<HTMLElement>(
          `[data-aui-block-id^="approval:${CSS.escape(row.question)}:r"], ` +
            `[data-aui-block-id="clarification:${CSS.escape(row.question)}"], ` +
            `[data-aui-block-id="batch:${CSS.escape(row.root)}:actions"]`,
        )
      : undefined;
  const target = card ?? call ?? turn;
  const log = target.closest<HTMLElement>('[role="log"]');
  const dock = root?.querySelector<HTMLElement>('[data-layer="composer-dock"]');
  if (log && dock) {
    // Leave room for Jump to latest, which can appear when this moves the log.
    const logTop = log.getBoundingClientRect().top;
    const visible = dock.getBoundingClientRect().top - logTop - 48;
    const box = target.getBoundingClientRect();
    const offset = Math.max(8, (visible - box.height) / 2);
    log.scrollTo({ top: log.scrollTop + box.top - logTop - offset, behavior: "auto" });
  } else {
    target.scrollIntoView?.({ block: "center" });
  }
  // The existing controls keep their tab order. The card itself takes programmatic focus.
  target.tabIndex = -1;
  target.focus({ preventScroll: true });
}

/** The work still open in this conversation, immediately before the person writes. */
export function ActiveRuns({
  runs,
  asks,
  decisionTarget,
}: {
  runs: Run[];
  asks?: ReadonlyMap<string, ThreadAsk[]>;
  decisionTarget?: (node: HTMLElement | null) => void;
}) {
  const active = runs.filter(live);
  const key = active.map((run) => `${run.id}:${run.status}`).join("|");
  const [calls, setCalls] = useState<Map<string, readonly ActiveRun[]>>(() => new Map());
  // biome-ignore lint/correctness/useExhaustiveDependencies: only the run ids and states change which traces to follow.
  useEffect(() => {
    if (!active.length) return;
    let current = true;
    const read = () =>
      Promise.all(
        active.map(async (run) => {
          try {
            const trace = await readTrace(run);
            return [run.id, callRows(run.id, foldAll(traceEvents(trace)))] as const;
          } catch {
            return [run.id, []] as const;
          }
        }),
      ).then((rows) => {
        if (current) setCalls(new Map<string, readonly ActiveRun[]>(rows));
      });
    void read();
    const thread = active[0]?.thread;
    const follow = defaultTraceLoader.follow;
    const stop = thread && follow ? followTraces(thread, () => true, read, follow) : undefined;
    return () => {
      current = false;
      stop?.();
    };
  }, [key]);

  const rows = new Map(active.map((run) => [run.id, rootRow(run, asks?.get(run.id))]));
  for (const run of active)
    for (const call of calls.get(run.id) ?? []) if (!rows.has(call.id)) rows.set(call.id, call);
  if (!rows.size && !decisionTarget) return null;
  const ordered = [...rows.values()]
    .filter((row) => !decisionTarget || !row.hasDecision)
    .sort((a, b) => priority[a.status] - priority[b.status]);
  return (
    <section className="min-w-0 rounded-aui-lg border border-aui-border bg-aui-bg px-2 py-1 [&:not(:has(li,[data-composer-decision]))]:hidden">
      {ordered.length > 0 && (
        <>
          <p className="px-2 pt-1 font-medium text-aui-xs text-aui-muted">{words.label}</p>
          <ul
            aria-label={words.label}
            className="aui-scroll max-h-[min(26dvh,12rem)] overflow-y-auto"
          >
            {ordered.map((row) => {
              const agent = agentShown(row.agent);
              return (
                <li key={row.id}>
                  <button
                    type="button"
                    onClick={(event) => reveal(event.currentTarget.closest("[data-docked]"), row)}
                    className="grid min-h-9 w-full grid-cols-[auto_minmax(0,1fr)_auto_auto] items-center gap-x-2 rounded-aui px-2 py-1 text-left hover:bg-aui-hover focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-aui-accent pointer-coarse:min-h-11"
                  >
                    <AgentMark name={row.agent} size={16} />
                    <span className="min-w-0">
                      <span className="block truncate font-medium text-aui-xs text-aui-fg">
                        {agent}
                      </span>
                      {row.task && (
                        <span className="block truncate text-aui-xs text-aui-muted">
                          {row.task}
                        </span>
                      )}
                    </span>
                    <span
                      className={`text-aui-xs ${row.status === "approval" || row.status === "input" ? "text-aui-warn" : "text-aui-muted"}`}
                    >
                      {words.status[row.status]}
                    </span>
                    <ChevronRightIcon aria-hidden size={12} className="text-aui-muted" />
                  </button>
                </li>
              );
            })}
          </ul>
        </>
      )}
      {decisionTarget && <RunDecisions target={decisionTarget} />}
    </section>
  );
}

function RunDecisions({ target }: { target: (node: HTMLElement | null) => void }) {
  const list = useRef<HTMLElement>(null);
  const [count, setCount] = useState(0);
  useEffect(() => {
    const node = list.current;
    if (!node) return;
    target(node);
    const update = () =>
      setCount(
        Array.from(node.children).reduce(
          (total, item) => total + Number(item.getAttribute("data-composer-decision")),
          0,
        ),
      );
    const observer = new MutationObserver(update);
    observer.observe(node, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["data-composer-decision"],
    });
    update();
    return () => {
      observer.disconnect();
      target(null);
    };
  }, [target]);
  return (
    <div>
      {count > 0 && (
        <output className="flex items-center gap-2 px-2 pt-1 font-medium text-aui-xs text-aui-fg">
          {words.decisions}
          {count > 1 && <span className="text-aui-muted">{count}</span>}
        </output>
      )}
      <section
        aria-label={words.decisions}
        ref={list}
        hidden={count === 0}
        className="aui-scroll max-h-[min(34dvh,16rem)] divide-y divide-aui-border overflow-y-auto overscroll-contain max-sm:[&_[data-aui=fields]]:max-h-[4.5rem] max-sm:[&_[data-aui=fields]]:overflow-y-auto"
      />
    </div>
  );
}
