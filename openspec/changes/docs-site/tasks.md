Paths are relative to the repository root. Never create or edit files in `docs/users/` or
`docs/admin/` (the content is written separately).

## 1. The Astro site (design Decisions 1–6)

- [x] 1.1 `docs/site/package.json` (private, `astro` pinned exactly, scripts `dev`, `build`), `package-lock.json` from `npm install`; `.gitignore`: `docs/site/node_modules/`, `docs/site/.astro/`, `backend/internal/docs/dist/*` except `.gitkeep`
- [x] 1.2 `docs/site/astro.config.mjs`: `base: '/docs'`, `outDir: '../../backend/internal/docs/dist/site'`, `build.format: 'directory'`, `build.inlineStylesheets: 'never'`, `markdown.syntaxHighlight: false`, `devToolbar.enabled: false`, `vite.server.ws.path: '/docs/__hmr'` (Vite 8's name; `server.hmr.path` still works but logs a deprecation); the `astro:build:done` hook (alignment classes, link check, design Decisions 6 and 6a)
- [x] 1.3 `src/content.config.ts`: collections `users` and `admin` with the glob loader on `../users` and `../admin`, pattern `*.md`, `generateId` = file name without `.md`, throwing for a name outside `^[a-z0-9][a-z0-9-]*$`, schema `title`/`description`/`order`
- [x] 1.4 `src/sections.ts`: the two sections (key, title, blurb) and `pagesOf(section)` sorted by `order`, then title
- [x] 1.5 `src/layouts/Page.astro`: top bar (brand mark, PicoIDP, Documentation, section links), optional sidebar with the current page marked `aria-current="page"`, `<main>`; favicon `/static/favicon.svg`
- [x] 1.6 Pages: `index.astro` (overview: a two-sentence intro, both sections with every page's title and description), `[section]/index.astro`, `[section]/[slug].astro` (title as `<h1>`, description as lead), `404.astro`; "No pages yet." for an empty section
- [x] 1.7 `src/styles/docs.css`: the kit's tokens and base styles in plain CSS, light and dark by `prefers-color-scheme`, top bar, sidebar stacking below 48rem, Markdown body (tables, code, blockquote), font from `/static/roboto-condensed.woff2`
- [x] 1.8 Build with zero pages and with sample pages (in a scratch copy, never in `docs/users/` or `docs/admin/`): no `<script`, `<style` or ` style=` in the output

## 2. Serving (design Decision 7)

- [x] 2.1 `backend/internal/docs/docs.go`: `//go:embed all:dist`, `Site()`, `CSP`, `Mount(mux, site)` with the behaviour of the table in Decision 7 (trailing slash read from `r.URL.Path`, query kept on redirect); `dist/.gitkeep`
- [x] 2.2 `backend/internal/web/web.go`: `Deps.Docs fs.FS`; `docs.Mount` in the base host's routes only
- [x] 2.3 `backend/internal/docs/docs_test.go`: every row of Decision 7's table, the CSP on every response, 503 without a build
- [x] 2.4 `backend/internal/web`: `/docs/` 200 on the base host, 404 on the admin host (two-host fixture, `Deps.Docs` a `fstest.MapFS`)

## 3. Build and checks (design Decision 8)

- [x] 3.1 `deployment/Dockerfile`: `docsbuild` stage, copy into `gobuild`; `Dockerfile.dockerignore` admits `docs/site/`, `docs/users/`, `docs/admin/` without `node_modules` and `.astro`, and excludes `backend/internal/docs/dist/*` except `.gitkeep`; the Dockerfile's header comment
- [x] 3.2 `frontend/scripts/check.sh`: install and build `docs/site`, the inline-code guard (attribute anchored in a tag, with a message), `ASTRO_TELEMETRY_DISABLED=1`
- [x] 3.3 `development/dev`: `ui-check` installs `docs/site`'s dependencies under the shared lock; `prepare` creates `development/data/docs/node_modules`

## 4. Dev stack and docs (design Decision 9)

- [x] 4.1 `development/docker-compose.yml`: `docs` service (written out as in Decision 9: `astro dev` on 4430 with `--ignore-lock`, Traefik router on `/docs` and Vite's paths, priority 100 on the www hosts); the ui services mount `development/data/docs/node_modules`; `development/.env.example`: `DEV_DOCS_PORT`; `docker compose config` validates
- [x] 4.2 `development/air/idp.toml`: exclude `internal/docs/dist`
- [x] 4.3 `development/dev status`: the docs line
- [x] 4.4 `docs/development.md`: the docs service, building, the content contract in short, the harmless empty-collection warnings; `deployment/README.md`: `/docs/` in the image

## 5. Checks

- [x] 5.1 `development/dev check` passes
- [x] 5.2 `development/dev test` passes
- [x] 5.3 `development/dev ui-check` passes (includes the docs build)
- [x] 5.4 Live reload through Traefik checked with curl (the page, `/@vite/client`, the HMR path)
- [x] 5.5 `npx openspec validate docs-site --strict` passes
