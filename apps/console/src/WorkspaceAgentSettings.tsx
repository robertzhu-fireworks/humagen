import { defaultCopy } from "@humagen/components";
import { ChevronRightIcon } from "@humagen/renderweb";
import { Button } from "@humagen/renderweb/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@humagen/renderweb/ui/collapsible";
import { Input } from "@humagen/renderweb/ui/input";
import { Label } from "@humagen/renderweb/ui/label";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from "@humagen/renderweb/ui/select";
import { Switch } from "@humagen/renderweb/ui/switch";
import { useState } from "react";
import type { AutomationRule } from "../../../packages/client/src/generated/types.ts";
import type { Revision, Settings } from "./api.ts";
import { agentShown } from "./branding.ts";
import { href, type Route } from "./route.ts";
import { SettingsFormRow } from "./SettingsFormRow.tsx";
import { AgentMark } from "./ui.tsx";

const words = defaultCopy.preferences.platformAgents;
const platformAgent = (agent: Revision) => agent.package?.name.startsWith("humagen/") ?? false;
const assignments = [
  { key: "title_agent", id: "title", copy: words.naming },
  { key: "memory_agent", id: "memory", copy: words.memory },
  { key: "triage_agent", id: "triage", copy: words.triage },
] as const;

function role(agent: Revision) {
  if (agent.package?.name === "humagen/entry") return words.coordinator;
  return words.roles[agent.spec.name as keyof typeof words.roles] ?? words.specialist;
}

function eligible({ spec }: Revision, rule?: AutomationRule) {
  return (
    (!rule?.require_instructions || !!spec.system_prompt?.trim()) &&
    (rule?.required_tools ?? []).every((tool) => spec.tools?.includes(tool))
  );
}

function Requirements({
  id,
  saved,
  agent,
  canEdit,
  onSave,
}: {
  id: string;
  saved?: AutomationRule;
  agent?: Revision;
  canEdit: boolean;
  onSave: (rule: AutomationRule) => void;
}) {
  const [instructions, setInstructions] = useState(saved?.require_instructions ?? false);
  const [tools, setTools] = useState(saved?.required_tools?.join(", ") ?? "");
  const requiredTools = [
    ...new Set(
      tools
        .split(",")
        .map((name) => name.trim())
        .filter(Boolean),
    ),
  ].sort();
  const draft = { require_instructions: instructions, required_tools: requiredTools };
  const changed =
    instructions !== (saved?.require_instructions ?? false) ||
    requiredTools.join(",") !== (saved?.required_tools ?? []).join(",");
  const problem =
    requiredTools.length > 32
      ? words.tooManyTools
      : agent && !eligible(agent, draft)
        ? words.chooseEligible
        : undefined;
  return (
    <Collapsible className="group/requirements w-full border-t border-aui-border">
      <CollapsibleTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          className="w-full min-w-0 justify-between rounded-t-none px-3 font-normal text-aui-muted group-data-[state=open]/requirements:rounded-b-none hover:text-aui-fg focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-aui-fg focus-visible:ring-0"
        >
          {words.requirements}
          <ChevronRightIcon className="size-4 opacity-60 transition-transform group-data-[state=open]/requirements:rotate-90" />
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div className="flex flex-col gap-3 border-t border-aui-border p-3">
          <div className="flex items-center justify-between gap-3">
            <Label htmlFor={`${id}-instructions`}>{words.requireInstructions}</Label>
            <Switch
              id={`${id}-instructions`}
              checked={instructions}
              onCheckedChange={setInstructions}
              disabled={!canEdit}
            />
          </div>
          <div className="flex flex-col gap-1.5">
            <Label htmlFor={`${id}-tools`}>{words.requiredTools}</Label>
            <Input
              id={`${id}-tools`}
              value={tools}
              onChange={(event) => setTools(event.target.value)}
              aria-describedby={`${id}-tools-hint`}
              disabled={!canEdit}
              className="focus-visible:border-aui-fg focus-visible:ring-0"
            />
            <p id={`${id}-tools-hint`} className="text-aui-xs text-aui-muted">
              {words.toolsHint}
            </p>
          </div>
          {problem && <p className="text-aui-xs text-aui-muted">{problem}</p>}
          {canEdit && (
            <Button
              className="self-start focus-visible:border-aui-fg focus-visible:ring-0"
              variant="secondary"
              size="sm"
              disabled={!changed || !!problem}
              onClick={() => onSave(draft)}
            >
              {words.saveRequirements}
            </Button>
          )}
        </div>
      </CollapsibleContent>
    </Collapsible>
  );
}

