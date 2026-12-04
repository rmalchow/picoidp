## Context

### What exists today

The binary already serves two web apps that are built by another tool chain and compiled into it:

```
frontend/ (Angular workspace)
   ng build profile  ─────►  backend/internal/spa/dist/profile/   ┐
   ng build admin    ─────►  backend/internal/spa/dist/admin/     ├─ //go:embed all:dist  (backend/internal/spa/spa.go)
                             backend/internal/spa/dist/.gitkeep   ┘   committed, so the embed pattern
                                                                      matches on a fresh checkout
```

- `spa.App("profile")` returns the build as an `fs.FS`, or `ok == false` when there is none;
  `spa.Handler` then answers 503 "the profile app is not built into this binary". So `go build`,
  `go vet` and `go test` never need Node (`backend/scripts/check.sh` builds `cmd/idp` on a checkout
  without any app build).
- The release image (`deployment/Dockerfile`) has a `uibuild` stage on `node:24-alpine` that runs
  `ng build`; the `gobuild` stage copies `backend/internal/spa/dist` from it *after* copying
  `backend/`, so only the fresh build is embedded.
- Locally, `development/dev ui-check` runs `frontend/scripts/check.sh` inside a one-off `profile-ui`
  container (`node:24-bookworm-slim`, repository mounted at `/src`), whose `ng build` writes into the
  bind-mounted `backend/internal/spa/dist/`. CI's `frontend:check` job runs the same script on the same
  image. Air (`development/air/idp.toml`) excludes `internal/spa/dist`, so a local build does not
  restart the dev binary in a loop.
- In the dev stack, Traefik routes by docker labels: the `idp` router takes every path on
  `www.$BASE_DOMAIN` (and `www.idp.localhost`), and the `profile-ui` router takes
  `PathPrefix(/profile)` on the same hosts with `priority=100`, which beats the host-only rule, so
  `/profile/…` hits `ng serve` and `/login`, `/api/me` stay with the idp.

### The page headers today

`backend/internal/web/web.go` sends on every server-rendered page:

```
Content-Security-Policy: default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'
```

`default-src 'none'` with no `script-src` means **no script runs at all**; `style-src 'self'` without
`'unsafe-inline'` means **no `<style>` element and no `style="…"` attribute** is applied, only
stylesheets loaded from the idp's own origin. The two apps get a looser policy (`spa.CSP`,
`style-src 'self' 'unsafe-inline'` because Angular inlines component styles).

### Two hosts

With `IDP_ADMIN_URL` set (dev: `https://admin.$BASE_DOMAIN`), the server splits by `Host`
(`server.byHost`): the admin host serves only the admin app and API, its sign-in, avatars, theme files,
`/static/…` and health, and answers 404 to everything else (platform spec, *Host routing*). The base
host serves everything else. `/static/roboto-condensed.woff2` (the font the sign-in pages use) and
`/static/favicon.svg` are served on both hosts by `mountShared`.

## Goals / Non-Goals

**Goals**

- A static documentation site with an overview and two sections (users, admin), built by Astro from
  Markdown files in `docs/users/` and `docs/admin/`, looking like the admin app.
- Served by the binary from an embedded build under `/docs/`, under a script-free CSP.
- Built in the release image; built and checked by `dev ui-check` and CI; live-reloaded in the dev
  stack behind Traefik.
- Works with zero pages in either section, so the infrastructure lands before (or alongside) the content.

**Non-Goals**

- Writing the content (`docs/users/*.md`, `docs/admin/*.md`): done separately, against the contract
  in Decision 2.
