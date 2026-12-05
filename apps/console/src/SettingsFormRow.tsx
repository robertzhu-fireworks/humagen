import { Label } from "@humagen/renderweb/ui/label";
import type { ReactNode } from "react";

/** A setting's name: body text, as every settings page names its settings. */
export const settingName = "text-aui-base font-medium text-aui-fg";
/** The line under a setting's name: secondary text. */
export const settingHint = "text-aui-sm text-aui-muted";

/** Shared reading order for settings: what it changes, then the control. */
export function SettingsFormRow({
  id,
  label,
  link = false,
  description,
  icon,
  compact,
  children,
}: {
  id: string;
  label: string;
  /** Use plain text when the control is a link, which cannot have a form label. */
  link?: boolean;
  description?: string;
  icon?: ReactNode;
  compact?: boolean;
  children: ReactNode;
}) {
  return (
    <div
      className={`flex gap-4 border-b border-aui-border py-4 last:border-b-0 ${compact ? "items-start" : "flex-col sm:flex-row sm:items-start"}`}
    >
      <div className="flex min-w-0 flex-1 items-start gap-3">
        {icon && <span className="mt-1 shrink-0 text-aui-muted">{icon}</span>}
        <div className="min-w-0">
          {link ? (
            <p className={`flex min-h-7 items-center ${settingName}`}>{label}</p>
          ) : (
            <Label htmlFor={id} className={`min-h-7 ${settingName}`}>
              {label}
            </Label>
          )}
          {description && (
            <p id={`${id}-hint`} className={`mt-1 max-w-[60ch] ${settingHint}`}>
              {description}
            </p>
          )}
        </div>
      </div>
      <div
        className={compact ? "shrink-0 pt-1" : "w-full min-w-0 sm:w-[min(48%,22rem)] sm:shrink-0"}
      >
        {children}
      </div>
    </div>
  );
}
