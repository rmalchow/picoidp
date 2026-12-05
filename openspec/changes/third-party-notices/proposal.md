## Why

The idp is one binary (`backend/cmd/idp`), and that binary carries other people's work: the Go
modules it links, the JavaScript bundled into the two Angular apps, a font, an icon set, and 81
application logos. Most of that work is licensed under terms that ask for something in return when it
is redistributed in binary form:

- **MIT, BSD and ISC** (most Go modules, Angular, Lucide) ask that the copyright notice and the licence
  text "be included in all copies or substantial portions of the Software", or be reproduced "in the
  documentation and/or other materials provided with the distribution" (BSD).
- **Apache-2.0** (`rxjs`, three Go modules) asks for a copy of the licence and any `NOTICE` file.
- **MPL-2.0** (`github.com/go-sql-driver/mysql`, the MariaDB driver) asks that someone who receives the
  executable is told where its source code can be had.
- **SIL OFL 1.1** (the Roboto Condensed font) asks that the licence travel with the font file.
- **CC BY-SA 4.0** (some logos the owner now wants) asks for a credit: the author, the licence, a link to
  the source and a note of what was changed, and that changed versions be shared under the same licence.

What the binary does today, checked on the tree at `413ecdc`:

| Third-party work | Shipped in | Notice today |
|---|---|---|
| 40 Go modules linked into `cmd/idp` (`go list -deps ./cmd/idp`) and the Go standard library | the executable | **none** |
| Angular, RxJS, tslib, Lucide, `@fontsource-variable/roboto-condensed` | `backend/internal/spa/dist/{admin,profile}/` | Angular's build writes `3rdpartylicenses.txt` next to each app, and it is in fact served (`/profile/3rdpartylicenses.txt` without a session), but **nothing links to it** |
| Roboto Condensed, `backend/internal/web/static/roboto-condensed.woff2`, used by the sign-in pages and the docs site | the executable | the OFL text sits beside it as `roboto-condensed-OFL.txt`, but is **neither embedded nor served** |
| 81 Simple Icons marks, `backend/internal/applogos/*.svg` | the executable | `backend/internal/applogos/NOTICE.md`, a file in the repository only |
| the documentation site, `backend/internal/docs/dist/` (Astro build) | the executable | needs none: the built site holds only our pages, our SVG diagrams and our stylesheet; it uses the idp's font from `/static/` and ships no script |

The owner's request, as passed on by the coordinator of this round:

> Built-in app logos beyond CC0 Simple Icons; a footer link to an attributions page listing each icon's
> source; one folder holding all logos plus metadata. Should also consider more things that might be
> related.

"More things that might be related" is read as: **everything third-party the binary ships**, with the
attributions page as the one place where all of it is credited.

## What Changes

- **A logo manifest.** `backend/internal/applogos/` stays the single home of the built-in logos and gains
  `logos.json`, one entry per logo: `name`, `title`, `origin` (`simple-icons` or `manual`), `source` (the
  exact file the mark was taken from), `license` (an SPDX identifier, such as `CC0-1.0`), `author` where
  the licence requires a credit, `notice` (the upstream licence text) where the licence requires it to
  travel, and an optional `scale`. One worked entry:

  ```json
  { "name": "forgejo", "title": "Forgejo", "origin": "simple-icons",
    "source": "https://github.com/simple-icons/simple-icons/blob/16.39.0/icons/forgejo.svg",
    "upstream": "https://codeberg.org/forgejo/meta/raw/branch/readme/branding/logo/forgejo-monochrome.svg",
    "license": "CC-BY-SA-4.0", "author": "Caesar Schinas" }
  ```

  The manifest is the input of the generator (`frontend/scripts/app-logos.mjs`), which loses its own
  lists of names, titles and scales. The admin app's picker list (`app-logos.ts`) is still generated, but
  from the manifest. `NOTICE.md` shrinks to a pointer at the manifest and the regeneration command.

- **A wider licence rule for logos.** A logo is accepted under `CC0-1.0`, `CC-BY-SA-4.0`, `MIT` or
  `BSD-3-Clause`; anything else still fails the generator. Three Simple Icons marks are added that the
  CC0-only rule kept out: **Forgejo**, **PeerTube** and **OpenBao** (all three `CC-BY-SA-4.0` in Simple
  Icons 16.39.0).