export function WorkspaceAgentSettings({
  agents,
  value,
  canEdit,
  onSave,
  onNavigate,
}: {
  agents: Revision[];
  value: Settings;
  canEdit: boolean;
  onSave: (patch: Partial<Settings>) => void;
  onNavigate?: (route: Route) => void;
}) {
  const platform = agents.filter(platformAgent);
  const workspace = agents.filter((agent) => !platformAgent(agent));
  const groups = [
    { label: words.title, agents: platform },
    { label: words.workspace, agents: workspace },
  ];
  return (
    <section aria-labelledby="agent-assignments" className="min-w-0">
      <h2 id="agent-assignments" className="mb-3 font-medium text-aui-base">
        {words.assignments}
      </h2>
      {platform.length > 0 && (
        <section aria-labelledby="platform-roles" className="mb-3">
          <h3
            id="platform-roles"
            className="border-b border-aui-border pb-2 text-aui-xs font-medium text-aui-muted"
          >
            {words.platformRoles}
          </h3>
          {platform
            .slice()
            .sort(
              (a, b) =>
                Number(role(b) === words.coordinator) - Number(role(a) === words.coordinator),
            )
            .map((agent) => {
              const { spec } = agent;
              const id = `workspace-platform-${spec.name}`;
              const name = agentShown(spec.name);
              const route: Route = { page: "agent", name: spec.name, tab: "model" };
              return (
                <SettingsFormRow key={spec.name} id={id} label={role(agent)} link>
                  <Button
                    asChild
                    variant="outline"
                    className="h-auto min-h-9 w-full min-w-0 justify-start gap-2 px-3 py-2 text-left font-normal focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-aui-fg focus-visible:ring-0"
                  >
                    <a
                      id={id}
                      href={href(route)}
                      aria-label={words.modelSettings(name)}
                      onClick={(event) => {
                        if (
                          !onNavigate ||
                          event.button !== 0 ||
                          event.metaKey ||
                          event.ctrlKey ||
                          event.shiftKey ||
                          event.altKey
                        )
                          return;
                        event.preventDefault();
                        onNavigate(route);
                      }}
                    >
                      <AgentMark name={spec.name} size={16} />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate">{name}</span>
                        <span
                          className="block truncate text-aui-xs text-aui-muted"
                          title={spec.model}
                        >
                          {spec.model || words.unconfigured}
                        </span>
                      </span>
                      <ChevronRightIcon className="size-4 opacity-60" />
                    </a>
                  </Button>
                </SettingsFormRow>
              );
            })}
        </section>
      )}
      <section aria-labelledby="automation-assignments">
        <h3
          id="automation-assignments"
          className="border-b border-aui-border pb-2 text-aui-xs font-medium text-aui-muted"
        >
          {words.automations}
        </h3>
        {assignments.map(({ key, id, copy }) => {
          const control = `workspace-${id}-agent`;
          const configured = value[key];
          const rule = value.automation_rules?.[id];
          const current = agents.find(({ spec }) => spec.name === configured);
          const choices = groups.map((group) => ({
            ...group,
            agents: group.agents.filter((agent) => eligible(agent, rule) || agent === current),
          }));
          return (
            <SettingsFormRow key={key} id={control} label={copy.label} description={copy.hint}>
              <div className="min-w-0 rounded-md border border-input bg-aui-surface">
                <Select
                  value={configured || "none:"}
                  disabled={!canEdit}
                  onValueChange={(name) => onSave({ [key]: name === "none:" ? "" : name })}
                >
                  <SelectTrigger
                    id={control}
                    aria-describedby={`${control}-hint`}
                    className="w-full min-w-0 rounded-b-none border-0 px-3 shadow-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-aui-fg focus-visible:ring-0 dark:bg-transparent"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent align="start">
                    <SelectItem value="none:">{copy.none}</SelectItem>
                    {configured && !agents.some(({ spec }) => spec.name === configured) && (
                      <SelectItem value={configured}>{configured}</SelectItem>
                    )}
                    {choices
                      .filter((group) => group.agents.length > 0)
                      .map((group) => (
                        <SelectGroup key={group.label}>
                          <SelectLabel>{group.label}</SelectLabel>
                          {group.agents.map((agent) => (
                            <SelectItem
                              key={agent.spec.name}
                              value={agent.spec.name}
                              disabled={!eligible(agent, rule)}
                            >
                              <AgentMark name={agent.spec.name} size={16} />
                              {agentShown(agent.spec.name)}
                            </SelectItem>
                          ))}
                        </SelectGroup>
                      ))}
                  </SelectContent>
                </Select>
                {current && !eligible(current, rule) && (
                  <p className="px-3 pb-2 text-aui-xs text-aui-muted">{words.assignmentPaused}</p>
                )}
                <Requirements
                  key={JSON.stringify(rule)}
                  id={control}
                  saved={rule}
                  agent={current}
                  canEdit={canEdit}
                  onSave={(next) =>
                    onSave({ automation_rules: { ...value.automation_rules, [id]: next } })
                  }
                />
              </div>
            </SettingsFormRow>
          );
        })}
        {value.memory_agent && (
          <SettingsFormRow
            id="workspace-memory-approve"
            label={words.memoryReview.label}
            description={words.memoryReview.hint}
            compact
          >
            <Switch
              id="workspace-memory-approve"
              aria-describedby="workspace-memory-approve-hint"
              checked={value.memory_auto_approve}
              disabled={!canEdit}
              onCheckedChange={(on) => onSave({ memory_auto_approve: on })}
            />
          </SettingsFormRow>
        )}
      </section>
    </section>
  );
}
