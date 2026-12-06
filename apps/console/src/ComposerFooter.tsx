import { defaultCopy } from "@humagen/components";
import { type ReactNode, useContext, useEffect, useRef, useState } from "react";
import { NoticeSlotContext } from "./Composer.tsx";
import { composerIconControl } from "./ui.tsx";

/**
 * The row under the composer: on the left where the session runs and its
 * approval mode, in the middle the AI notice, on the right the usage meter.
 * It names no agent and no model: a session is not one agent's, each answer
 * names who gave it, and an agent's model is the agent's own. The notice and
 * meter share a desktop row when the meter is the only control and the row
 * has room for both. A narrower desktop footer puts the notice on its own line.
 */
export function ComposerFooter({
  start,
  approval,
  usage,
  noticeBelow = false,
}: {
  /** The AI notice stays a line of its own under the row, which `start` fills. */
  noticeBelow?: boolean;
  /**
   * The left of the row: where the session runs, such as an environment and a
   * repository picker. Empty, the rest stays at the right. On a phone each
   * item keeps its icon: mark its words with `data-label` and they are hidden.
   */
  start?: ReactNode;
  approval?: ReactNode;
  usage?: ReactNode;
}) {
  const notice = useContext(NoticeSlotContext);
  return (
    <div
      data-layer="composer-footer"
      data-has-context={start || approval || usage ? "" : undefined}
      data-meter-only={usage && !start && !approval && !noticeBelow ? "" : undefined}
      aria-label={defaultCopy.dock.footer}
      role="group"
      className="humagen-composer-footer min-h-7 min-w-0 items-center gap-x-3 px-2 text-aui-xs text-aui-muted"
    >
      <div
        data-layer="composer-footer-start"
        className="flex min-w-0 items-center gap-3 max-[30rem]:[&_[data-label]]:sr-only"
      >
        {start}
      </div>
      {/* The composer puts its AI notice here. */}
      {notice && !noticeBelow && (
        <div ref={notice} data-layer="composer-footer-notice" className="min-w-0" />
      )}
      <div data-layer="composer-footer-end" className="flex min-w-0 items-center gap-3">
        {approval && <span className="inline-flex max-[30rem]:hidden">{approval}</span>}
        {approval && <MoreControls>{approval}</MoreControls>}
        {usage}
      </div>
    </div>
  );
}

/** On a phone, the approval mode waits under ⋯, so the row stays short. */
function MoreControls({ children }: { children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const down = (e: PointerEvent) => {
      const t = e.target as Node;
      if (!panel.current?.contains(t) && !button.current?.contains(t)) setOpen(false);
    };
    document.addEventListener("pointerdown", down);
    return () => document.removeEventListener("pointerdown", down);
  }, [open]);
  return (
    <span className="relative inline-flex min-[30rem]:hidden">
      <button
        ref={button}
        type="button"
        aria-label={defaultCopy.dock.more}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={`${composerIconControl} text-aui-muted hover:text-aui-fg`}
      >
        <span aria-hidden>⋯</span>
      </button>
      {open && (
        // biome-ignore lint/a11y/noStaticElementInteractions: Escape closes what it opened
        <div
          ref={panel}
          data-layer="composer-more"
          onKeyDown={(e) => {
            if (e.key === "Escape") {
              setOpen(false);
              button.current?.focus();
            }
          }}
          className="humagen-glass-pop aui-pop-in absolute right-0 bottom-full z-(--aui-z-popover) mb-2 flex items-center rounded-aui-lg p-1.5"
        >
          {children}
        </div>
      )}
    </span>
  );
}
