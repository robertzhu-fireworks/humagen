import { defaultCopy } from "@humagen/components";
import { NativeSelect } from "@humagen/renderweb/ui/native-select";
import { Switch } from "@humagen/renderweb/ui/switch";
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
          return (
            <SettingsFormRow key={key} id={control} label={copy.label} description={copy.hint}>
              <NativeSelect
                id={control}
                aria-describedby={`${control}-hint`}
                value={configured}
                disabled={!canEdit}
                onChange={(event) => onSave({ [key]: event.target.value })}
              >
                <option value="">{copy.none}</option>
                {configured && !agents.some(({ spec }) => spec.name === configured) && (
                  <option value={configured}>{configured}</option>
                )}
                {groups
                  .filter((group) => group.agents.length > 0)
                  .map((group) => (
                    <optgroup key={group.label} label={group.label}>
                      {group.agents.map(({ spec }) => (
                        <option key={spec.name} value={spec.name}>
                          {agentShown(spec.name)}
                        </option>
                      ))}
                    </optgroup>
                  ))}
              </NativeSelect>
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
