import { ForkIcon } from "@humagen/renderweb";
import { Modal } from "@humagen/web";
import { useCallback, useEffect, useState } from "react";
import type { MessageReaction } from "../../../packages/client/src/generated/types.ts";
import { call } from "./api.ts";
import { agentShown } from "./branding.ts";
import { MoreMenu, Problem } from "./ui.tsx";

const emojis = [
  ["👍", "Like"],
  ["👀", "Seen"],
  ["🎉", "Celebrate"],
  ["❤️", "Love"],
  ["✅", "Confirmed"],
  ["🚩", "Flag"],
] as const;

const reactionPath = (thread: string) => `/api/threads/${encodeURIComponent(thread)}/reactions`;
function readReactions(thread: string, turns: string[]) {
  const query = new URLSearchParams();
  for (const turn of turns) query.append("turn", turn);
  return call<Record<string, MessageReaction[]>>("GET", `${reactionPath(thread)}?${query}`);
}

export function useMessageReactions(thread: string, targets: string[]) {
  const key = targets.filter(Boolean).slice(-100).join(",");
  const [state, setState] = useState<{
    thread: string;
    items: Record<string, MessageReaction[]>;
  }>();
  const [revision, refresh] = useState(0);
  useEffect(() => {
    if (!thread || !key) return;
    let live = true;
    let reading = false;
    const read = () => {
      if (reading || document.hidden) return;
      reading = true;
      readReactions(thread, key.split(","))
        .then((items) => {
          if (live) setState({ thread, items });
        })
        .catch(() => {})
        .finally(() => {
          reading = false;
        });
    };
    read();
    const interval = window.setInterval(read, 6000);
    document.addEventListener("visibilitychange", read);
    return () => {
      live = false;
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", read);
    };
  }, [thread, key, revision]);
  const change = useCallback(
    async (id: string, emoji: string, present: boolean) => {
      await call<void>("PUT", reactionPath(thread), { turn: id, emoji, present });
      const seen = await readReactions(thread, [id]);
      setState((value) => ({
        thread,
        items: { ...(value?.thread === thread ? value.items : {}), [id]: seen[id] ?? [] },
      }));
      refresh((n) => n + 1);
    },
    [thread],
  );
  return { items: state?.thread === thread ? state.items : {}, change };
}

export function MessageReactions({
  id,
  items = [],
  canReact,
  onChange,
  onFork,
  forkLabel = "Fork from here",
}: {
  id: string;
  items?: MessageReaction[];
  canReact: boolean;
  onChange: (id: string, emoji: string, present: boolean) => Promise<void>;
  onFork?: () => void;
  forkLabel?: string;
}) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const set = async (emoji: string) => {
    if (pending || !canReact) return;
    setPending(true);
    setError("");
    try {
      const present = !items.some((reaction) => reaction.emoji === emoji && reaction.mine);
      await onChange(id, emoji, present);
      setOpen(false);
    } catch {
      setError("Could not update your reaction. Try again.");
    } finally {
      setPending(false);
    }
  };
  const menu = [
    ...(canReact
      ? [
          {
            label: "Add reaction",
            onSelect: () => {
              setError("");
              setOpen(true);
            },
          },
        ]
      : []),
    ...(onFork ? [{ label: forkLabel, icon: <ForkIcon size={15} />, onSelect: onFork }] : []),
  ];
  return (
    <>
      {emojis.map(([emoji, name]) => {
        const group = items.filter((reaction) => reaction.emoji === emoji);
        if (!group.length) return null;
        const mine = group.some((reaction) => reaction.mine);
        const by = group
          .map((reaction) =>
            reaction.mine
              ? "You"
              : reaction.kind === "agent"
                ? agentShown(reaction.by)
                : reaction.by,
          )
          .join(", ");
        const label = `${name}, ${group.length}, ${by}`;
        const content = (
          <>
            <span aria-hidden>{emoji}</span>
            <span aria-hidden>{group.length}</span>
          </>
        );
        const className =
          "inline-flex min-h-7 items-center gap-1 rounded-full border border-aui-border px-2 text-aui-xs text-aui-muted pointer-coarse:min-h-9";
        return canReact ? (
          <button
            key={emoji}
            type="button"
            aria-label={label}
            aria-pressed={mine}
            title={by}
            disabled={pending}
            onClick={() => void set(emoji)}
            className={`${className} hover:bg-aui-hover aria-pressed:bg-aui-hover`}
          >
            {content}
          </button>
        ) : (
          <span key={emoji} aria-label={label} title={by} className={className}>
            {content}
          </span>
        );
      })}
      {menu.length > 0 && <MoreMenu label="More message actions" items={menu} />}
      {error && !open && <Problem message={error} />}
      {open && (
        <Modal compact title="Add reaction" onClose={() => setOpen(false)}>
          <div className="flex flex-col gap-3 p-5">
            <p className="text-aui-sm font-medium">Add reaction</p>
            <div className="flex flex-wrap gap-1.5">
              {emojis.map(([emoji, name]) => (
                <button
                  key={emoji}
                  type="button"
                  aria-label={name}
                  aria-pressed={items.some((reaction) => reaction.emoji === emoji && reaction.mine)}
                  title={name}
                  disabled={pending}
                  onClick={() => void set(emoji)}
                  className="inline-grid size-11 place-items-center rounded-aui border border-aui-border text-lg hover:bg-aui-hover aria-pressed:bg-aui-hover"
                >
                  {emoji}
                </button>
              ))}
            </div>
            {error && <Problem message={error} />}
          </div>
        </Modal>
      )}
    </>
  );
}
