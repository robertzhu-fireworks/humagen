import { defaultCopy } from "@humagen/components";
import { type ReactNode, useEffect, useState } from "react";
import type { AgentEvaluationHealth } from "../../../packages/client/src/generated/types.ts";
import { BuilderButton } from "./AgentBuilder.tsx";
import { healthLabel, healthStatus, healthTone } from "./AgentHealth.tsx";
import type { Run } from "./adapter.ts";
import {
  type AgentControl,
  api,
  call,
  type Group,
  type ProjectView,
  type Revision,
} from "./api.ts";
import { agentShown } from "./branding.ts";
import { follow, Pill, Tag } from "./cards.tsx";
import { type Column, DataTable } from "./DataTable.tsx";
import { ago, dollars } from "./format.ts";
import { accessLabel, accessOf } from "./projects.ts";
import { href, type Route } from "./route.ts";
import { AgentMark, Empty, Page, Problem, primary, SearchField } from "./ui.tsx";
import { useAgentJobs } from "./workers.ts";

const words = defaultCopy.agentOperations;
const table = words.table;

/**
 * A link inside a row, above the row's own link. Its padding makes it 24px
 * tall to press (WCAG 2.5.8) and moves nothing: it is inline.
 */
function RowLink({ to, children }: { to: Route; children: ReactNode }) {
  return (
    <a
      href={href(to)}
      onClick={(event) => follow(event)}
      className="relative z-10 py-1.5 text-aui-fg underline-offset-2 hover:underline focus-visible:outline-2 focus-visible:outline-aui-accent"
    >
      {children}
    </a>
  );
}

/**
 * An agent's health as a Pill, on every row: a skeleton while it is read,
 * Unknown when it cannot be, never Healthy over no checked runs. Answers
 * rated down with a reason follow it, opening the agent's Evals.
 */
function HealthCell({ name, health }: { name: string; health?: AgentEvaluationHealth | null }) {
  if (health === undefined)
    return <span aria-hidden className="aui-skeleton inline-block h-5 w-20 rounded-full" />;
  if (health === null) return <Pill>{table.unknown}</Pill>;
  const status = healthStatus(health);
  return (
    <span className="inline-flex items-center gap-3">
      <Pill tone={healthTone[status]}>
        {healthLabel(status)}
        {health.samples > 0 ? ` ${Math.round(health.pass_rate)}%` : ""}
      </Pill>
      {!!health.flagged && (
        // In a span, so the link stays inline and its padding moves nothing.
        <span>
          <RowLink to={{ page: "agent", name, tab: "evals" }}>
            {table.flagged(health.flagged, health.flagged_more)}
          </RowLink>
        </span>
      )}
    </span>
  );
}

/**
 * The last day in one cell: its runs, the share that succeeded and what they
 * spent, else when the agent last ran; and its sessions working or waiting
 * now, each count opening them. An agent has no state of its own.
 */
function DayCell({
  name,
  day,
  own,
  lastRun,
}: {
  name: string;
  day?: Group;
  own: Run[];
  lastRun?: string;
}) {
  const working = own.filter((r) => r.status === "running" || r.status === "accepted").length;
  const waiting = own.filter((r) => r.status === "parked").length;
  const ended = day ? day.completed + day.failed : 0;
  const facts: ReactNode[] = [];
  if (day && day.runs > 0) {
    facts.push(table.runs(day.runs));
    if (ended) facts.push(table.succeeded(Math.round((100 * day.completed) / ended)));
    if (day.usage?.spend) facts.push(dollars(day.usage.spend));
  }
  if (working > 0)
    facts.push(
      <RowLink to={{ page: "sessions", agent: name, status: "working" }}>
        {table.working(working)}
      </RowLink>,
    );
  if (waiting > 0)
    facts.push(
      <RowLink to={{ page: "sessions", agent: name, status: "waiting" }}>
        {table.waiting(waiting)}
      </RowLink>,
    );
  if (facts.length === 0)
    return <span>{lastRun ? table.lastRan(ago(lastRun)) : table.noRuns}</span>;
  return (
    // Each fact is a field of its own, apart by spacing (DES-002).
    <span className="inline-flex flex-wrap items-center gap-x-3 tabular-nums text-aui-fg">
      {facts.map((fact, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the facts keep their order
        <span key={i}>{fact}</span>
      ))}
    </span>
  );
}

/**
 * Every agent in the tenant, one row each in the shared table: who it is and
 * its job (Coordinator, Approval, Housekeeper, Skill runner, Specialist, or
 * none for the workspace's own), its health, its last day, and who looks
 * after it. An agent has no state of its own; its sessions do, and a count
 * opens them. The row opens the agent.
 */