- Search, a light/dark switch, versioned docs, translations: each needs JavaScript or a second build.
- Theming the docs per deployment (the login theme's name, accent and logo): the site is built once,
  in the image, before any deployment exists.
- Serving `/docs/` on the admin host (Decision 7).

## Decisions

### 1. Plain Astro, not Starlight

The site is a plain Astro project (`docs/site/`) with one dependency, `astro`, pinned to an exact
version (`7.4.14` at the time of writing) with a committed `package-lock.json`. It has five page
files and one layout:

```
docs/site/
  package.json            "astro": "7.4.14", scripts dev / build
  astro.config.mjs        base /docs, static output, outDir ../../backend/internal/docs/dist/site
  src/content.config.ts   the two collections and their schema (Decision 2)
  src/sections.ts         the two sections: key, title, blurb; pages sorted by order
  src/layouts/Page.astro  <html>, the top bar, the optional sidebar, <main>
  src/pages/index.astro             /docs/: a two-sentence fixed intro and both sections' listings
  src/pages/[section]/index.astro   /docs/users/, /docs/admin/
  src/pages/[section]/[slug].astro  /docs/users/<slug>/, /docs/admin/<slug>/
  src/pages/404.astro               404.html
  src/styles/docs.css     the whole look (Decision 5)
```

`[section]` and `[slug]` are Astro's *dynamic routes*: one file produces many pages, and its
`getStaticPaths()` lists them at build time (`{ section: 'users', slug: 'passkeys' }` →
`users/passkeys/index.html`). Both sections share one template, so they cannot drift apart.

**Rejected: Starlight** (Astro's documentation theme). It is the obvious choice for a docs site, but:

- It owns the content layout: its loader reads `src/content/docs/` and derives sections from
  subdirectories there. Content outside the project needs a custom loader feeding Starlight's
  `docs` collection *and* its own frontmatter schema (`sidebar.order` instead of `order`, `title`
  required, `description` optional), which changes the contract the writers already follow.
- It ships JavaScript and inline code: a theme picker that runs an inline `<script>` before paint (to
  avoid a flash of the wrong theme), a mobile-menu toggle, Pagefind search (a script plus a
  WebAssembly module), and Expressive Code, which emits inline `style` attributes. Under this idp's CSP
  each of those is blocked; making them work means `'unsafe-inline'` or hashes per build, i.e. a
  weaker or build-coupled policy for a page that needs none of it.
- It brings Expressive Code, Pagefind, i18n and a component library: several times the packages of
  plain Astro for features this site does not use. (Plain Astro already pulls `sharp` as an optional
  dependency for its image pipeline; Starlight adds nothing there.)

**Rejected: rendering Markdown in Go** (goldmark plus `html/template`, at start or at build). No Node in
the image at all, but the owner asked for Astro by name, and it means a new Go dependency and a
hand-built index/sidebar generator, i.e. more code in the binary that serves sign-ins.

**Rejected: the site inside the Angular workspace** (a third app in `frontend/`). It would share
`node_modules` and the kit's SCSS, but needs a Markdown renderer dependency anyway, ships an SPA
(JavaScript) for static text, and couples the docs build to Angular upgrades.

**Rejected: a separate container in production** (nginx or `astro preview` behind Traefik). The owner
chose "embedded in the idp binary", and the deployment stays one image.

### 2. The content contract

The writers follow this exactly; the build enforces what can be enforced.

| What | Rule | Enforced by |
|---|---|---|
| Location | `docs/users/<slug>.md` or `docs/admin/<slug>.md`, flat | glob pattern `*.md`: Markdown files in subdirectories are not pages |
| File name | lower-case letters, digits and hyphens, starting with a letter or digit (`^[a-z0-9][a-z0-9-]*$`) | `generateId` throws, failing the build and naming the file |
| URL | `/docs/<section>/<slug>/`, slug = file name without `.md`, unchanged | `generateId` returns the file name minus `.md` |
| `title` | string, required | schema: the build fails naming the file and `title` |
| `description` | string, required | schema |
| `order` | number, required, unquoted (`order: "2"` is a string and fails); ascending; ties by title | schema; `sections.ts` sorts |
| Body | plain Markdown with GFM (tables, fenced code, autolinks, strikethrough) | Astro's Markdown pipeline (remark-gfm is built in) |
| Links | absolute: `/docs/users/<slug>/`, `/docs/admin/<slug>/`, optionally with `#heading-id` (GitHub-style ids: lower-case, spaces to hyphens, punctuation dropped: `## Who may sign in` → `#who-may-sign-in`) | the build fails on a link to a page or heading id that does not exist (Decision 6a) |
| Images | optional; a relative path to a file beside the page (`![Sign-in page](./sign-in.png)`) | Astro's image pipeline: served as `/docs/_astro/sign-in.<hash>.webp`; a missing file fails the build |

Worked example. `docs/users/passkeys.md`:

```markdown
---
title: Passkeys
description: Sign in with your fingerprint, face or a security key instead of a password.
order: 3
---

## Adding a passkey

Open **Security** in [My profile](/docs/users/my-profile/) and choose **Add a passkey**.

| Browser | Works |
|---|---|
| Firefox | yes |
```

becomes `/docs/users/passkeys/`: the top bar, a sidebar listing every users page by `order` with
"Passkeys" marked as current, then `<h1>Passkeys</h1>`, the description as a lead paragraph, and the
rendered body. The layout renders `title` as the page's only `<h1>`, so a body's headings start at
`##` (a body that starts with `# …` gets a second `<h1>`; that is a content issue, not a build error).

The same file appears on `/docs/users/` and on `/docs/` as a list item: the title as a link and the
description beneath.

Missing `order`:

```
[InvalidContentEntryDataError] users → passkeys data does not match collection schema.
  order: Required
```

The default `generateId` would slugify the path (`Passkeys.md` → `passkeys`); the contract says
"slug = file name", so a custom `generateId` keeps the name as it is, and refuses a name outside
`^[a-z0-9][a-z0-9-]*$`. The refusal is not pedantry: the file name becomes a directory under
`backend/internal/docs/dist/site/`, and `go:embed` rejects paths containing characters such as
`'`, `:`, `*` or `?` (`what's-new.md` → "invalid name"). Without the check, a writer's file name would
fail `backend/scripts/check.sh` and the release image, far from the file; with it, the Astro build
says `docs/users/what's-new.md: file name must match ^[a-z0-9][a-z0-9-]*$`.

**Empty sections.** With no files (or no directory yet), the glob loader logs a warning (and every
listing of the collection logs "The collection … does not exist or is empty"; harmless) and the
collection is empty. The section index then says "No pages yet.", the overview says the same under
that section's heading, and no `<slug>` pages are generated. The build succeeds.

### 3. Content outside the project

`docs/site/src/content.config.ts`:

```ts
const page = z.object({ title: z.string(), description: z.string(), order: z.number() });
const collection = (dir: string) => defineCollection({
  loader: glob({ pattern: '*.md', base: `../${dir}`, generateId: ({ entry }) => entry.replace(/\.md$/, '') }),
  schema: page,
});
export const collections = { users: collection('users'), admin: collection('admin') };
```

The glob loader's `base` is resolved against the project root (`docs/site/`), so `../users` is
`docs/users/`. Astro forbids patterns starting with `../` but explicitly allows a `base` outside the
project. In `astro dev` the loader adds `base` to the file watcher, so editing `docs/users/passkeys.md`
re-renders the page without a restart (checked with Astro 7.4).

### 4. Base path and URLs

`base: '/docs'` and `build.format: 'directory'`: every page is `<path>/index.html`, and Astro prefixes
its own asset URLs with `/docs/` (`/docs/_astro/Page.D2kq9x1a.css`). The site's own links are written
as absolute `/docs/…` paths, like the content's, so a page is correct wherever the reader enters.
`trailingSlash` stays Astro's default (`ignore`) so `astro dev` answers both forms; in production the
Go handler redirects the slashless form (Decision 6).

### 5. Look: the admin app's tokens in one plain stylesheet

`src/styles/docs.css` is plain CSS, written from `frontend/projects/kit/src/styles/_tokens.scss` and
`_base.scss`: the same palette (`--gray-*`, `--blue-*`), the same semantic tokens (`--color-bg`,
`--color-surface`, `--color-text`, `--color-link`, …), the same type scale (body 15px Roboto Condensed)
and radii, and the top bar of `kit/src/top-bar.ts` (brand mark drawn in CSS, "PicoIDP", sub-title
"Documentation"). Dark values apply under `@media (prefers-color-scheme: dark)`; there is no switch.

| Element | Light | Dark |
|---|---|---|
| page background | `#f6f7f9` | `#0e1116` |
| card / top bar | `#ffffff` | `#161a20` |
| text | `#161a20` | `#e6e9ee` |
| link | `#0b5cad` | `#7ab4ff` |

The font comes from `/static/roboto-condensed.woff2` and the favicon from `/static/favicon.svg`, which
the idp already serves on every host (`mountShared`). The CSS references them by absolute URL; Vite
leaves an unresolvable absolute URL as it is (one build warning). In `astro dev` behind Traefik those
paths go to the idp too; on the bare dev port (`127.0.0.1:4430`) the font falls back to `system-ui`.

**Rejected: importing the kit's SCSS** (`@use '../../frontend/projects/kit/src/styles/tokens'`). One
source of truth, but it needs `sass` as a second dependency and couples the docs build to the frontend
tree's layout; the tokens change rarely, and a comment at the top of `docs.css` names its source.

**Rejected: a copy of the font in `docs/site/public/`.** A second copy of a binary file that the
binary already serves at a stable URL.

**Rejected: a light/dark toggle.** It needs a script (and an inline one before paint to avoid a
flash), which the CSP forbids; the system preference is what the sign-in pages follow too.

### 6. No JavaScript, and a CSP that says so

The build is configured so that nothing inline is emitted:

| Source of inline code | Setting |
|---|---|
| Astro inlines small stylesheets as `<style>` | `build.inlineStylesheets: 'never'` |
| Shiki (Astro's default code highlighter) writes `style="color:#…"` on every token | `markdown.syntaxHighlight: false`: fenced code becomes `<pre><code class="language-sh">`, styled by `docs.css` |
| Client components, view transitions, prefetch | not used |
| The dev toolbar | `devToolbar.enabled: false` (dev only anyway) |
| GFM table alignment (`\|:--\|--:\|`) renders `<th style="text-align: left">` | an `astro:build:done` hook in `astro.config.mjs` rewrites it to `class="align-left"` (styled in `docs.css`) in the built pages |

The alignment case was found by building a sample page: Astro 7's Markdown processor (Sätteri)
emits the `style` attribute, and its plugin API is reachable only through
`@astrojs/markdown-satteri`, a second direct dependency. A post-build rewrite of the output files is
twelve lines of `node:fs` and needs none. It does not run under `astro dev`, which sends no CSP anyway.

#### 6a. Link check in the same hook

The writers link to other pages and to headings (`/docs/users/permissions/#principals`). The same
`astro:build:done` hook reads every built page, collects each page's `id="…"` attributes, and checks
every `<a href="/docs/…">`: the path must be a built page, and a `#fragment` must be an id on it. Any
miss fails the build with the list:

```
broken documentation links:
  /docs/admin/security/ → /docs/admin/troubleshooting/#locked-out-of-the-admin-app
```

Heading ids are Astro's default (github-slugger, as on GitHub), which is what the writers' anchors
assume. Links outside `/docs/` (`/profile/`, external sites) are not checked.

The narrow-screen layout needs no menu toggle: below 48rem the sidebar stacks above the article.

Every `/docs/` response (pages, assets, 404, 503) carries:

```
Content-Security-Policy: default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
```

That is the sign-in pages' policy plus `form-action 'none'` (the site has no forms). It is a
constant in `backend/internal/docs`, not shared with `web.csp`, because the two may diverge (the
pages need `form-action` for their own forms one day). `frontend/scripts/check.sh` guards it at build
time: it fails when any built `.html` contains a `<script` or `<style` element or a `style=`
attribute inside a tag, so a future Astro default or a content file with raw HTML cannot quietly break
the page under the CSP. The attribute pattern is anchored in a tag (`<[a-zA-Z][^>]*[[:space:]]style=`),
because prose about CSP that writes `style="…"` is escaped text, not an attribute.

**Rejected: the apps' policy (`spa.CSP`).** It allows scripts and inline styles; the site needs
neither, and a stricter policy costs nothing.

### 7. Serving: `backend/internal/docs`, on the base host

A new package mirrors `spa`:

```go
//go:embed all:dist
var dist embed.FS

// Site returns the embedded build, ok only when dist/site/index.html exists.
func Site() (fs.FS, bool)

// CSP is the Content-Security-Policy of every documentation response.
const CSP = "default-src 'none'; style-src 'self'; …"

// Mount adds GET /docs and GET /docs/{path...} for site (nil: not built, 503).
func Mount(mux *http.ServeMux, site fs.FS)
```

`backend/internal/docs/dist/.gitkeep` is committed; `dist/*` is git-ignored except it, exactly as for
`spa/dist`. Astro writes `dist/site/` (not `dist/` itself, because Astro empties its `outDir` before a
build and would delete `.gitkeep`).

`web.Deps` gains `Docs fs.FS` (nil: the embedded build, like `Profile` and `Admin`), and `web.Mount`
calls `docs.Mount` in the base host's routes only. On the admin host `/docs/…` stays 404, as the
*Host routing* requirement already says for every path it does not list.

**How a request is answered** (worked through with the build of Decision 2):

| Request | Answer |
|---|---|
| `GET /docs` | 308 → `/docs/` |
| `GET /docs/` | 200 `index.html`, `Cache-Control: no-cache` |
| `GET /docs/users` | 308 → `/docs/users/` (a directory with `index.html`); a query string is kept |
| `GET /docs/users/` | 200 `users/index.html` |
| `GET /docs/users/passkeys/` | 200 `users/passkeys/index.html` |
| `GET /docs/_astro/Page.D2kq9x1a.css` | 200, `Cache-Control: public, max-age=31536000, immutable` |
| `GET /docs/users/nope/` | 404, body `404.html`, `Cache-Control: no-cache` |
| `GET /docs/_astro/` | 404 (a directory without `index.html`) |
| `GET /docs/_astro/Page.D2kq9x1a.css/` | 404 (a file asked for as a directory) |
| `GET /docs/` on a binary without the build | 503 "the documentation is not built into this binary" |
| `GET /docs/` on the admin host | 404 (not mounted there) |

Every one of them carries the CSP, `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`.

- **Trailing slash.** `path.Clean` drops a trailing slash, so the handler reads it from
  `r.URL.Path` before cleaning: a directory without it is redirected, a file with it is 404. Paths with
  `..` never reach the handler: Go's `ServeMux` cleans them and answers 301 itself.
- **Redirects** use 308 (method-preserving, permanent), the code `toAdminHost` uses; the `Location` is
  a path, so it is correct behind any proxy.
- **Caching.** Everything under `_astro/` carries a content hash in its name (Astro's default), so it
  is immutable. Everything else, HTML included, is `no-cache` (the browser revalidates; the embed FS
  has no modification times, so it re-downloads, which for a few KiB of HTML is fine). Not
  `no-store` as on the app entry pages, because nothing here is personal.
- **No session lookup.** The handler never reads the session cookie; the documentation is public,
  like the sign-in page itself. `GET` patterns in Go's mux also match `HEAD`.
- **Files are served with `http.ServeContent`**, which sets `Content-Type` from the extension and
  handles ranges; directory listings never happen (a directory without `index.html` is 404).

**Rejected: `http.FileServer(http.FS(site))`.** It does directory index and redirects, but it lists
directories without `index.html`, redirects `…/index.html` to `…/` with a 301, and its 404 is a bare
"404 page not found", not the site's page. Wrapping it to fix all three is longer than the forty
lines that do it directly.

**Rejected: `/docs/` on both hosts.** The admin app could link to `/docs/admin/` on its own host, but
the same page would then live at two URLs, and the *Host routing* requirement would grow an exception
for a path that has nothing to do with administration. A link from the admin app, if one is added
later, points at the base URL.

**Rejected: a redirect from the admin host's `/docs` to the base host.** Harmless, but nothing links
there; "when in doubt, leave it out".

### 8. Build: release image, local, CI

**Release image.** A new stage before `gobuild`:

```dockerfile
FROM node:24-alpine AS docsbuild
ENV ASTRO_TELEMETRY_DISABLED=1
WORKDIR /src/docs/site
COPY docs/site/package.json docs/site/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY docs/ /src/docs/
RUN node_modules/.bin/astro build
```

and in `gobuild`, next to the SPA copy:
`COPY --from=docsbuild /src/backend/internal/docs/dist ./internal/docs/dist`. `COPY docs/ /src/docs/`
copies whichever of `docs/users/` and `docs/admin/` exist (a missing directory is not an error, which
a `COPY docs/users …` line would be). `Dockerfile.dockerignore` admits `docs/site/`, `docs/users/` and
`docs/admin/` only (not `docs/proposals/`, not `docs/site/node_modules`, not `docs/site/.astro`), and
excludes `backend/internal/docs/dist/*` except `.gitkeep`, as it does for `spa/dist`: otherwise a
local build left by `dev ui-check` would be copied with `backend/` and the `docsbuild` output merged
over it, shipping deleted pages and stale assets. An error in a content file (schema, file name,
broken link) fails the image, as a broken app does.

**Telemetry.** Astro sends anonymous usage data to astro.build unless `ASTRO_TELEMETRY_DISABLED=1`.
The project does not phone home from a build: the variable is set in the Dockerfile stage, in
`frontend/scripts/check.sh`, and in the dev service.

**Local and CI.** `frontend/scripts/check.sh` gains, after the Angular builds:

```sh
cd ../docs/site
[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund
node_modules/.bin/astro build
# The CSP allows no inline script or style (docs-site design.md Decision 6).
if grep -rlE '<script|<style|<[a-zA-Z][^>]*[[:space:]]style=' ../../backend/internal/docs/dist/site; then
	echo "docs: the pages above carry an inline script or style, which the /docs CSP blocks" >&2; exit 1
fi
```

CI's `frontend:check` job runs that script, so the site is built and guarded on every pipeline;
`dev ui-check` runs it in the one-off `profile-ui` container, whose build lands in the bind-mounted
`backend/internal/docs/dist/site/`, exactly as `ng build` lands in `spa/dist/`.

**Rejected: a separate `docs:check` CI job and `dev docs-check` command.** One more job and command
for a build that takes two seconds; the script that already builds every web artefact is the place.

### 9. Dev: an `astro dev` service behind Traefik

```yaml
docs:
  image: node:24-bookworm-slim                       # the ui services' image
  restart: unless-stopped
  user: "${DEV_UID}:${DEV_GID}"
  environment:
    HOME: /tmp
    npm_config_cache: /cache/npm
    ASTRO_TELEMETRY_DISABLED: "1"
  working_dir: /src/docs/site
  ports:
    - "127.0.0.1:${DEV_DOCS_PORT:-4430}:4430"
  volumes:
    - ..:/src
    - ./data/docs/node_modules:/src/docs/site/node_modules
    - ./data/ui/npm-cache:/cache/npm
  command: ["sh", "-c", "flock /cache/npm/install.lock sh -c '[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund'; exec node_modules/.bin/astro dev --host 0.0.0.0 --port 4430 --ignore-lock --allowed-hosts www.${BASE_DOMAIN},www.idp.localhost"]
  labels:
    - "traefik.enable=true"
    - "traefik.http.routers.docs.rule=(Host(`www.${BASE_DOMAIN}`) || Host(`www.idp.localhost`)) && (PathPrefix(`/docs`) || PathPrefix(`/@vite/`) || PathPrefix(`/@id/`) || PathPrefix(`/@fs/`) || PathPrefix(`/src/`) || PathPrefix(`/node_modules/`))"
    - "traefik.http.routers.docs.priority=100"
    - "traefik.http.routers.docs.tls=true"
    - "traefik.http.routers.docs.service=docs"
    - "traefik.http.services.docs.loadbalancer.server.port=4430"
```

It is written out, not merged from the `ui-service` anchor: YAML merge replaces whole keys, so
overriding `environment`, `volumes`, `ports`, `command` and `labels` would leave nothing shared.

- **Routing.** Priority 100 beats the idp's host-only router, exactly like `profile-ui`. The rule is
  wider than `/docs`: Astro runs Vite with its own base `/`, not `/docs`, so the dev page loads
  `/@vite/client`, `/src/styles/docs.css` and module ids under `/@id/`, `/@fs/` and `/node_modules/`.
  None of these paths is used by the idp on www (its routes are `/login`, `/api`, `/oauth2`, `/static`,
  …; profile-ui's `ng serve` is under `/profile/`). Everything else, `/static/…` included, stays with
  the idp, so the font and favicon load in dev as in production. Port `127.0.0.1:4430`
  (`DEV_DOCS_PORT`) for direct access.
- **Live reload.** Vite's client opens its WebSocket at the HMR path; with the default (`/`) the upgrade
  would go to the idp. `astro.config.mjs` sets `vite.server.ws.path: '/docs/__hmr'` (Vite 8's name; `server.hmr.path` still works but logs a deprecation), so the socket is
  under `/docs` and Traefik passes it to the service. Editing `docs/admin/mail.md` or
  `docs/site/src/styles/docs.css` shows at once.
  Checked through Traefik on the dev stack: the page and `/@vite/client` answer 200 from the
  service, `/docs/__hmr` upgrades to a WebSocket (101), and `/static/roboto-condensed.woff2` and
  `/login` still come from the idp.
- **`--allowed-hosts`.** Vite refuses requests whose `Host` it does not know, as a DNS-rebinding guard;
  the two Traefik host names are allowed, as for `ng serve`.
- **`--ignore-lock`.** Astro 7 writes `docs/site/.astro/dev.json` with its pid and refuses to start
  while it names a live process; in a bind-mounted checkout that pid may belong to another PID
  namespace (an `astro dev` on the host, the previous container), so the service ignores the lock.
- **`node_modules`** in `development/data/docs/node_modules` (pre-created by `dev` as the user), mounted
  over `docs/site/node_modules` in the `docs` service *and* in the ui services, because `dev ui-check`
  runs `check.sh` in a one-off `profile-ui` container and must find the same tree. `dev ui-check`
  installs the site's dependencies under the shared `flock` before `check.sh` runs, as it does for the
  frontend's.
- **Air** excludes `internal/docs/dist` like `internal/spa/dist`.
- **No CSP in dev.** `astro dev` injects inline scripts (Vite's client) and sends no CSP; the policy is
  tested in Go (Decision 10) and guarded on the build output (Decision 6), not in the dev loop.

**Rejected: building the site in the idp container on every change** (air running `astro build`).
Live reload without a rebuild of the binary is what the owner asked for ("Traefik routes /docs to an
`astro dev` container").

### 10. Tests

- `backend/internal/docs/docs_test.go` (no database): a `fstest.MapFS` site with `index.html`,
  `users/index.html`, `users/passkeys/index.html`, `_astro/Page.D2kq9x1a.css`, `404.html`; the table
  of Decision 7 row by row (status, `Location`, `Cache-Control`, body for the 404), the CSP on every
  response, and the 503 with a nil site.
- `backend/internal/web`: on the two-host fixture, with `Deps.Docs` set to a small `fstest.MapFS` (so
  the result does not depend on whether a local build exists), `GET /docs/` answers 200 on the base
  host and 404 on the admin host.
- The build itself: `check.sh` (Decision 8), with the inline-code guard, and the link check of
  Decision 6a inside the build.

### 11. Where it lands in the specs

In `platform`: *Embedded web apps* is MODIFIED to cover the documentation site too (embedded,
compiles without it, 503 naming the missing build, release image fails when it does not build: the
same rules, not restated). A new *Embedded documentation* holds only what is specific to `/docs/`
(base host, CSP, redirects, 404 page, caching), and a new *Documentation content* the contract and
the pages it produces. A new capability `docs` was considered; the serving is the same kind of rule as the
embedded apps, which live in `platform`, and two requirements do not justify a capability.
*Host routing* needs no change: the admin host already answers 404 to every path it does not list, and
the base host serves "everything else".

## Risks / Trade-offs

- **Two Node trees.** `docs/site/` has its own `package-lock.json` (about 185 packages, 146 MiB in
  `node_modules`) beside the Angular workspace. Accepted: sharing one would couple Astro's Vite to
  Angular's, and the two upgrade on different schedules.
- **The tokens are copied.** A colour changed in the kit does not reach the docs by itself. Mitigation:
  the header comment of `docs.css` names its source; colours change rarely.
- **Astro majors move fast** (7.x at the time of writing). The version is pinned exactly; an upgrade is
  a deliberate change with `npm install astro@…` and a `ui-check`.
- **Raw HTML in content** can bring inline styles or scripts. The build guard fails `ui-check` and CI on
  it before it reaches an image.

## Migration Plan

Nothing to migrate. After pulling: `development/dev up` starts the new `docs` service (it installs
its own `node_modules` on first start). A running stack picks it up with `development/dev up docs`.

## Review

An adversarial review before implementation found, and this design now covers: the dev live reload
never reaching `astro dev` through Traefik (Vite's base is `/`; Decision 9), a stale local build
shipping in the image (dockerignore; Decision 8), file names that break `go:embed` (Decision 2),
images in content (Decision 2), the trailing-slash and `..` handling (Decision 7), the spec delta
restating *Embedded web apps* (Decision 11), the inline-style guard matching prose (Decision 6), the
dev lock (Decision 9), and a hand-written overview duplicating the writers' overview pages (the
overview is now a fixed two-sentence intro plus the listings). The link check (Decision 6a) was
added on the coordinator's request once the first content landed with heading anchors.

## Open Questions

None.
