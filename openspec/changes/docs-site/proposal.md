## Why

The idp has no documentation a person who is not reading the source can use. Someone who gets an
account on it does not know what *My profile* (the self-service app under `/profile/`) can do, how to
add a passkey or what happens when a sign-in demands a second factor. Someone who runs it has
`deployment/README.md` for the variables, but nothing that explains folders, groups, grants, clients,
the sign-in policy or the login theme in the words of the admin app (`/admin/`).

The owner asked for it on 2026-12-04: "write up a user documentation … in ./docs/users, admin docs …
./docs/admin. all as astro sites, with an overview page, served under /docs in the final image, trough
traefik for now." Asked how it should be served, the owner chose: "Embedded in idp binary: Astro builds
static files in a Dockerfile stage; the idp binary embeds and serves them at /docs, like the admin app.
Dev: Traefik routes /docs to an `astro dev` container for live reload."

The *content* (the Markdown pages in `docs/users/` and `docs/admin/`) is written separately, in
parallel. This change is the **infrastructure** the content lands in: the site generator, the look,
the build, the serving from the binary, and the dev loop. It defines the **content contract** (what a
page file must look like) that the writers follow, and it must build and serve correctly with zero
pages as well as with fifty.

Some words used below, explained once:

- **Astro** is a static-site generator: a Node tool that turns pages written as `.astro` components
  (HTML with a front matter script block) and Markdown files into plain `.html`, `.css` and asset
  files at build time. With no interactive components it ships no JavaScript at all. Astro is what the
  owner named.
- **Content collection**: Astro's name for a set of Markdown files with a validated *frontmatter*
  schema. Frontmatter is the YAML block between `---` lines at the top of a Markdown file:

  ```markdown
  ---
  title: Passkeys
  description: Sign in with your fingerprint, face or a security key instead of a password.
  order: 3
  ---
  ```

  A collection is filled by a **loader**; the *glob loader* reads every file matching a pattern in a
  directory. Here the directories are `docs/users/` and `docs/admin/`, which lie **outside** the Astro
  project (`docs/site/`), so the content stays where the owner asked for it and the writers never
  touch the site's code.
- **Embedding**: Go's `//go:embed` directive compiles files into the binary. The profile and admin
  apps are already served this way (`backend/internal/spa`, from `backend/internal/spa/dist/<app>`);
  the documentation will be served from `backend/internal/docs/dist/site` the same way, so the release
  image stays one binary with no files on disk.
- **CSP** (Content-Security-Policy) is a response header that tells the browser which sources a page
  may load scripts, styles, fonts and images from. The sign-in pages send
  `default-src 'none'; style-src 'self'; …` — no inline styles, no scripts. The documentation gets
  the same kind of policy, which is why the site must be built without inline `<script>`, `<style>`
  or `style="…"`.

## What Changes

### An Astro site at `docs/site/`

```
docs/
  users/*.md            content for people with an account (written separately)
  admin/*.md            content for administrators and operators (written separately)
  site/                 the Astro project: package.json, astro.config.mjs, src/
```

The site has three kinds of page:

| URL | What it shows |
|---|---|
| `/docs/` | the overview: a two-sentence intro, then both sections, each with every page's title and description |
| `/docs/users/`, `/docs/admin/` | a section's index: its pages, by `order`, title and description; "No pages yet" when empty |
| `/docs/users/<slug>/`, `/docs/admin/<slug>/` | one page, rendered from `docs/<section>/<slug>.md`, with the section's pages as a sidebar |

Plus a not-found page. It looks like the admin app (same colours, the Roboto Condensed font, the
keyhole brand mark in a top bar, light and dark by the system preference) and ships **no JavaScript**.

### The content contract

A page is a file `docs/users/<slug>.md` or `docs/admin/<slug>.md`, its name lower-case letters, digits
and hyphens. Its URL is `/docs/<section>/<slug>/`, the slug being the file name without `.md`. Its frontmatter has exactly three required keys:
`title` (string), `description` (string), `order` (number, ascending in the sidebar and indexes).
The body is plain Markdown with GitHub's extensions (tables, fenced code); a link to another page is
written as an absolute path, `/docs/users/<slug>/` or `/docs/admin/<slug>/`, optionally with a
`#heading-id`. A file missing one of the keys, or with a wrong type, fails the build with a message
naming the file and the key; so does a link to a page or heading that does not exist.

### Served from the binary under `/docs/`

- `GET /docs/` and every page below it, from the build embedded in the binary, on the base host
  (`IDP_BASE_URL`), without a session.
- `GET /docs` redirects to `/docs/`; `/docs/users` to `/docs/users/`.
- A path that names no page answers 404 with the site's not-found page.
- Every response carries a CSP that allows no script and no inline style.
- Hashed assets (`/docs/_astro/*`) are cacheable for a year; pages are revalidated every time.
- A binary built without the site still compiles and answers `/docs/` with 503 and a message, as the
  apps do. The release image builds the site in its own Node stage and fails when it does not build.

### Build and checks

- `deployment/Dockerfile` gains a `docsbuild` stage (Node) whose output is copied into the Go build.
- `frontend/scripts/check.sh` (what `development/dev ui-check` and CI's `frontend:check` run) also
  builds the site and fails when the built HTML carries an inline script or style.

### Dev loop

- A `docs` service in `development/docker-compose.yml` runs `astro dev` on port 4430; Traefik routes
  `https://www.$BASE_DOMAIN/docs…` to it, so a saved Markdown file shows in the browser at once.
- `docs/development.md` describes it.

### One new dependency

`astro` (pinned), in `docs/site/package.json`, separate from the Angular workspace. Nothing else: no
Starlight, no integrations, no syntax highlighter.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: *Embedded web apps* extended to the documentation site, a new requirement *Embedded documentation* (how the binary serves `/docs/`) and a new
  requirement *Documentation content* (what a page file must carry and which pages the site has).

## Impact

- New: `docs/site/` (Astro project, its own `package-lock.json`), `backend/internal/docs/` (embed,
  handler, test).
- Changed: `backend/internal/web/web.go` (mounts `/docs` on the base host), `deployment/Dockerfile`
  and `Dockerfile.dockerignore`, `frontend/scripts/check.sh`, `development/dev` (ui-check installs the
  site's dependencies), `development/docker-compose.yml`, `development/air/idp.toml`, `.gitignore`,
  `docs/development.md`, `deployment/README.md`.
- Not touched: `docs/users/`, `docs/admin/` (the content, written separately).
- No database change, no new setting, no new authenticated endpoint.
