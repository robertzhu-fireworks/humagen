import type { ReactNode } from "react";
import { href, type Route } from "./route.ts";
import { dropPointerFocus, InBar, pageColumn, tabItem, tabRule, tabStrip } from "./ui.tsx";

export function WorkspaceTabs({
  label,
  items,
  current,
  onGo,
}: {
  label: string;
  items: { label: string; route: Route; active?: boolean; icon?: ReactNode }[];
  current: string;
  onGo: (route: Route) => void;
}) {
  // The same strip a page's own tabs draw (Tabs), in the page's column, so
  // tabs look and sit the same whichever kind heads a page.
  const strip = (
    <>
      <span aria-hidden className={tabRule} />
      <div className={tabStrip}>
        {items.map((item) => (
          <a
            key={item.label}
            href={href(item.route)}
            aria-current={
              (item.active ?? current.split("?")[0] === href(item.route).split("?")[0])
                ? "page"
                : undefined
            }
            onClick={(event) => {
              if (
                event.button === 0 &&
                !event.metaKey &&
                !event.ctrlKey &&
                !event.shiftKey &&
                !event.altKey
              ) {
                event.preventDefault();
                dropPointerFocus(event);
                onGo(item.route);
              }
            }}
            className={tabItem}
          >
            {item.icon}
            {item.label}
          </a>
        ))}
      </div>
    </>
  );
  // On a phone the strip heads the page from the shell's bar, beside the drawer button.
  return (
    <InBar
      phone={
        <nav aria-label={label} className="relative">
          {strip}
        </nav>
      }
    >
      <nav aria-label={label} className={`shrink-0 pt-8 ${pageColumn}`}>
        <div className="relative">{strip}</div>
      </nav>
    </InBar>
  );
}
