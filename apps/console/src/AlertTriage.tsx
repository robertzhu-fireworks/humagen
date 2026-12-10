import { defaultCopy } from "@humagen/components";
import { useState } from "react";
import type { AlertTriage } from "../../../packages/client/src/generated/types.ts";
import { Pill, Reference, type Tone } from "./cards.tsx";
import { Problem, textAction } from "./ui.tsx";

const words = defaultCopy.attention.triage;

/** How a suggested severity is drawn: only Critical is red, as only Urgent is. */
const triageTone: Record<AlertTriage["severity"], Tone> = {
  critical: "bad",
  warning: "warn",
  info: "neutral",
};

/** The alert priority a triage's severity suggests, as the server sets it on Use This Priority. */
export const triagePriority: Record<AlertTriage["severity"], "urgent" | "normal" | "low"> = {
  critical: "urgent",
  warning: "normal",
  info: "low",
};

const priorityWords: Record<"urgent" | "normal" | "low", string> = {
  urgent: "Urgent",
  normal: "Normal",
  low: "Low",
};

/**
 * What the rules, or the workspace's triage agent, suggest about one alert,
 * opened under its row: the probable cause, the next step and related alerts.
 * It is a suggestion: nothing here acts on the alert.
 */
export function TriageDetail({
  id,
  title,
  triage,
  related,
  priority,
  onJudge,
}: {
  /** The alert's id, so the panel can be named by its row. */
  id: string;
  /** The alert's title, which describes the verdict buttons: each alert's are told apart. */
  title?: string;
  triage: AlertTriage;
  /** Where a related alert opens. */
  related: (id: string) => { href: string; open: () => void };
  /** The alert's own priority now. */
  priority?: "urgent" | "normal" | "low";
  /** Use This Priority, or Not Right; left out for a reader who may not change the alert. */
  onJudge?: (verdict: "applied" | "wrong") => Promise<unknown>;
}) {
  const by = triage.source === "agent" ? triage.agent : undefined;
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const suggested = triagePriority[triage.severity];
  const judge = (verdict: "applied" | "wrong") => {
    if (!onJudge) return;
    setBusy(true);
    setFailed(false);
    onJudge(verdict)
      .catch(() => setFailed(true))
      .finally(() => setBusy(false));
  };
  // Judged once: the panel says what was said. A triage still waiting on its agent is not judged.
  const canJudge = !!onJudge && !triage.pending && !triage.verdict;
  const about = title ? `triage-${id}-about` : undefined;
  return (
    <section
      id={`triage-${id}`}
      aria-label={words.label}
      className="flex min-w-0 flex-col gap-3 rounded-aui border border-aui-border bg-aui-bg px-3 py-3 text-aui-sm"
    >
      <header className="flex min-w-0 flex-wrap items-center gap-2">
        <span className="font-medium text-aui-fg">{words.label}</span>
        <Pill tone={triageTone[triage.severity]}>{words.severity[triage.severity]}</Pill>
        <span className="min-w-0 truncate text-aui-xs text-aui-muted">{words.by(by)}</span>
      </header>
      {triage.pending && triage.agent && (
        <p className="text-aui-xs text-aui-muted">{words.pending(triage.agent)}</p>
      )}
      <dl className="grid min-w-0 grid-cols-1 gap-x-4 gap-y-1 sm:grid-cols-[8rem_minmax(0,1fr)]">
        <dt className="text-aui-xs text-aui-muted">{words.cause}</dt>
        <dd className="min-w-0 break-words text-aui-fg">{triage.cause}</dd>
        <dt className="pt-2 text-aui-xs text-aui-muted sm:pt-0">{words.next}</dt>
        <dd className="min-w-0 break-words text-aui-fg">{triage.next_step}</dd>
        {!!triage.related?.length && (
          <>
            <dt className="pt-2 text-aui-xs text-aui-muted sm:pt-0">{words.related}</dt>
            <dd className="flex min-w-0 flex-wrap gap-1.5">
              {triage.related.map((r) => {
                const to = related(r.id);
                return (
                  <Reference
                    key={r.id}
                    label={r.title || r.id}
                    title={`${r.id}: ${r.title}`}
                    href={to.href}
                    onOpen={to.open}
                  />
                );
              })}
            </dd>
          </>
        )}
      </dl>
      {triage.note && <p className="text-aui-xs text-aui-muted">{triage.note}</p>}
      {triage.verdict === "applied" && (
        <p className="text-aui-xs text-aui-muted">{words.applied(priorityWords[suggested])}</p>
      )}
      {triage.verdict === "wrong" && <p className="text-aui-xs text-aui-muted">{words.wrong}</p>}
      {canJudge && (
        <div className="flex flex-wrap items-center gap-4">
          {about && (
            <span id={about} hidden>
              {title}
            </span>
          )}
          {/* Controls are text, not boxes, as the triage only suggests. */}
          {priority !== suggested && (
            <button
              type="button"
              className={textAction}
              aria-describedby={about}
              disabled={busy}
              onClick={() => judge("applied")}
            >
              {words.usePriority}
            </button>
          )}
          <button
            type="button"
            className={textAction}
            aria-describedby={about}
            disabled={busy}
            onClick={() => judge("wrong")}
          >
            {words.notRight}
          </button>
        </div>
      )}
      {failed && <Problem message={words.judgeFailed} />}
    </section>
  );
}
