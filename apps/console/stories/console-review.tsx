import { type CSSProperties, useEffect, useRef, useState } from "react";
import "./console-review.css";

type AuditRoute = { group: string; name: string; route: string };
type Fixture = {
  origin: string;
  paths: { session: string; approval: string; review: string; choice: string; reply: string };
};
type Manifest = { before: Fixture; after: Fixture; routes: AuditRoute[] };

const sizes = {
  desktop: [1280, 800],
  split: [1024, 800],
  phone: [390, 844],
} as const;
const references = {
  approval: {
    label: "Human in the loop",
    url: "https://aiuxplayground.com/pattern/human-in-the-loop",
  },
  activity: { label: "Tool Use", url: "https://aiuxplayground.com/pattern/tool-use" },
  layout: { label: "Better Layout", url: "https://aiuxplayground.com/skills/better-layout" },
  stop: {
    label: "Interrupt and Resume",
    url: "https://aiuxplayground.com/pattern/interrupt-and-resume",
  },
} as const;

const curated: AuditRoute[] = [
  { group: "Live design review", name: "File approval", route: "/messages/:approval" },
  { group: "Live design review", name: "Yes or no question", route: "/messages/:choice" },
  { group: "Live design review", name: "Written reply", route: "/messages/:reply" },
  { group: "Live design review", name: "Agent activity", route: "/messages/:session?panel=steps" },
  {
    group: "Live design review",
    name: "Workbench changes",
    route: "/messages/:session?panel=details&bench=changes",
  },
  { group: "Live design review", name: "Workspace controls", route: "/agent-controls" },
  { group: "Live design review", name: "Agent assignments", route: "/settings/workspace" },
  {
    group: "Live design review",
    name: "Unavailable artifact",
    route: "/artifacts/no-such-artifact",
  },
  { group: "Live design review", name: "Launch review", route: "/messages/:review" },
];

function appUrl(fixture: Fixture, route: string) {
  const origin = new URL(fixture.origin);
  if (origin.protocol !== "http:" || origin.hostname !== "127.0.0.1") {
    throw new Error("Review fixtures must be local.");
  }
  return new URL(
    route
      .replace(":session", fixture.paths.session)
      .replace(":approval", fixture.paths.approval)
      .replace(":review", fixture.paths.review)
      .replace(":choice", fixture.paths.choice)
      .replace(":reply", fixture.paths.reply)
      .replace("/agents/launch-helper", "/agents/screens-writer"),
    origin,
  ).href;
}

function Frame({
  name,
  url,
  size,
  generation,
}: {
  name: string;
  url: string;
  size: readonly [number, number];
  generation: number;
}) {
  const stage = useRef<HTMLDivElement>(null);
  const [zoom, setZoom] = useState(1);
  const [width, height] = size;
  useEffect(() => {
    if (!stage.current) return;
    const target = stage.current;
    const update = () => setZoom(Math.min(1, target.clientWidth / width));
    const observer = new ResizeObserver(update);
    observer.observe(target);
    update();
    return () => observer.disconnect();
  }, [width]);
  return (
    <section className="review-panel" aria-label={name}>
      <header>
        <h2>{name}</h2>
        <a href={url} target="_blank" rel="noreferrer">
          Open console
        </a>
      </header>
      <div ref={stage} className="review-stage" style={{ height: height * zoom } as CSSProperties}>
        <iframe
          key={generation}
          title={name}
          src={url}
          width={width}
          height={height}
          style={{ transform: `translateX(-50%) scale(${zoom})` }}
        />
      </div>
    </section>
  );
}

export function ConsoleReview({
  route,
  reference,
}: {
  route: string;
  reference: keyof typeof references;
}) {
  const [manifest, setManifest] = useState<Manifest>();
  const [failed, setFailed] = useState(false);
  const [selection, setSelection] = useState(route);
  const [viewport, setViewport] = useState<keyof typeof sizes>("desktop");
  const [generation, setGeneration] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    fetch("./review/review.json", { signal: controller.signal })
      .then((result) => {
        if (!result.ok) throw new Error("Local fixtures unavailable.");
        return result.json() as Promise<Manifest>;
      })
      .then(setManifest)
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, []);
  useEffect(() => setSelection(route), [route]);
  if (failed)
    return (
      <p className="review-message">Start the local review fixtures before opening this story.</p>
    );
  if (!manifest)
    return (
      <p className="review-message" role="status">
        Loading comparison…
      </p>
    );
  const groups = new Map<string, AuditRoute[]>();
  for (const screen of [...curated, ...manifest.routes]) {
    const group = groups.get(screen.group);
    if (group) group.push(screen);
    else groups.set(screen.group, [screen]);
  }
  const activeReference = /:(approval|choice|reply)$/.test(selection)
    ? references.approval
    : selection.includes("bench=")
      ? references.layout
      : selection.includes("panel=steps")
        ? references.activity
        : references[reference];

  return (
    <main className="console-review">
      <header className="review-heading">
        <h1>Humagen console comparison</h1>
        <a href={activeReference.url} target="_blank" rel="noreferrer">
          {activeReference.label} ↗
        </a>
      </header>
      <div className="review-toolbar">
        <label>
          Screen
          <select
            aria-label="Screen"
            value={selection}
            onChange={(event) => setSelection(event.target.value)}
          >
            {[...groups].map(([group, screens]) => (
              <optgroup key={group} label={group}>
                {screens.map((screen) => (
                  <option key={screen.name} value={screen.route}>
                    {screen.name.replaceAll("-", " ")}
                  </option>
                ))}
              </optgroup>
            ))}
          </select>
        </label>
        <label>
          Viewport
          <select
            aria-label="Viewport"
            value={viewport}
            onChange={(event) => setViewport(event.target.value as keyof typeof sizes)}
          >
            <option value="desktop">Desktop · 1280</option>
            <option value="split">Desktop · 1024</option>
            <option value="phone">Phone · 390</option>
          </select>
        </label>
        <button type="button" onClick={() => setGeneration((n) => n + 1)}>
          Reload both
        </button>
      </div>
      <div className="review-frames">
        <Frame
          name="Before"
          url={appUrl(manifest.before, selection)}
          size={sizes[viewport]}
          generation={generation}
        />
        <Frame
          name="Updated"
          url={appUrl(manifest.after, selection)}
          size={sizes[viewport]}
          generation={generation}
        />
      </div>
    </main>
  );
}
