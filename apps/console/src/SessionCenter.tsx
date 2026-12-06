import { useCallback, useEffect, useRef, useState } from "react";
import { agentShown } from "./branding.ts";
import { AgentTag, ItemCard, PriorityPill, StatusPill, Tag } from "./cards.tsx";
import { type ProjectRef, readableProject } from "./projects.ts";
import { href, type Route } from "./route.ts";
import {
  type AgentSessionSummary,
  type Alert,
  alertPriority,
  attentionAlerts,
  openAlert,
  orderAlerts,
  sessionCenter,
  sessionSource,
} from "./sessionCenter.ts";
import { ago } from "./ui.tsx";

const failure = (error: unknown) =>
  error instanceof Error ? error.message : "This could not be loaded. Try again.";
/**
 * The alerts that wait on the reader, and how many. The count is asked for on
 * its own first, a small bounded read, so Home's line and the badge show it
 * without waiting for the alerts; once they are read the count is theirs.
 */
export function useSessionAttention(canRead: boolean, tick: unknown) {
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [count, setCount] = useState(0);
  const request = useRef(0);
  // Whether the alerts have been read: until then the count comes by itself.
  const listed = useRef(false);
  const [problem, setProblem] = useState<string>();
  const refresh = useCallback(() => {
    const generation = ++request.current;
    if (!canRead) {
      setAlerts([]);
      setCount(0);
      return;
    }
    if (!listed.current)
      sessionCenter.waiting().then(
        (n) => {
          if (generation === request.current && !listed.current) setCount(n);
        },
        () => {},
      );
    sessionCenter.alerts({ mine: "true", state: "open" }).then(
      (rows) => {
        if (generation !== request.current) return;
        const mine = orderAlerts(rows.filter((a) => !!a.session));
        listed.current = true;
        setAlerts(mine);
        setCount(attentionAlerts(mine).length);
        setProblem(undefined);
      },
      (e) => {
        if (generation === request.current) setProblem(failure(e));
      },
    );
  }, [canRead]);
  useEffect(() => {
    refresh();
    const timer = window.setInterval(refresh, 30_000);
    return () => {
      request.current++;
      window.clearInterval(timer);
    };
  }, [refresh, tick]);
  return { alerts, problem, refresh, count };
}
export function AlertMark({ alert }: { alert: Alert }) {
  return <PriorityPill priority={alertPriority(alert)} />;
}
/**
 * One session a person started, as a card. What its agents did is inside it,
 * under each response, so the card opens it and lists nothing beneath.
 */
export function SessionRow({
  session,
  go,
  alerts = [],
  projects = [],
  workspaceName,
}: {
  projects?: ProjectRef[];
  workspaceName?: string;
  session: AgentSessionSummary;
  go: (route: Route) => void;
  alerts?: Alert[];
}) {
  const attention = orderAlerts(alerts.filter((a) => a.session === session.id && openAlert(a)))[0];
  return (
    <li className="min-w-0">
      <ItemCard
        title={session.title || agentShown(session.agent)}
        href={href({ page: "conversation", id: session.id })}
        time={<time dateTime={session.updated_at}>{ago(session.updated_at)}</time>}
        onOpen={() => go({ page: "conversation", id: session.id })}
        facts={
          <>
            <StatusPill status={session.status} />
            {attention && <AlertMark alert={attention} />}
            <AgentTag name={session.agent} />
            <Tag>{readableProject(session.project, projects, workspaceName)}</Tag>
            <Tag>{sessionSource(session)}</Tag>
          </>
        }
      />
    </li>
  );
}
/**
 * Home is the greeting and the chat bar, with nothing listed under it:
 * projects, artifacts and sessions are each one entry of the menu. This draws
 * nothing. It reads only whether the person has started anything yet, which
 * decides the starters above the bar.
 */
export function HomeStarted({
  tick,
  onHasSessions,
}: {
  tick: unknown;
  onHasSessions: (has: boolean) => void;
}) {
  // biome-ignore lint/correctness/useExhaustiveDependencies: tick asks for a fresh read
  useEffect(() => {
    let live = true;
    sessionCenter.sessions({ roots: "true", mine: "true", limit: "1" }).then(
      (r) => {
        if (live) onHasSessions(r.sessions.length > 0);
      },
      () => {},
    );
    return () => {
      live = false;
    };
  }, [tick, onHasSessions]);
  return null;
}
