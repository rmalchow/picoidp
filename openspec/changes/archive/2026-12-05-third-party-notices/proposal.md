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
- **CC BY and CC BY-SA**, any version (some logos the owner now wants) ask for a credit: the author, the
  licence, a link to the source and a note of what was changed; BY-SA also that changed versions be shared
  under the same licence.
- **GPL and AGPL** (a few logos) ask that the licence text and the source travel with the work; for an
  SVG logo, the file is its own source.
- **Custom terms** (a few logos, mostly trademark policies) ask whatever their owner wrote; some forbid
  altering the mark.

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
  exact file the mark was taken from), `license` (an SPDX identifier, such as `CC0-1.0`, or
  `LicenseRef-custom` for an owner's own terms), `terms` (the URL of those own terms), `author` where
  the licence requires a credit, `notice` (the upstream licence text) where the licence requires it to
  travel, `unaltered` (`true` when the terms forbid changing the mark) and an optional `scale`. One worked
  entry:

  ```json
  { "name": "forgejo", "title": "Forgejo", "origin": "simple-icons",
    "source": "https://github.com/simple-icons/simple-icons/blob/16.39.0/icons/forgejo.svg",
    "upstream": "https://codeberg.org/forgejo/meta/raw/branch/readme/branding/logo/forgejo-monochrome.svg",
    "license": "CC-BY-SA-4.0", "author": "Caesar Schinas" }
  ```

  The manifest is the input of the generator (`frontend/scripts/app-logos.mjs`), which loses its own
  lists of names, titles and scales. The admin app's picker list (`app-logos.ts`) is still generated, but
  from the manifest. `NOTICE.md` shrinks to a pointer at the manifest and the regeneration command.

- **A broad licence rule for logos (the owner's decision).** The owner accepts terms that are "slightly
  problematic" in exchange for coverage. A logo is accepted under CC0, CC BY and CC BY-SA in any version,
  MIT, BSD, ISC, Apache-2.0, MPL-2.0, the GPL family (GPL, LGPL, AGPL) and an owner's own ("custom")
  terms; what each asks for is recorded in the manifest and shown on the attributions page. Own terms
  count only where they actually permit showing the mark to identify the application; a trademark policy
  that asks for written permission means the mark is skipped (design Decision 2: Harbor passes, Keycloak
  and Pleroma are checked, Lemmy's "terms" are the AGPL). Two kinds are
  refused, and only these fail the generator: **non-commercial** licences (`CC-BY-NC-*`), because
  PicoIDP is Apache-2.0 and anyone may use it commercially, so an NC file inside the binary would bind
  every such user (this rules out Misskey); and **a licence id the generator does not know**, so nobody's
  unread terms slip in. Marks whose terms forbid changing them (`CC-BY-ND-*`, Open WebUI's licence) are
  drawn **unaltered**: whole, exactly as their source file renders (a Simple Icons file carries no
  colour, so such a mark is black; Open WebUI's keeps its pixels), fitted into the same box as every mark,
  which lies wholly on the white disc; never recoloured, never scaled down. Design Decision 2 has the table and the
  reasoning, including why GPL-family logos do not reach the rest of the binary.

- **Many more logos.** The owner: "add as much as possible". 117 more Simple Icons marks (`apache`, listed too, skipped: design, verification), every slug
  checked against 16.39.0: 101 under CC0 (from 1Password, Adminer and AnyDesk to XMPP, ZeroTier and
  Zigbee2MQTT) and 16 under other licences (Umami; Authelia; Dolibarr, Forgejo, OpenBao, PeerTube,
  Jenkins, Redmine, Jekyll; Akaunting, Deluge, HedgeDoc; Harbor, Keycloak, Lemmy, Pleroma). Then one more
  sweep through Simple Icons for self-hostable applications and common sign-in targets still missing,
  whose additions are listed in the change. About 250 logos in all. Marks that fill their box edge to edge
  get the per-logo scale the three of commit `69c2f1f` already have. The full list is in design
  Decision 5.

- **Hand-added logos.** Marks Simple Icons does not have can be added by hand from the project's own
  repository: a cleaned copy of the mark (paths only) under `backend/internal/applogos/marks/<name>.svg`
  plus a `manual` manifest entry; the generator draws it on the same white disc as every other logo. The
  owner asked for **LiteLLM, Open WebUI, Stalwart and NetBird**; all four are expected to go in (design
  Decision 5), each skipped only if no usable file exists: **LiteLLM** (MIT) and **NetBird**
  (BSD-3-Clause) from their repositories' SVGs; **Stalwart** (AGPL-3.0) as the symbol cut out of the
  wordmark `img/logo-red.svg`, its only logo file; **Open WebUI** (its own licence, which forbids altering
  the logo) unaltered. Open WebUI publishes its logo only as a PNG wrapped in an SVG, so the logo files'
  shape rules gain **one narrow exception**: an unaltered hand-added mark may embed one raster image as a
  `data:image/png|jpeg|webp;base64` URI, its bytes checked against the declared type, the file at most
  48 KiB. Nothing is fetched and nothing can run (design Decision 3).

- **An attributions page.** `GET /attributions`, public, server-rendered with the sign-in pages' layout
  and stylesheet (`html/template`, no script), served on every host. It lists, in this order: the idp's
  own licence (Apache-2.0) and that its favicon and built-in PicoIDP logo are its own; the application
  logos (title, licence, source, credit); the font (with the OFL text); the web apps' packages, Lucide
  among them (linking each app's `3rdpartylicenses.txt` that the host serves); and the Go modules (path,
  version, licence, source link), with their full licence texts at `GET /attributions/go-modules.txt`.
  Logos under an owner's own terms say so and link the terms; unaltered logos say they are shown
  unaltered; the licences that ask for their full text to travel (Apache-2.0, GPL, AGPL) are carried in
  the binary and served at `GET /attributions/licenses/<id>.txt`.

- **Go licence texts, generated and checked.** A small Go program, `backend/internal/notices/gen`, reads
  the modules linked into `cmd/idp` from `go list`, copies each module's licence files from the module
  cache, classifies each module's licence, and writes `backend/internal/notices/go-modules.txt`
  (committed, embedded). `backend/scripts/check.sh` reruns it in check mode and fails when the file is
  stale or a module's licence is not recognised. No new dependency, no new tool to install.

- **A footer in both apps.** The admin and profile apps end every view with a small footer holding one
  link, **Attributions**, to `/attributions` on their own host. The sign-in pages do not link it
  (design Decision 9).

- **The picker is checked, not changed.** With about 250 logos the client editor's logo picker must
  stay usable: the implementer checks that the grid scrolls with the page and that the search stays
  immediate. No other UI change (design Decision 12).

- **Smaller fixes found on the way.** The font's OFL text is embedded and shown; `frontend/scripts/check.sh`
  fails when an app's build lacks its `3rdpartylicenses.txt`; `README.md` and
  `docs/users/applications.md` stop saying the logos are CC0 only.

## Capabilities

### New Capabilities

None. The page and the notice check belong to `platform` (what the binary carries and serves); the
footers belong to the two apps.

### Modified Capabilities

- `oidc`: **Built-in application logos** is rewritten: the CC0-only rule becomes "everything known but
  non-commercial", with custom terms and unaltered marks recorded; logos may also come from a project's
  own files, the manifest is required, the per-logo scale is stated, and the logo files are restricted to
  plain shapes with the one embedded-image exception.
- `platform`: new requirements **Attributions page** and **Third-party notice check**; **Host routing**
  lets the admin host serve the attributions page.
- `admin-ui`: new requirement **Attributions link** (the footer).
- `profile`: new requirement **Attributions link** (the footer).

## Impact

- **Backend.** `backend/internal/applogos/` (`logos.json`, `marks/`, `applogos.go` exposes the manifest,
  a test of manifest and files), new package `backend/internal/notices/` (`notices.go`, the generated
  `go-modules.txt`, `gen/main.go`), `backend/internal/web/` (route, handler and template
  `attributions.html`, the OFL text embedded, a few rules in `idp.css`; the built-in logo route's CSP
  allows `data:` images, the uploaded logos' does not change), `backend/internal/applogos/licenses/` (Apache-2.0, GPL-3.0, AGPL-3.0 texts),
  `backend/scripts/check.sh`.
- **Frontend.** `frontend/scripts/app-logos.mjs` (reads the manifest, four licences, manual marks),
  `frontend/projects/admin/src/app/app-logos.ts` (regenerated), a kit footer used by both apps' shells,
  `frontend/scripts/check.sh`.
- **Docs.** `README.md`, `docs/users/applications.md`, `docs/development.md`,
  `backend/internal/applogos/NOTICE.md`.
- **No** schema change, setting, new dependency, or change to the release `Dockerfile`: the Go notices
  are committed, so the image build embeds them like any other source file, and CI's check job, which
  runs before the image is built, keeps them fresh.
- Size: `go-modules.txt` is about 190 KB of text in the binary (the licence files of 40 modules, 184 715
  bytes measured, 74 KB of it `modernc.org/sqlite`'s 3rd-party list); the logo licence texts about 80 KB;
  about 170 more logos, most under 2 KB each, plus Open WebUI's 30 KB; the manifest with its `notice`
  texts perhaps 40 KB. About 0.6 MB in all, uncompressed, on a binary of 37 MB (`CGO_ENABLED=0 go build
  ./cmd/idp`, 2026-12-05): under 2 %.