export function Agents({
  agents,
  stats,
  runs = [],
  workspaceDefault = "",
  homes = {},
  tree = [],
  personalProject,
  canWrite,
  onOpen,
  onNew,
  onBuild,
  onBuilderSession,
  operational = false,
}: {
  /** Describe an agent to the built-in builder instead of writing it by hand, when the workspace has it. */
  onBuild?: () => void;
  onBuilderSession?: (id: string) => void;
  /** Reads each agent's controls and health: the Health and Manager columns. */
  operational?: boolean;
  agents: Revision[];
  /** The last 24 hours, by agent name. */
  stats: Map<string, Group>;
  /** Recent runs across the tenant: each agent's sessions working and waiting now. */
  runs?: Run[];
  /** Who answers a message that tags no agent in the workspace itself. */
  workspaceDefault?: string;
  /** The project each agent is homed in, which says who sees it. */
  homes?: Record<string, string>;
  /** The project tree, for the title of the project whose members see an agent. */
  tree?: ProjectView[];
  /** The signed-in person's Personal project: an agent homed there is private to them. */
  personalProject?: string;
  canWrite: boolean;
  onOpen: (name: string) => void;
  onNew: () => void;
}) {
  const jobs = useAgentJobs();
  const [roster, setRoster] = useState<Record<string, AgentControl>>({});
  const [problem, setProblem] = useState("");
  // Undefined while an agent's health is read, null when it cannot be.
  const [health, setHealth] = useState<Record<string, AgentEvaluationHealth | null>>({});
  const names = agents.map((agent) => agent.spec.name).join(",");
  useEffect(() => {
    if (!operational) return;
    let active = true;
    const read = async () => {
      try {
        const wanted = names ? names.split(",") : [];
        const pages = [];
        for (let i = 0; i < wanted.length; i += 100)
          pages.push(await api.agentRoster(wanted.slice(i, i + 100)));
        if (active) {
          setRoster(Object.assign({}, ...pages));
          setProblem("");
        }
      } catch {
        if (active) setProblem(words.failed);
      }
    };
    void read();
    const timer = setInterval(() => void read(), 5000);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [names, operational]);
  useEffect(() => {
    if (!operational) return;
    let live = true;
    const wanted = names ? names.split(",") : [];
    setHealth({});
    const read = async () => {
      for (let start = 0; live && start < wanted.length; start += 4) {
        await Promise.all(
          wanted.slice(start, start + 4).map(async (name) => {
            let next: AgentEvaluationHealth | null = null;
            try {
              next = await call<AgentEvaluationHealth>(
                "GET",
                `/api/agents/${encodeURIComponent(name)}/health`,
              );
            } catch {
              /* A missing evaluation stays unknown, never healthy. */
            }
            if (live) setHealth((current) => ({ ...current, [name]: next }));
          }),
        );
      }
    };
    void read();
    return () => {
      live = false;
    };
  }, [names, operational]);
  const [query, setQuery] = useState("");
  const q = query.trim().toLowerCase();
  const jobOf = (name: string) => {
    const job = jobs[name];
    return job && job !== "custom" ? table.jobs[job] : undefined;
  };
  const shown = q
    ? agents.filter((a) =>
        [
          a.spec.name,
          agentShown(a.spec.name),
          jobOf(a.spec.name) ?? "",
          a.spec.description ?? "",
          a.spec.model,
        ]
          .join(" ")
          .toLowerCase()
          .includes(q),
      )
    : agents;
  const columns: Column<Revision>[] = [
    {
      name: table.agent,
      cell: (a) => {
        const name = a.spec.name;
        const control = operational ? roster[name] : undefined;
        const access = accessOf(homes[name], personalProject, tree);
        const job = jobOf(name);
        return (
          <span className="flex min-w-0 items-center gap-2.5">
            <AgentMark name={name} size={20} />
            <span className="min-w-0 truncate">{agentShown(name)}</span>
            {job && <Tag>{job}</Tag>}
            {control?.pause_reason === "setup" && <Tag>{words.draft}</Tag>}
            {control?.effective_paused && control.pause_reason !== "setup" && (
              <Tag>{words.pausedByAdmin}</Tag>
            )}
            {name === workspaceDefault && <Tag>{words.workspaceDefault}</Tag>}
            {access.kind !== "workspace" && <Tag>{accessLabel(access)}</Tag>}
          </span>
        );
      },
    },
  ];
  if (operational)
    columns.push({
      name: table.health,
      cell: (a) => <HealthCell name={a.spec.name} health={health[a.spec.name]} />,
    });
  columns.push({
    name: table.day,
    hide: "sm",
    cell: (a) => (
      <DayCell
        name={a.spec.name}
        day={stats.get(a.spec.name)}
        own={runs.filter((r) => r.agent === a.spec.name)}
        lastRun={roster[a.spec.name]?.last_run_at}
      />
    ),
  });
  if (operational)
    columns.push({
      name: table.manager,
      hide: "md",
      cell: (a) => {
        const control = roster[a.spec.name];
        const manager = control?.manager_name || control?.manager;
        return manager ? (
          <span className="text-aui-fg">{manager}</span>
        ) : (
          <span>{table.noManager}</span>
        );
      },
    });
  return (
    <Page
      title={defaultCopy.navigation.agents}
      actions={
        canWrite || onBuild || onBuilderSession ? (
          onBuilderSession ? (
            <BuilderButton onOpen={onBuilderSession} />
          ) : (
            <button type="button" className={primary} onClick={onBuild ?? onNew}>
              {words.newAgent}
            </button>
          )
        ) : undefined
      }
    >
      <Problem message={problem} />
      {agents.length > 6 && (
        <SearchField
          label={words.search}
          placeholder={words.searchAmong(agents.length)}
          className="min-w-0 max-w-sm"
          value={query}
          onChange={setQuery}
        />
      )}
      {agents.length === 0 ? (
        <Empty title={table.empty} />
      ) : shown.length === 0 ? (
        <p className="text-aui-sm text-aui-muted">{table.noMatch(query.trim())}</p>
      ) : (
        <DataTable
          label={defaultCopy.navigation.agents}
          rows={shown}
          rowKey={(a) => a.spec.name}
          columns={columns}
          link={(a) => ({
            href: href({ page: "agent", name: a.spec.name, tab: "prompt" }),
            onOpen: () => onOpen(a.spec.name),
          })}
        />
      )}
    </Page>
  );
}
