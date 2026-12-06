import { defaultCopy } from "@humagen/components";
import { ExternalLinkIcon, FileIcon } from "@humagen/renderweb";
import { type ReactNode, useEffect, useState } from "react";
import type { FileShare } from "../../../packages/client/src/generated/types.ts";
import { api, type ProjectView } from "./api.ts";
import { MemoryFiles } from "./MemoryFiles.tsx";
import { OperationPersonField } from "./OperationPersonField.tsx";
import { href, type Route } from "./route.ts";
import { savedFiles, sharedFileURL } from "./savedFiles.ts";
import {
  button,
  Confirm,
  Empty,
  field,
  Label,
  LoadMore,
  Page,
  Problem,
  Section,
  SkeletonRows,
  Tabs,
} from "./ui.tsx";

const words = defaultCopy.savedFiles;
type FilesRoute = Extract<Route, { page: "files" }>;
type Tab = NonNullable<FilesRoute["tab"]>;

const tabs: { id: Tab; label: string }[] = [
  { id: "mine", label: words.mine },
  { id: "deliverables", label: defaultCopy.navigation.deliverables },
  { id: "shared", label: words.shared },
  { id: "project", label: words.project },
  { id: "sources", label: words.sources },
];

export function FilesPage({
  route,
  projects,
  viewer,
  canShare,
  canBrowse,
  deliverables,
  onNavigate,
}: {
  route: FilesRoute;
  projects: ProjectView[];
  viewer: string;
  canShare: boolean;
  canBrowse: boolean;
  deliverables?: ReactNode;
  onNavigate: (route: FilesRoute) => void;
}) {
  const [unsaved, setUnsaved] = useState(false);
  const available = tabs.filter(({ id }) =>
    id === "deliverables" ? deliverables !== undefined : canBrowse,
  );
  const tab =
    route.tab === "deliverables"
      ? "deliverables"
      : !canBrowse
        ? "deliverables"
        : (route.tab ?? "mine");
  const choices = projects.filter((project) => project.name && !project.personal_owner);
  const project = choices.find((project) => project.name === route.project) ?? choices[0];
  const move = (next: FilesRoute) => {
    if (unsaved && !window.confirm(defaultCopy.memoryFiles.leaveDraft)) return;
    setUnsaved(false);
    onNavigate(next);
  };
  return (
    <Page
      title={words.title}
      tabs={
        <Tabs
          label={words.title}
          value={tab}
          tabs={available}
          onChange={(next) => move({ page: "files", tab: next })}
        />
      }
    >
      {tab === "mine" && (
        <MemoryFiles
          scope="my-files"
          file={route.file}
          onFile={(file) => onNavigate({ ...route, file })}
          onDraft={setUnsaved}
          fileActions={(file, version) =>
            canShare && (
              <FileActions
                key={JSON.stringify([file, version])}
                file={file}
                version={version}
                projects={choices}
                viewer={viewer}
              />
            )
          }
        />
      )}
      {tab === "shared" && (
        <div className="grid gap-6">
          <SharedFiles outgoing={false} canShare={canShare} />
          <SharedFiles outgoing canShare={canShare} />
        </div>
      )}
      {tab === "project" && (
        <div className="grid gap-5">
          {project ? (
            <>
              <Label text={words.projectPick}>
                <select
                  className={field}
                  value={project.name}
                  onChange={(event) => move({ page: "files", tab, project: event.target.value })}
                >
                  {choices.map((choice) => (
                    <option key={choice.name} value={choice.name}>
                      {choice.title ?? choice.name}
                    </option>
                  ))}
                </select>
              </Label>
              <MemoryFiles
                key={project.name}
                scope="project-files"
                project={project.name}
                file={route.file}
                onFile={(file) => onNavigate({ ...route, project: project.name, file })}
                onDraft={setUnsaved}
                fileActions={(file, version) =>
                  canShare && <VerifyVersion file={file} version={version} project={project.name} />
                }
              />
            </>
          ) : (
            <Empty title={words.projectPick} />
          )}
        </div>
      )}
      {tab === "deliverables" && (deliverables ?? <Problem message={defaultCopy.noPermission} />)}
      {tab === "sources" && (
        <div className="flex flex-wrap gap-2">
          <a className={button} href={href({ page: "connections" })}>
            <ExternalLinkIcon size={16} />
            {words.connectApps}
          </a>
          <a className={button} href={href({ page: "knowledge" })}>
            <ExternalLinkIcon size={16} />
            {words.connectKnowledge}
          </a>
        </div>
      )}
    </Page>
  );
}

function VerifyVersion({
  file,
  version,
  project,
}: {
  file: string;
  version: number;
  project?: string;
}) {
  return (
    <a className={button} href={href({ page: "new", verify: { file, version, project } })}>
      {words.verify}
    </a>
  );
}

