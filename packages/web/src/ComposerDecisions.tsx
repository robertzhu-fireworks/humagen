import { ComposerDecisionControls } from "@humagen/components";
import { createContext, type ReactNode } from "react";
import { createPortal } from "react-dom";

/** A host can collect the conversation's open decisions beside its composer. */
export const ComposerDecisionsContext = createContext<HTMLElement | null>(null);

export function ComposerDecision({
  target,
  agent,
  count = 1,
  children,
}: {
  target: HTMLElement;
  agent: string;
  count?: number;
  children: ReactNode;
}) {
  return createPortal(
    <div className="aui-stack min-w-0 px-3 py-2" data-composer-decision={count}>
      <p className="font-medium text-aui-xs text-aui-muted">{agent}</p>
      <ComposerDecisionControls.Provider value>{children}</ComposerDecisionControls.Provider>
    </div>,
    target,
  );
}