- **Hand-added logos.** Marks Simple Icons does not have can be added by hand from the project's own
  repository: a cleaned copy of the mark (paths only) under `backend/internal/applogos/marks/<name>.svg`
  plus a `manual` manifest entry; the generator draws it on the same white disc as every other logo. The
  owner asked for **LiteLLM, Open WebUI, Stalwart and NetBird**; each is an implementation task with a
  skip rule (added only when the implementer has verified the file's licence and it is one of the four
  accepted). What this proposal's author found upstream (2026-12-05) is in design Decision 5: LiteLLM and
  NetBird look addable, Open WebUI and Stalwart look like skips.

- **An attributions page.** `GET /attributions`, public, server-rendered with the sign-in pages' layout
  and stylesheet (`html/template`, no script), served on every host. It lists, in this order: the idp's
  own licence (Apache-2.0) and that its favicon and built-in PicoIDP logo are its own; the application
  logos (title, licence, source, credit); the font (with the OFL text); the web apps' packages, Lucide
  among them (linking each app's `3rdpartylicenses.txt` that the host serves); and the Go modules (path,
  version, licence, source link), with their full licence texts at `GET /attributions/go-modules.txt`.

- **Go licence texts, generated and checked.** A small Go program, `backend/internal/notices/gen`, reads
  the modules linked into `cmd/idp` from `go list`, copies each module's licence files from the module
  cache, classifies each module's licence, and writes `backend/internal/notices/go-modules.txt`
  (committed, embedded). `backend/scripts/check.sh` reruns it in check mode and fails when the file is
  stale or a module's licence is not recognised. No new dependency, no new tool to install.

- **A footer in both apps.** The admin and profile apps end every view with a small footer holding one
  link, **Attributions**, to `/attributions` on their own host. The sign-in pages do not link it
  (design Decision 9).

- **Smaller fixes found on the way.** The font's OFL text is embedded and shown; `frontend/scripts/check.sh`
  fails when an app's build lacks its `3rdpartylicenses.txt`; `README.md` and
  `docs/users/applications.md` stop saying the logos are CC0 only.

## Capabilities

### New Capabilities

None. The page and the notice check belong to `platform` (what the binary carries and serves); the
footers belong to the two apps.

### Modified Capabilities

- `oidc`: **Built-in application logos** is rewritten: the CC0-only rule becomes the four-licence rule,
  logos may also come from a project's own files, the manifest is required, the per-logo scale is stated,
  and the logo files are restricted to plain shapes.
- `platform`: new requirements **Attributions page** and **Third-party notice check**; **Host routing**
  lets the admin host serve the attributions page.
- `admin-ui`: new requirement **Attributions link** (the footer).
- `profile`: new requirement **Attributions link** (the footer).

## Impact

- **Backend.** `backend/internal/applogos/` (`logos.json`, `marks/`, `applogos.go` exposes the manifest,
  a test of manifest and files), new package `backend/internal/notices/` (`notices.go`, the generated
  `go-modules.txt`, `gen/main.go`), `backend/internal/web/` (route, handler and template
  `attributions.html`, the OFL text embedded, a few rules in `idp.css`), `backend/scripts/check.sh`.
- **Frontend.** `frontend/scripts/app-logos.mjs` (reads the manifest, four licences, manual marks),
  `frontend/projects/admin/src/app/app-logos.ts` (regenerated), a kit footer used by both apps' shells,
  `frontend/scripts/check.sh`.
- **Docs.** `README.md`, `docs/users/applications.md`, `docs/development.md`,
  `backend/internal/applogos/NOTICE.md`.
- **No** schema change, setting, new dependency, or change to the release `Dockerfile`: the Go notices
  are committed, so the image build embeds them like any other source file, and CI's check job, which
  runs before the image is built, keeps them fresh.
- Size: `go-modules.txt` is about 190 KB of text in the binary (the licence files of 40 modules, among
  them `modernc.org/sqlite`'s 3rd-party list).
