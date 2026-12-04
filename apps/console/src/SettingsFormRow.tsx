import { Label } from "@humagen/renderweb/ui/label";
import { Switch } from "@humagen/renderweb/ui/switch";
import type { ReactNode } from "react";

/** A setting's name: body text, as every settings page names its settings. */
export const settingName = "text-aui-base font-medium text-aui-fg";
/** The line under a setting's name: secondary text. */
export const settingHint = "text-aui-sm text-aui-muted";

type SettingLabelProps = {
  id: string;
  label: string;
  description?: string;
  icon?: ReactNode;
};

const row = "flex gap-4 border-b border-aui-border py-4 last:border-b-0";

function SettingLabel({ id, label, description, icon }: SettingLabelProps) {
  return (
    <div className="flex min-w-0 flex-1 items-start gap-3">
      {icon && <span className="mt-1 shrink-0 text-aui-muted">{icon}</span>}
      <div className="min-w-0">
        <Label htmlFor={id} className={`min-h-7 ${settingName}`}>
          {label}
        </Label>
        {description && (
          <p id={`${id}-hint`} className={`mt-1 max-w-[60ch] ${settingHint}`}>
            {description}
          </p>
        )}
      </div>
    </div>
  );
}

/** A field stacks under its label on narrow screens. */
export function SettingsFormRow({
  children,
  ...label
}: SettingLabelProps & { children: ReactNode }) {
  return (
    <div className={`${row} flex-col sm:flex-row sm:items-start`}>
      <SettingLabel {...label} />
      <div className="w-full min-w-0 sm:w-[min(48%,22rem)] sm:shrink-0">{children}</div>
    </div>
  );
}

/** A switch stays beside its label at every width. */
export function SettingsSwitchRow({
  checked,
  onCheckedChange,
  disabled,
  switchClassName,
  ...label
}: SettingLabelProps & {
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
  switchClassName?: string;
}) {
  return (
    <div className={`${row} items-start`}>
      <SettingLabel {...label} />
      <div className="shrink-0 pt-1">
        <Switch
          id={label.id}
          aria-describedby={label.description ? `${label.id}-hint` : undefined}
          checked={checked}
          disabled={disabled}
          className={switchClassName}
          onCheckedChange={onCheckedChange}
        />
      </div>
    </div>
  );
}
