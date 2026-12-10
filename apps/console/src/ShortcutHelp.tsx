import { defaultCopy } from "@humagen/components";
import { XIcon } from "@humagen/renderweb";
import { Modal } from "@humagen/web";
import { useId } from "react";
import { keysOf, SHORTCUT_SCOPES, SHORTCUTS } from "./shortcuts.ts";

const words = defaultCopy.keyboardShortcuts;

/**
 * Every key the console answers to, by where it works, read from the one
 * registry (shortcuts.ts). Opened with ?, from search's Actions, and closed
 * with Escape.
 */
export function ShortcutHelp({ open = true, onClose }: { open?: boolean; onClose: () => void }) {
  const id = useId();
  return (
    <Modal open={open} compact title={words.title} onClose={onClose}>
      <div className="flex min-h-14 shrink-0 items-center justify-between gap-3 border-aui-border border-b py-2 pr-3 pl-5">
        {/* The dialog is named by its own hidden heading; this one is what is seen. */}
        <p aria-hidden className="font-medium text-aui-base text-aui-fg">
          {words.title}
        </p>
        <button
          type="button"
          aria-label={words.close}
          onClick={onClose}
          className="inline-flex size-9 shrink-0 items-center justify-center rounded-aui text-aui-muted hover:bg-aui-hover focus-visible:outline-2 focus-visible:outline-aui-accent"
        >
          <XIcon size={18} />
        </button>
      </div>
      <div className="aui-scroll flex min-h-0 flex-1 flex-col gap-5 overflow-y-auto px-5 py-4">
        {SHORTCUT_SCOPES.map((scope) => (
          <section key={scope} aria-labelledby={`${id}-${scope}`} className="flex flex-col gap-1">
            <h3 id={`${id}-${scope}`} className="font-medium text-aui-muted text-aui-xs">
              {words.scopes[scope]}
            </h3>
            <dl className="flex flex-col">
              {SHORTCUTS.filter((s) => s.scope === scope).map((s) => (
                <div
                  key={s.id}
                  data-shortcut={s.id}
                  className="flex min-h-9 items-center justify-between gap-4"
                >
                  <dt className="min-w-0 text-aui-fg text-aui-sm">{words.labels[s.id]}</dt>
                  <dd className="shrink-0">
                    <kbd className="rounded-aui-sm border border-aui-border px-1.5 py-0.5 font-aui-sans text-aui-muted text-aui-xs">
                      {keysOf(s)}
                    </kbd>
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        ))}
      </div>
    </Modal>
  );
}
