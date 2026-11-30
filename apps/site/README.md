<p align="center">
  <h1 align="center">Humagen Site</h1>
  <p align="center">
    The withhumagen.com website: the product page, the deploy guide and the terms. Astro, static HTML.
    <br /><br />
    <a href="https://withhumagen.com">Visit Site</a>
    &middot;
    <a href="https://github.com/urmzd/humagen/issues">Report Bug</a>
    &middot;
    <a href="https://withhumagen.com/deploy">Deploy Guide</a>
  </p>
</p>

<p align="center">
  <a href="https://github.com/urmzd/humagen/actions/workflows/site.yml"><img src="https://github.com/urmzd/humagen/actions/workflows/site.yml/badge.svg" alt="Site"></a>
  &nbsp;
  <a href="../../LICENSE"><img src="https://img.shields.io/github/license/urmzd/humagen" alt="License"></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="showcase/demo-dark.png">
    <img src="showcase/demo-light.png" alt="The withhumagen.com home page: the headline The control plane for your team's agents, the Deploy Your Own button and the console below it" width="80%">
  </picture>
</p>
<p align="center"><em>The live site in Chrome at 1280 × 800, light and dark. Unedited.</em></p>

## Features

- **Three pages:** the product page (`/`), the deploy guide (`/deploy`) and the terms (`/terms`).
- **One content module.** Every fact and line of copy lives in `src/content/site.ts`. Pages, metadata and `/llms.txt` read it.
- **Search ready.** Canonical URLs, Open Graph and Twitter tags, JSON-LD, `robots.txt` and `sitemap.xml`.
- **Social previews drawn at build time.** Each page gets a 1200 × 630 card from its copy, the Humagen mark and the console's tokens.
- **Agent ready.** `/llms.txt` is the same content in plain text, generated from the content module.
- **The console's design system,** imported rather than copied: tokens, type, icons and buttons.
- **No client framework.** The only client JavaScript is Astro's link prefetch and a short inline script for arrival animations. Every page renders complete without it.

## Installation

### Prerequisites

| Requirement | Version                               |
| ----------- | ------------------------------------- |
| Node.js     | 22, as pinned in `.nvmrc`             |
| pnpm        | 11.6.0, as declared in `package.json` |

```sh
git clone https://github.com/urmzd/humagen.git
cd humagen
pnpm install                                # once, at the repository root
```

## Quick Start

```sh
pnpm --filter @humagen/site dev             # http://127.0.0.1:4321
```

## Usage

### Change the copy

Edit `src/content/site.ts`. The terms page's copy is in `src/content/terms.ts`, so that page keeps its own history. Write inline code in backticks and bold in `**`. `src/lib/inline.ts` renders both.

Facts come from the repository: the README, `docs/guides/deploy.md`, `docs/reference/spec.md` and the status table in `docs/architecture/overview.md`. The terms also come from `LICENSE` and `SECURITY.md`. When one of those changes, change the content module with it. Do not add a claim the repository does not support.

### Change a social preview

Edit the page's `card` in `src/content/site.ts`. `src/lib/og.ts` draws the card with satori and resvg. The file name carries a hash of the image, because the deploy caches images as immutable. `src/layouts/Base.astro` writes the Open Graph and Twitter tags.

### Refresh the console screens

Run `make showcase` from the repository root. It records real console screens and the hero video, light and dark, from a live preview on real models (`scripts/screens/showcase-live.ts`). Astro converts the screens to WebP at build time.

### Follow the design

- **Tokens and utilities** come from `@humagen/render-web/theme.css` through Tailwind. Use the console's classes, for example `bg-aui-bg`, `text-aui-muted` and `rounded-aui-lg`. Dark mode follows the system preference or `data-theme`.
- **Type** comes from `@humagen/render-web/fonts.css`: IBM Plex Sans for text and IBM Plex Mono for code, both under the SIL Open Font License 1.1 (`public/licenses/`).
- **Icons, the mark, agent initials and buttons** render to static markup at build time through `src/lib/console.ts`. React runs only during the build.
- **Favicons** in `public/` are copies of `apps/web/public`. A test fails if they drift.
- **One primary button per page,** in the accent. Everything else is an outline button or a text link.
- **Copy** follows `packages/components/src/copy.ts`: Title Case buttons, sentence case elsewhere.

## Development

| Command                                    | What it does                                                   |
| ------------------------------------------ | -------------------------------------------------------------- |
| `pnpm --filter @humagen/site dev`          | Runs the site with live reload.                                |
| `pnpm --filter @humagen/site build`        | Builds the static site into `apps/site/dist`.                  |
| `pnpm --filter @humagen/site preview`      | Serves `dist`.                                                 |
| `pnpm --filter @humagen/site test`         | Checks the content module.                                     |
| `pnpm --filter @humagen/site test:dist`    | Checks `dist`: preview tags, image sizes and JSON-LD.          |
| `pnpm --filter @humagen/site typecheck`    | Runs `tsc --noEmit`.                                           |

### Deploy

```
pull request ──► site.yml (build, tests) ──► merge to main ──► S3 sync ──► CloudFront invalidation
```

`.github/workflows/site.yml` builds the site on pull requests that touch it. On a push to `main` it uploads `dist` to the `withhumagen.com` S3 bucket and invalidates CloudFront. The deploy job needs the `AWS_ROLE_ARN` and `AWS_REGION` secrets. Without them the job is skipped.

Pages build to `dist/<page>/index.html`. CloudFront rewrites `/deploy` to `/deploy/index.html` and serves `404.html` for a missing page.

## Documentation

- [Deploy guide](../../docs/guides/deploy.md): the source for `/deploy`
- [Architecture overview](../../docs/architecture/overview.md): the status table the site cites
- [AGENTS.md](../../AGENTS.md): context and rules for AI coding agents

## License

[Apache-2.0](../../LICENSE)
