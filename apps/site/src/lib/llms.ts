// Builds llms.txt from the same content module the pages render, so the
// agent-readable summary cannot drift from the site.
import {
  alternatives,
  architecture,
  deployIntro,
  doc,
  docs,
  help,
  hero,
  journey,
  limits,
  pages,
  policySnippet,
  prerequisites,
  site,
  sizing,
  steps,
} from "../content/site.ts";
import { terms, termsDate } from "../content/terms.ts";

const url = (path: string) => new URL(path, site.url).href;
const fence = (lang: string, text: string) => `\`\`\`${lang}\n${text}\n\`\`\``;

export function llmsTxt(): string {
  const out: string[] = [];
  out.push(`# ${site.name}`, "", `> ${site.summary}`, "", hero.lede, "", hero.status, "");

  out.push("## Pages", "");
  out.push(`- [${pages.home.title}](${url(pages.home.path)}): ${pages.home.description}`);
  out.push(`- [${pages.deploy.title}](${url(pages.deploy.path)}): ${pages.deploy.description}`);
  out.push(`- [${pages.terms.title}](${url(pages.terms.path)}): ${pages.terms.description}`);
  out.push(`- [Releases](${site.releases}): dated release history`);
  out.push(`- [Source on GitHub](${site.repo}): code, docs and issues, ${site.license}`);
  out.push(`- [Spec reference](${doc("docs/reference/spec.md")}): every setting`);
  out.push(`- [Documentation](${docs.href}): guides, architecture and reference`);
  out.push(`- [${help.label}](${help.href}): questions and bug reports`, "");

  out.push(`## ${journey.heading}`, "");
  for (const chapter of [
    journey.session,
    journey.agents,
    journey.review,
    journey.deploy,
  ] as const) {
    out.push(`### ${chapter.title}`, chapter.body, "");
    if ("guide" in chapter) out.push(`[${chapter.guide.label}](${chapter.guide.href})`, "");
    if ("items" in chapter) {
      for (const item of chapter.items) {
        const term = "href" in item ? `[${item.label}](${item.href})` : `**${item.label}**`;
        out.push(`- ${term}: ${item.body}`);
      }
      out.push("");
    }
  }

  out.push("## Deploy guide", "", ...deployIntro.flatMap((p) => [p, ""]));
  out.push("### Prerequisites", "", ...prerequisites.map((p) => `- ${p}`), "", sizing, "");
  out.push("### Architecture", "", architecture.caption, "");
  for (const z of architecture.zones) {
    out.push(`- ${z.name}`, ...z.items.map((i) => `  - ${i}`));
  }
  out.push("");
  steps.forEach((s, i) => {
    out.push(`### ${i + 1}. ${s.title}`, "", ...s.body.flatMap((p) => [p, ""]));
    if (s.code) out.push(`${s.code.label}:`, "", fence(s.code.lang, s.code.text), "");
    for (const p of s.after ?? []) out.push(p, "");
    if (s.id === "sign-in") {
      out.push(`${policySnippet.label}:`, "", fence(policySnippet.lang, policySnippet.text), "");
    }
  });

  out.push(`## ${alternatives.heading}`, "", alternatives.intro, "");
  for (const r of alternatives.rows) {
    out.push(`- ${r.name} (${r.when}): ${r.what} [${r.link.label}](${r.link.href})`);
  }
  out.push("");

  out.push(`## ${limits.heading}`, "", limits.intro, "");
  for (const l of limits.items) out.push(`- ${l}`);
  out.push("", `[${limits.link.label}](${limits.link.href})`, "");

  out.push(`## ${terms.heading}`, "", `${terms.changed} ${termsDate()}.`, "");
  out.push(...terms.intro.flatMap((p) => [p, ""]));
  for (const t of terms.sections) {
    out.push(`### ${t.title}`, "", ...t.body.flatMap((p) => [p, ""]));
    for (const l of t.links ?? []) out.push(`[${l.label}](${l.href})`, "");
  }
  return out.join("\n");
}
