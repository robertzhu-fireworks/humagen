import { defaultCopy } from "@humagen/components";
import { Button } from "@humagen/render-web/ui/button";
import { strToU8, zipSync } from "fflate";
import { type FormEvent, useState } from "react";
import { field, Label, Problem } from "./ui.tsx";

const refPattern = /^[a-zA-Z0-9][a-zA-Z0-9./:_-]*(?:@sha256:[a-f0-9]{64})?$/;
const digest = /@sha256:[a-f0-9]{64}$/;
const scriptLimit = 16 * 1024;

const tagged = (ref: string) =>
  refPattern.test(ref) && !digest.test(ref) && ref.lastIndexOf(":") > ref.lastIndexOf("/");

export function environmentRecipe(base: string, destination: string, setup: string) {
  if (!refPattern.test(base) || !digest.test(base) || !tagged(destination)) {
    throw new Error("Enter a pinned base image and a tagged destination.");
  }
  return {
    Containerfile: `FROM ${base}\nCOPY setup.sh /tmp/humagen-setup.sh\nRUN /bin/sh -eu /tmp/humagen-setup.sh && rm /tmp/humagen-setup.sh\n`,
    "setup.sh": `${setup.trim()}\n`,
    "build.sh": `#!/bin/sh\nset -eu\ncd -- "$(dirname -- "$0")"\ndocker build --network=none --file Containerfile --tag '${destination}' .\nprintf '%s\\n' 'Review the image, then publish it with docker push ${destination}.'\n`,
  };
}

export function EnvironmentRecipe({
  defaultRef,
  registries,
}: {
  defaultRef: string;
  registries: string[];
}) {
  const [base, setBase] = useState(digest.test(defaultRef) ? defaultRef : "");
  const [target, setTarget] = useState("");
  const [script, setScript] = useState("");
  const [problem, setProblem] = useState<string | null>(null);
  const [reading, setReading] = useState(false);
  const destination = target.trim();
  const ready =
    refPattern.test(base) &&
    digest.test(base) &&
    tagged(destination) &&
    registries.some((registry) => destination.startsWith(`${registry}/`)) &&
    script.trim().length > 0 &&
    !reading;
  const download = (event: FormEvent) => {
    event.preventDefault();
    if (!ready) return;
    const files = environmentRecipe(base, destination, script);
    const bytes = zipSync(
      Object.fromEntries(Object.entries(files).map(([name, content]) => [name, strToU8(content)])),
    );
    const url = URL.createObjectURL(new Blob([new Uint8Array(bytes)], { type: "application/zip" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = "humagen-environment.zip";
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  };
  return (
    <form className="flex min-w-0 flex-col gap-3" onSubmit={download} aria-label="Setup script">
      <Label
        text="Base image digest"
        hint="Enter the base image reference with its SHA-256 digest."
      >
        <input
          className={field}
          value={base}
          onChange={(event) => setBase(event.currentTarget.value.trim())}
          maxLength={512}
          spellCheck={false}
        />
      </Label>
      <Label text="Destination image" hint={`Use an approved registry. ${registries.join(", ")}`}>
        <input
          className={field}
          value={target}
          onChange={(event) => setTarget(event.currentTarget.value)}
          maxLength={512}
          spellCheck={false}
        />
      </Label>
      <Label text="Setup script">
        <textarea
          className={`${field} min-h-24 font-mono`}
          value={script}
          onChange={(event) => setScript(event.currentTarget.value)}
          maxLength={scriptLimit}
          disabled={reading}
          spellCheck={false}
        />
      </Label>
      <Label text={defaultCopy.images.scriptFile}>
        <input
          type="file"
          className={field}
          accept=".sh,.bash,.txt,text/plain"
          disabled={reading}
          onChange={(event) => {
            const file = event.currentTarget.files?.[0];
            event.currentTarget.value = "";
            if (!file) return;
            if (file.size > scriptLimit) {
              setProblem(defaultCopy.images.scriptTooLarge);
              return;
            }
            setProblem(null);
            setReading(true);
            void file
              .text()
              .then(setScript, () => setProblem(defaultCopy.images.scriptReadFailed))
              .finally(() => setReading(false));
          }}
        />
      </Label>
      <Problem message={problem} />
      <p className="text-aui-xs text-aui-muted">
        Build in your approved worker. The script runs with network access off. Keep secrets in your
        registry or personal connections.
      </p>
      <Button type="submit" className="self-end" disabled={!ready}>
        Download build files
      </Button>
    </form>
  );
}
