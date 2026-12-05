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
import { DataTable } from "./DataTable.tsx";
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
    <Collapsible className="group/requirements">
      <CollapsibleTrigger asChild>
        <Button
          variant="ghost"
          size="sm"
          className="-ml-2 focus-visible:border-aui-fg focus-visible:ring-0"
        >
          <ChevronRightIcon className="transition-transform group-data-[state=open]/requirements:rotate-90" />
          {words.requirements}
        </Button>
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div className="flex flex-col gap-3 rounded-aui border border-aui-border p-3">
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
    <>
      {platform.length > 0 && (
        <section className="min-w-0">
          <h2 className="mb-2 font-medium text-aui-sm">{words.title}</h2>
          <DataTable
            label={words.title}
            rows={platform.sort(
              (a, b) =>
                Number(role(b) === words.coordinator) - Number(role(a) === words.coordinator),
            )}
            rowKey={({ spec }) => spec.name}
            columns={[
              {
                name: words.agent,
                cell: (agent) => (
                  <span className="flex min-w-0 items-center gap-2">
                    <AgentMark name={agent.spec.name} size={16} />
                    <span className="min-w-0">
                      <span className="block truncate">{role(agent)}</span>
                      <span className="block truncate text-aui-xs text-aui-muted">
                        {agentShown(agent.spec.name)}
                      </span>
                    </span>
                  </span>
                ),
              },
              {
                name: words.model,
                cell: ({ spec }) => (
                  <span className="block max-w-32 truncate sm:max-w-56" title={spec.model}>
                    {spec.model || words.unconfigured}
                  </span>
                ),
              },
            ]}
            link={({ spec }) => {
              const route: Route = { page: "agent", name: spec.name, tab: "model" };
              return {
                href: href(route),
                onOpen: onNavigate ? () => onNavigate(route) : undefined,
              };
            }}
          />
        </section>
      )}
      <section aria-labelledby="automation-assignments">
        <h2 id="automation-assignments" className="font-medium text-aui-sm">
          {words.automations}
        </h2>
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
              <div className="flex min-w-0 flex-col items-start gap-1">
                <Select
                  value={configured || "none:"}
                  disabled={!canEdit}
                  onValueChange={(name) => onSave({ [key]: name === "none:" ? "" : name })}
                >
                  <SelectTrigger
                    id={control}
                    aria-describedby={`${control}-hint`}
                    className="w-full min-w-0 focus-visible:border-aui-fg focus-visible:ring-0"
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
                  <p className="text-aui-xs text-aui-muted">{words.assignmentPaused}</p>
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
    </>
  );
}