function FileActions({
  file,
  version,
  projects,
  viewer,
}: {
  file: string;
  version: number;
  projects: ProjectView[];
  viewer: string;
}) {
  const [action, setAction] = useState<"share" | "publish">();
  const [recipient, setRecipient] = useState("");
  const [project, setProject] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  async function submit() {
    if (busy || !action) return;
    setBusy(true);
    setError("");
    try {
      if (action === "share") {
        await savedFiles.share(recipient, file, version);
        setNotice(words.sharedVersion);
      } else {
        await savedFiles.copy({ scope: "project-files", project }, file, {
          kind: "my-files",
          file,
          version,
        });
        setNotice(words.published);
      }
      setAction(undefined);
    } catch (error) {
      setError(error instanceof Error ? error.message : words.failed);
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <VerifyVersion file={file} version={version} />
      <button
        type="button"
        className={button}
        onClick={() => {
          setAction("share");
          setNotice("");
          setError("");
        }}
      >
        {words.share}
      </button>
      {projects.length > 0 && (
        <button
          type="button"
          className={button}
          onClick={() => {
            setAction("publish");
            setNotice("");
            setError("");
          }}
        >
          {words.publish}
        </button>
      )}
      {action && (
        <form
          className="grid w-full gap-3 rounded-aui border border-aui-border p-3"
          onSubmit={(event) => {
            event.preventDefault();
            void submit();
          }}
        >
          {action === "share" ? (
            <>
              <p className="text-sm text-aui-muted">{words.shareNote}</p>
              <OperationPersonField
                label={words.shareFind}
                value={recipient}
                disabled={busy}
                onChange={setRecipient}
              />
            </>
          ) : (
            <Label text={words.projectPick}>
              <select
                className={field}
                value={project}
                disabled={busy}
                onChange={(event) => setProject(event.target.value)}
              >
                <option value="">{words.projectPick}</option>
                {projects.map((project) => (
                  <option key={project.name} value={project.name}>
                    {project.title ?? project.name}
                  </option>
                ))}
              </select>
            </Label>
          )}
          <Problem message={error || null} />
          <div className="flex flex-wrap gap-2">
            <button
              type="submit"
              className={button}
              disabled={
                busy || (action === "share" ? !recipient || recipient === viewer : !project)
              }
            >
              {action === "share" ? words.share : words.publish}
            </button>
            <button
              type="button"
              className={button}
              disabled={busy}
              onClick={() => setAction(undefined)}
            >
              {defaultCopy.memoryFiles.cancel}
            </button>
          </div>
        </form>
      )}
      {notice && (
        <p role="status" className="w-full text-sm text-aui-muted">
          {notice}
        </p>
      )}
    </>
  );
}

function SharedFiles({ outgoing, canShare }: { outgoing: boolean; canShare: boolean }) {
  const [rows, setRows] = useState<FileShare[]>();
  const [next, setNext] = useState("");
  const [retry, setRetry] = useState(0);
  const [problem, setProblem] = useState("");
  const [revoke, setRevoke] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    let live = true;
    savedFiles.listShares(outgoing).then(
      (result) => {
        if (live) {
          setRows(result.shares);
          setNext(result.next);
          setProblem("");
        }
      },
      () => {
        if (live) setProblem(words.failed);
      },
    );
    return () => {
      live = false;
    };
  }, [outgoing, retry]);

  async function loadMore() {
    setBusy(true);
    try {
      const result = await savedFiles.listShares(outgoing, next);
      setRows((current) => [...(current ?? []), ...result.shares]);
      setNext(result.next);
      setProblem("");
    } catch {
      setProblem(words.failed);
    } finally {
      setBusy(false);
    }
  }

  async function revokeShare(id: string) {
    setBusy(true);
    try {
      await savedFiles.revoke(id);
      setRows((current) => current?.filter((share) => share.id !== id));
      setRevoke("");
    } catch (error) {
      setProblem(error instanceof Error ? error.message : words.failed);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Section title={outgoing ? words.outgoing : words.shared}>
      <Problem message={problem || null} />
      {problem && !rows && (
        <button type="button" className={button} onClick={() => setRetry((n) => n + 1)}>
          {words.retry}
        </button>
      )}
      {!rows && !problem && <SkeletonRows count={3} />}
      {rows?.length === 0 && <Empty title={outgoing ? words.outgoingEmpty : words.incomingEmpty} />}
      {rows?.map((share) => (
        <div
          key={share.id}
          className="flex flex-wrap items-center justify-between gap-3 border-b border-aui-border py-3"
        >
          <div className="flex min-w-0 items-start gap-2">
            <FileIcon size={16} className="mt-1 shrink-0" />
            <div className="min-w-0">
              <p className="break-all">{share.file}</p>
              <p className="text-xs text-aui-muted">
                {words.version(share.version)}
                {(outgoing ? share.recipient : share.owner) &&
                  ` · @${outgoing ? share.recipient : share.owner}`}
              </p>
            </div>
          </div>
          {outgoing ? (
            canShare &&
            (revoke === share.id ? (
              <Confirm
                question={words.revoke}
                action={words.revoke}
                onKeep={() => setRevoke("")}
                onConfirm={() => {
                  if (!busy) void revokeShare(share.id);
                }}
              />
            ) : (
              <button type="button" className={button} onClick={() => setRevoke(share.id)}>
                {words.revoke}
              </button>
            ))
          ) : (
            <a className={button} href={sharedFileURL(share.id)}>
              {words.download}
            </a>
          )}
        </div>
      ))}
      {next && <LoadMore busy={busy} onMore={() => void loadMore()} />}
    </Section>
  );
}
