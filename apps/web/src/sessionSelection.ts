import { useCallback, useEffect, useRef, useState } from "react";

/** Selection is scoped to one view and always follows the displayed row order. */
export function useSessionSelection(ids: string[], scope: string) {
  const [mode, setMode] = useState(false);
  const [chosen, setChosen] = useState<Set<string>>(() => new Set());
  const activeScope = useRef(scope);
  const anchor = useRef<string | undefined>(undefined);
  const clear = useCallback(() => {
    anchor.current = undefined;
    setChosen(new Set());
    setMode(false);
  }, []);
  useEffect(() => {
    activeScope.current = scope;
    clear();
  }, [scope, clear]);
  const active = mode && activeScope.current === scope;
  const picked = active ? ids.filter((id) => chosen.has(id)) : [];
  const all = picked.length > 0 && picked.length === ids.length;
  const remember = (id: string) => {
    anchor.current = id;
  };
  const select = (id: string, range: boolean, checked = !chosen.has(id)) => {
    const end = ids.indexOf(id);
    if (end === -1) return;
    const start = range && anchor.current ? ids.indexOf(anchor.current) : -1;
    if (start === -1) remember(id);
    setMode(true);
    const next = new Set(picked);
    if (start !== -1) {
      for (const item of ids.slice(Math.min(start, end), Math.max(start, end) + 1)) {
        next.add(item);
      }
    } else if (checked) next.add(id);
    else next.delete(id);
    setChosen(next);
  };
  const selectAll = () => {
    setMode(true);
    anchor.current = undefined;
    setChosen(new Set(all ? [] : ids));
  };
  const complete = (succeeded: string[]) => {
    if (activeScope.current !== scope) return;
    const remaining = picked.filter((id) => !succeeded.includes(id));
    if (remaining.length > 0) setChosen(new Set(remaining));
    else clear();
  };
  return {
    active,
    all,
    picked,
    clear,
    complete,
    remember,
    select,
    selectAll,
    start: () => setMode(true),
  };
}
