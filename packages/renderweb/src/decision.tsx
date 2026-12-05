import type { DecisionPanelProps } from "@humagen/primitives";
import { type ReactNode, useId } from "react";
import { CheckIcon, ChevronRightIcon } from "./icons";

export function DecisionPanel({
  kind,
  state,
  heading,
  status,
  children,
  controls,
  meta,
  detailsLabel,
}: DecisionPanelProps) {
  const title = useId();
  const footer = (controls || meta) && (
    <div className="aui-decision-footer">
      {meta}
      {controls}
    </div>
  );
  return (
    <section
      aria-labelledby={title}
      className="aui-decision"
      data-aui-decision={kind}
      data-state={state}
    >
      <div className="aui-decision-heading">
        {status && (
          <p className="aui-decision-status">
            {state === "pending" && <span aria-hidden="true" />}
            {status}
          </p>
        )}
        {/* biome-ignore lint/a11y/useSemanticElements: Shared Text renders a paragraph and cannot sit inside a native heading. */}
        <div id={title} role="heading" aria-level={3} className="min-w-0">
          {heading}
        </div>
      </div>
      {state === "recorded" && footer}
      {children &&
        (detailsLabel ? (
          <details className="aui-decision-details">
            <summary>
              <ChevronRightIcon size={14} aria-hidden="true" />
              {detailsLabel}
            </summary>
            <div className="aui-decision-content">{children}</div>
          </details>
        ) : (
          <div className="aui-decision-content">{children}</div>
        ))}
      {state === "pending" && footer}
    </section>
  );
}

export function DecisionOption({
  name,
  label,
  description,
  selected,
  disabled,
  onSelect,
}: {
  name: string;
  label: ReactNode;
  description?: ReactNode;
  selected: boolean;
  disabled?: boolean;
  onSelect: () => void;
}) {
  const hint = useId();
  return (
    <label className="aui-decision-option">
      <input
        type="radio"
        name={name}
        checked={selected}
        disabled={disabled}
        onChange={onSelect}
        aria-describedby={description ? hint : undefined}
      />
      <span className="aui-decision-option-mark" aria-hidden="true">
        <CheckIcon size={10} />
      </span>
      <span className="min-w-0">
        <span className="block">{label}</span>
        {description && (
          <span id={hint} className="aui-decision-option-description" aria-hidden="true">
            {description}
          </span>
        )}
      </span>
    </label>
  );
}
