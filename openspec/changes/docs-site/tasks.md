Paths are relative to the repository root. Never create or edit files in `docs/users/` or
`docs/admin/` (the content is written separately).

## 1. The Astro site (design Decisions 1–6)

- [ ] 1.1 `docs/site/package.json` (private, `astro` pinned exactly, scripts `dev`, `build`), `package-lock.json` from `npm install`; `.gitignore`: `docs/site/node_modules/`, `docs/site/.astro/`, `backend/internal/docs/dist/*` except `.gitkeep`
- [ ] 1.2 `docs/site/astro.config.mjs`: `base: '/docs'`, `outDir: '../../backend/internal/docs/dist/site'`, `build.format: 'directory'`, `build.inlineStylesheets: 'never'`, `markdown.syntaxHighlight: false`, `devToolbar.enabled: false`, `vite.server.hmr.path: '/docs/__hmr'`; the `astro:build:done` hook (alignment classes, link check, design Decisions 6 and 6a)
- [ ] 1.3 `src/content.config.ts`: collections `users` and `admin` with the glob loader on `../users` and `../admin`, pattern `*.md`, `generateId` = file name without `.md`, throwing for a name outside `^[a-z0-9][a-z0-9-]*$`, schema `title`/`description`/`order`
- [ ] 1.4 `src/sections.ts`: the two sections (key, title, blurb) and `pagesOf(section)` sorted by `order`, then title
- [ ] 1.5 `src/layouts/Page.astro`: top bar (brand mark, PicoIDP, Documentation, section links), optional sidebar with the current page marked `aria-current="page"`, `<main>`; favicon `/static/favicon.svg`
- [ ] 1.6 Pages: `index.astro` (overview: a two-sentence intro, both sections with every page's title and description), `[section]/index.astro`, `[section]/[slug].astro` (title as `<h1>`, description as lead), `404.astro`; "No pages yet." for an empty section
- [ ] 1.7 `src/styles/docs.css`: the kit's tokens and base styles in plain CSS, light and dark by `prefers-color-scheme`, top bar, sidebar stacking below 48rem, Markdown body (tables, code, blockquote), font from `/static/roboto-condensed.woff2`
- [ ] 1.8 Build with zero pages and with sample pages (in a scratch copy, never in `docs/users/` or `docs/admin/`): no `<script`, `<style` or ` style=` in the output

## 2. Serving (design Decision 7)

- [ ] 2.1 `backend/internal/docs/docs.go`: `//go:embed all:dist`, `Site()`, `CSP`, `Mount(mux, site)` with the behaviour of the table in Decision 7 (trailing slash read from `r.URL.Path`, query kept on redirect); `dist/.gitkeep`
- [ ] 2.2 `backend/internal/web/web.go`: `Deps.Docs fs.FS`; `docs.Mount` in the base host's routes only
- [ ] 2.3 `backend/internal/docs/docs_test.go`: every row of Decision 7's table, the CSP on every response, 503 without a build
- [ ] 2.4 `backend/internal/web`: `/docs/` 200 on the base host, 404 on the admin host (two-host fixture, `Deps.Docs` a `fstest.MapFS`)

## 3. Build and checks (design Decision 8)

- [ ] 3.1 `deployment/Dockerfile`: `docsbuild` stage, copy into `gobuild`; `Dockerfile.dockerignore` admits `docs/site/`, `docs/users/`, `docs/admin/` without `node_modules` and `.astro`, and excludes `backend/internal/docs/dist/*` except `.gitkeep`; the Dockerfile's header comment
- [ ] 3.2 `frontend/scripts/check.sh`: install and build `docs/site`, the inline-code guard (attribute anchored in a tag, with a message), `ASTRO_TELEMETRY_DISABLED=1`
- [ ] 3.3 `development/dev`: `ui-check` installs `docs/site`'s dependencies under the shared lock; `prepare` creates `development/data/docs/node_modules`

## 4. Dev stack and docs (design Decision 9)

- [ ] 4.1 `development/docker-compose.yml`: `docs` service (written out as in Decision 9: `astro dev` on 4430 with `--ignore-lock`, Traefik router on `/docs` and Vite's paths, priority 100 on the www hosts); the ui services mount `development/data/docs/node_modules`; `development/.env.example`: `DEV_DOCS_PORT`; `docker compose config` validates
- [ ] 4.2 `development/air/idp.toml`: exclude `internal/docs/dist`
- [ ] 4.3 `development/dev status`: the docs line
- [ ] 4.4 `docs/development.md`: the docs service, building, the content contract in short, the harmless empty-collection warnings; `deployment/README.md`: `/docs/` in the image

## 5. Checks

- [ ] 5.1 `development/dev check` passes
- [ ] 5.2 `development/dev test` passes
- [ ] 5.3 `development/dev ui-check` passes (includes the docs build)
- [ ] 5.4 Live reload through Traefik checked with curl (the page, `/@vite/client`, the HMR path)
- [ ] 5.5 `npx openspec validate docs-site --strict` passes
