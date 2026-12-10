import { defaultCopy } from "@humagen/components";
import { useState } from "react";
import { ApiError, api } from "./api.ts";
import { follow } from "./cards.tsx";
import { type Readiness, rereadReadiness } from "./readiness.ts";
import { href } from "./route.ts";
import { button, primary } from "./ui.tsx";

/**
 * In the composer's place while agents cannot answer: one title and one
 * action. Set Up opens the page that fixes it for someone who may fix it
 * there; anyone else may Tell an Admin, once a day, and is told once it is
 * done. It is still: it waits on a person. Read on demand (pages.ts): only
 * a workspace whose agents cannot answer needs it.
 */
export function NotReady({ ready }: { ready: Readiness }) {
  const tell = defaultCopy.supervision.fix;
  const [state, setState] = useState<"busy" | "told" | "failed">();
  return (
    <div className="flex flex-col items-center gap-3 px-6 text-center">
      <p className="font-medium text-aui-base text-aui-fg">{defaultCopy.home.notReady}</p>
      {ready.fix ? (
        <a href={href(ready.fix)} onClick={(event) => follow(event)} className={primary}>
          {defaultCopy.home.setUp}
        </a>
      ) : state === "told" ? (
        <output className="text-aui-sm text-aui-muted">{tell.told}</output>
      ) : (
        <>
          <button
            type="button"
            className={button}
            disabled={state === "busy"}
            onClick={() => {
              setState("busy");
              api.tellAdmin().then(
                () => setState("told"),
                (error) => {
                  // 409: they can answer by now. Read it again, and the composer comes back.
                  const answers = error instanceof ApiError && error.status === 409;
                  if (answers) void rereadReadiness(true);
                  setState(answers ? undefined : "failed");
                },
              );
            }}
          >
            {tell.tellAdmin}
          </button>
          {state === "failed" && (
            <p role="alert" className="text-aui-bad text-aui-xs">
              {tell.tellFailed}
            </p>
          )}
        </>
      )}
    </div>
  );
}
