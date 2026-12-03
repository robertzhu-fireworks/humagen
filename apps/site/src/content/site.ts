// Every fact the site states lives here, so the pages, their metadata and
// llms.txt say the same thing. Inline code is written in backticks and
// rendered by src/lib/inline.ts. The repository is the source of truth:
// README.md, docs/guides/deploy.md, docs/reference/spec.md and the status
// table in docs/architecture/overview.md. The terms page's text is in
// terms.ts, beside this file, so its history is its own.

export const site = {
  name: "Humagen",
  url: "https://withhumagen.com",
  repo: "https://github.com/urmzd/humagen",
  license: "Apache-2.0",
  releases: "https://github.com/urmzd/humagen/releases",
  tagline: "See how models behave on your own systems",
  summary:
    "Humagen is a self-hosted workspace for running agents on real work. Watch what they do, decide what they can change, and keep the record of each run.",
};

/** A link into the repository's docs on GitHub. */
export const doc = (path: string) => `${site.repo}/blob/main/${path}`;

/** A page's social preview card (src/lib/og.ts): a title and one line. */
export type Card = { title: string; line: string };

export type Page = { path: string; title: string; description: string; card?: Card };

export const pages = {
  home: {
    path: "/",
    title: `Humagen | ${site.tagline}`,
    description: site.summary,
    card: {
      title: site.tagline,
      line: "Run agents on your work, watch what they do, and keep what works.",
    },
  },
  terms: {
    path: "/terms",
    title: "Terms | Humagen",
    description:
      "What the Apache License 2.0 gives you, what an AI answer is, and who answers for a Humagen deployment.",
    card: {
      title: "Terms",
      line: "Open source under the Apache License 2.0, self-hosted. AI answers can be wrong.",
    },
  },
} satisfies Record<string, Page>;

/** The published guides, and where questions go. */
export const docs = { label: "Docs", href: "https://docs.withhumagen.com/" };
export const deployment = {
  href: `${docs.href}guides/deploy/`,
  privateVmHref: `${docs.href}guides/deploy-gcp-vm/`,
};
export const help = { label: "Ask on GitHub", href: `${site.repo}/issues` };

/** Button labels are Title Case, as in the console; a text link is sentence case. */
export const actions = {
  docs: "Read the docs",
  run: "See a run",
};

export const hero = {
  title: site.tagline,
  lede: pages.home.card.line,
  status: "Open source under Apache 2.0.",
};

/** A text link in a chapter: sentence case, to the page that owns the detail. */
export type Link = { label: string; href: string };

export const journey = {
  heading: "From the request to the record",
  chapters: [
    {
      id: "request",
      title: "Give agents real work",
      body: "Start with a task your team already does and the context an agent needs to do it.",
      alt: "A request to check IANA’s Example Domains page in the Humagen conversation.",
      outcome: "Public-web requests failed.",
      caption: "Web Researcher could not reach IANA’s Example Domains page or the search service.",
      links: [{ label: "Projects and sessions", href: `${docs.href}architecture/projects/` }],
    },
    {
      id: "parallel",
      title: "Watch agents work in parallel",
      body: "See who each agent calls and what each one contributes to the answer.",
      alt: "The release handoff’s Details panel lists one call for Release Writer and one for Release Reviewer.",
      outcome: "Two agents got tasks in the same turn.",
      caption: "Release Lead asked one to identify the blocker and the other to draft the handoff.",
      links: [{ label: "Agent operations", href: `${docs.href}architecture/agent-operations/` }],
    },
    {
      id: "approval",
      title: "Put a person in charge of changes",
      body: "Choose which actions can proceed and which need a person’s approval.",
      alt: "The Travel Clerk run is waiting for a person to approve a file write.",
      outcome: "A file write waited for approval.",
      caption: "Travel Clerk had drafted a refund request from sample booking records.",
      links: [
        {
          label: "Action policies",
          href: `${docs.href}architecture/agent-operations/#controls-and-action-policy`,
        },
      ],
    },
    {
      id: "record",
      title: "Keep the result and its record",
      body: "Read the answer alongside the requests and replies that produced it. Run the next test on infrastructure you control.",
      alt: "The Records agent reports the saved chronology and the conversation keeps its file activity.",
      outcome: "The checker rejected the CSV’s columns.",
      caption: "Records saved a chronology from six sample files.",
      links: [{ label: "Deployment guides", href: deployment.href }],
    },
  ],
};
