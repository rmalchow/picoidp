## Context

### What "third-party notices" means here

When software is passed on in binary form, most open-source licences attach a small duty to that act.
The duties that matter for this binary, with the parts of PicoIDP they apply to:

| Licence (SPDX id) | What it asks of whoever ships a binary | Who in PicoIDP |
|---|---|---|
| `MIT`, `ISC` | include the copyright line and the permission text | most Go modules (`gorm.io/gorm`, `github.com/jackc/pgx/v5`, …), Angular, tslib, Lucide; the Umami and LiteLLM marks |
| `BSD-2-Clause`, `BSD-3-Clause` | reproduce copyright, conditions and disclaimer "in the documentation and/or other materials provided with the distribution" | `golang.org/x/*`, `github.com/google/uuid`, `modernc.org/*`, the Go standard library; the NetBird mark |
| `Apache-2.0` | give a copy of the licence, and pass on the `NOTICE` file if there is one | `rxjs`, `github.com/google/go-tpm`, `github.com/sethvargo/go-retry`, `go.yaml.in/yaml/v3` (MIT and Apache-2.0, with a `NOTICE`); the Authelia and Apache HTTP Server marks |
| `MPL-2.0` | tell recipients of the executable where the source code of the MPL files can be had | `github.com/go-sql-driver/mysql` |
| `OFL-1.1` | the licence must accompany the font | Roboto Condensed |
| `CC-BY-4.0` and the older `CC-BY-*` versions | credit the author, name and link the licence, link the source, say what was changed | the Jekyll mark (`CC-BY-4.0`) |
| `CC-BY-SA-4.0` and the older `CC-BY-SA-*` versions (2.0, 2.5, 3.0) | as `CC-BY`, and adaptations under the same licence | Forgejo, PeerTube, OpenBao, Dolibarr (4.0), Jenkins (3.0), Redmine (2.5) |
| `GPL-*`, `LGPL-*`, `AGPL-*` | pass on a copy of the licence, and the source ("the preferred form of the work for making modifications") with the work | Akaunting and Deluge (`GPL-3.0-only`), HedgeDoc (`AGPL-3.0-or-later`), Stalwart (`AGPL-3.0-only`, hand-added) |
| `LicenseRef-custom` | whatever the owner's own terms say: read case by case, skipped unless they permit the use (Decision 2) | Harbor, Open WebUI; Keycloak and Pleroma if they pass (Lemmy's "custom" terms are the AGPL, recorded as such) |
| `CC0-1.0` | nothing | the 81 Simple Icons marks shipped today and most of those this change adds |

A **notice** in this document is the text such a licence asks to be carried (copyright line plus
licence text). An **attribution** or **credit** is the shorter line CC BY licences ask for ("Forgejo logo
by Caesar Schinas, CC BY-SA 4.0, …").

### What is in the binary, checked file by file

Every `//go:embed` in `backend/` (grepped on `413ecdc`):

| Embed | Contents | Third-party? |
|---|---|---|
| `internal/applogos/applogos.go` `*.svg` | 81 Simple Icons marks on a white disc (today; about 250 after this change) | yes, CC0 today; mixed after this change |
| `internal/spa/spa.go` `all:dist` | the profile and admin builds: our code, Angular 22.3, RxJS 7.8, tslib, Lucide 1.70.0 (only the 40-odd icons `frontend/projects/kit/src/icons.ts` imports), `@fontsource-variable/roboto-condensed` 5.3.0 (seven `media/*.woff2` subsets per app), and `3rdpartylicenses.txt` per app | yes |
| `internal/web/web.go` `static/roboto-condensed.woff2` | the latin subset of the same font, used by the sign-in pages and by the docs site (`docs/site/src/styles/docs.css` loads `/static/roboto-condensed.woff2`) | yes, OFL-1.1; `static/roboto-condensed-OFL.txt` is in the repository but not embedded |
| `internal/web/web.go` `templates/*.html`, `static/idp.css`, `static/passkey.js`, `static/favicon.svg` | ours | no |
| `internal/mail/mail.go` `templates/*.txt` | ours | no |
| `internal/docs/docs.go` `all:dist` | the Astro build of `docs/site`: our HTML, our CSS, our SVG diagrams under `_astro/`; no script (the `/docs` CSP forbids one and `frontend/scripts/check.sh` checks it); `grep -ril 'licen\|copyright'` over the build finds nothing | no |
| `migrations/migrations.go` | our SQL | no |
| the executable itself | the Go standard library and 40 modules (`CGO_ENABLED=0 GOOS=linux go list -deps ./cmd/idp`; the same 40 for `arm64`) | yes |

`backend/cmd/rp` (the development relying party) is not in the release image and is out of scope.

The 40 Go modules and their licence files, read from the module cache on 2026-12-05: every one has a
licence file at its root (`LICENSE`, `License`, `LICENSE.txt`, `LICENSE.md`); `modernc.org/libc` and
`modernc.org/sqlite` add `LICENSE-3RD-PARTY.md` and further `LICENSE-*` files (SQLite's public-domain
blessing, `sqlite-vec`'s MIT); `modernc.org/memory` adds `LICENSE-GO`, `LICENSE-LOGO`, `LICENSE-MMAP-GO`;
`go.yaml.in/yaml/v3` adds a `NOTICE`; the `golang.org/x/*` modules add `PATENTS`. Licences found: MIT,
BSD-2/3-Clause, Apache-2.0, MPL-2.0 (one: the MySQL driver). Together about 185 KB of text.

### The web apps' licence lists already exist

Angular's production build (`extractLicenses`, on by default; only the `development` configuration in
`frontend/angular.json` turns it off) writes `3rdpartylicenses.txt` into each app's output root,
`backend/internal/spa/dist/{profile,admin}/`. It lists exactly the npm packages bundled into that app,
each with its licence text: for the profile app `@angular/core`, `rxjs`, `tslib`, `@angular/common`,
`lucide`, `@angular/platform-browser`, `@angular/router`, `@fontsource-variable/roboto-condensed`. The spa
handler serves every regular file of a build other than `index.html` without a session
(`backend/internal/spa/spa.go`), so `GET /profile/3rdpartylicenses.txt` already answers 200 as
`text/plain`. Nobody links to it.

## Goals / Non-Goals

**Goals**

- Every third-party work in the binary is credited on one page, `/attributions`, reachable from both apps.
- The notices that cannot be hand-maintained (Go modules, npm packages) are produced by the build tools
  and kept fresh by the checks CI already runs.
- The logo folder holds all logos and all their metadata; adding a logo from outside Simple Icons is
  possible, licence-checked, and drawn like the rest.
- As many logos as the licence rule allows (the owner: "add as much as possible"): every self-hostable
  web application and common sign-in target that Simple Icons or the project itself offers under an
  acceptable licence, about 250 in all.

**Non-Goals**

- Legal advice or a licence-compliance programme. The page meets the plain reading of each licence's
  notice clause; nothing more.
- Credits for build-time tools that ship nothing into the binary (the Angular CLI, Astro, vitest,
  TypeScript, the Go toolchain beyond its standard library).
- A link from the sign-in pages or the docs site (Decision 9).

## Decisions

### Decision 1: One manifest, `backend/internal/applogos/logos.json`, that is also the generator's input

Today the facts about the logos are split: the names, the six title overrides and the three scales are
constants in `frontend/scripts/app-logos.mjs` (`NAMES`, `TITLES`, `SCALE`), the source and licence are
prose in `NOTICE.md`, and the titles reach the picker only through the generated `app-logos.ts`. After
this change every fact lives in one file next to the SVGs:

```
backend/internal/applogos/
  applogos.go          //go:embed *.svg logos.json; Has, File, and Logos() for the page
  logos.json           the manifest (input and output of the generator)
  marks/netbird.svg    a hand-added mark, cleaned: paths only (input of the generator, not served)
  licenses/GPL-3.0.txt the full text of a licence that asks to be carried (Decision 8), embedded, served
  forgejo.svg          generated, served at /static/app-logos/forgejo.svg
  jellyfin.svg         generated
  netbird.svg          generated from marks/netbird.svg
  NOTICE.md            three lines: see logos.json; trademarks; how to regenerate
```

`marks/` is a subdirectory, so `//go:embed *.svg` does not pick it up and its files are never served.

The manifest, abridged (one entry of each kind):

```json
{
  "simple_icons": "16.39.0",
  "logos": [
    { "name": "forgejo", "title": "Forgejo", "origin": "simple-icons",
      "source": "https://github.com/simple-icons/simple-icons/blob/16.39.0/icons/forgejo.svg",
      "upstream": "https://codeberg.org/forgejo/meta/raw/branch/readme/branding/logo/forgejo-monochrome.svg",
      "license": "CC-BY-SA-4.0", "author": "Caesar Schinas" },
    { "name": "jellyfin", "title": "Jellyfin", "origin": "simple-icons",
      "source": "https://github.com/simple-icons/simple-icons/blob/16.39.0/icons/jellyfin.svg",
      "upstream": "https://github.com/jellyfin/jellyfin-ux/…",
      "license": "CC0-1.0" },
    { "name": "opnsense", "title": "OPNsense", "origin": "simple-icons", "scale": 0.8,
      "source": "…", "upstream": "…", "license": "CC0-1.0" },
    { "name": "netbird", "title": "NetBird", "origin": "manual",
      "source": "https://github.com/netbirdio/netbird/blob/c6e0765ad1d79ab01b88e13ba128b2c798846a14/client/ui/frontend/src/assets/logos/netbird.svg",
      "license": "BSD-3-Clause", "author": "NetBird GmbH & AUTHORS",
      "notice": "BSD 3-Clause License\n\nCopyright (c) 2022-2026 NetBird GmbH & AUTHORS\n\nRedistribution and use …" },
    { "name": "harbor", "title": "Harbor", "origin": "simple-icons", "added": "2026-12-05",
      "source": "https://github.com/simple-icons/simple-icons/blob/16.39.0/icons/harbor.svg",
      "upstream": "https://github.com/cncf/artwork/blob/ff2b2b5…/projects/harbor/icon/black/harbor-icon-black.svg",
      "license": "LicenseRef-custom",
      "terms": "https://github.com/cncf/artwork/blob/<commit>/LICENSE.md", "author": "<as the artwork names it>" },
    { "name": "openwebui", "title": "Open WebUI", "origin": "manual", "unaltered": true,
      "source": "https://github.com/open-webui/open-webui/blob/<commit>/static/static/favicon.svg",
      "license": "LicenseRef-custom",
      "terms": "https://github.com/open-webui/open-webui/blob/<commit>/LICENSE",
      "author": "Open WebUI Inc.", "notice": "Open WebUI License\n\nCopyright (c) 2023- Open WebUI Inc. …" }
  ]
}
```

The fields, and who writes them:

| Field | Meaning | `simple-icons` entry | `manual` entry |
|---|---|---|---|
| `name` | the logo's name (file name, value of `clients.logo`) | hand | hand |
| `origin` | `simple-icons` or `manual` | hand | hand |
| `title` | shown in the picker and on the page | filled from Simple Icons when absent, then kept | hand |
| `scale` | optional, 0 < scale ≤ 1: the mark drawn smaller on the disc (Decision 4) | hand | hand |
| `source` | the exact file the mark was taken from: for Simple Icons the file at the pinned tag in its repository, for a manual entry the upstream file at a commit | generator | hand |
| `upstream` | where Simple Icons took the mark from (its data's `source`), so a CC BY credit can name the original | generator | absent |
| `license` | an SPDX id from the known table of Decision 2; for Simple Icons from its data (`CC0-1.0` when the data has none, `LicenseRef-custom` when the data says `custom`). On a Simple Icons entry whose data says `custom`, a hand-written known id is kept: the terms turned out to be a standard licence (Decision 2, "custom terms") | generator; hand where the data says `custom` | hand |
| `terms` | the URL of the owner's own terms; present exactly when `license` is `LicenseRef-custom`, or, on a Simple Icons entry whose data says `custom`, the data's URL as the evidence for a hand-written `license`. For Simple Icons the data's `license.url` unless written by hand (a more specific page, Decision 2) | generator, kept when hand-written | hand |
| `added` | the date (`YYYY-MM-DD`) the entry was first drawn: the "relevant date" of the change notice the GPL family asks for (Decision 8) | generator, when absent; then kept | generator, when absent; then kept |
| `unaltered` | `true` when the terms forbid altering the mark (any `CC-BY-ND-*`, and a custom licence whose terms say so): the generator draws it without recolouring or scaling (Decision 2) | hand (required `true` for `-ND-`) | hand |
| `author` | the creator or copyright holder to credit; required unless `CC0-1.0` or `Unlicense` | hand (Simple Icons' data has no author) | hand |
| `notice` | the upstream's licence text with its copyright line, verbatim; required for `MIT`, `ISC`, `BSD-2-Clause`, `BSD-3-Clause`; for `Apache-2.0` the upstream's `NOTICE` file when it has one; for `LicenseRef-custom` when the terms ask for their text to be carried | hand | hand |
| `attribution` | optional: a credit text the upstream asks for in a specific form, shown instead of the composed one | hand | hand |

The generator (`node frontend/scripts/app-logos.mjs`, run by hand as today) reads the manifest, fetches
the pinned Simple Icons release (`npm pack`, as today), checks and fills every `simple-icons` entry,
checks every `manual` entry, draws every SVG, removes `*.svg` files that no entry names, rewrites
`logos.json` (entries sorted by name, two-space indentation, so a regeneration diff is readable) and
`frontend/projects/admin/src/app/app-logos.ts`. It never changes a hand-written field; it rewrites only
`source`, `upstream`, `license`, `terms` (and a missing `title` or `added`) of `simple-icons` entries,
keeping a hand-written `license`/`terms` where the data says `custom`. It writes
nothing when any check fails, naming the entry: a name missing from Simple Icons, a refused licence (a
non-commercial one, or an id not in the known table of Decision 2), a field the licence requires that is
missing (`author`, `notice`, `terms`, `unaltered` for `-ND-`), a `scale` on an `unaltered` entry, a
licence whose text must be carried (Decision 8) without that text in `licenses/`, a manual entry without `marks/<name>.svg`, a mark
that fails the shape rules (Decision 3), the reserved name `upload`, a duplicate name.


Adding a Simple Icons mark is one line in `logos.json` and a run: `{ "name": "peertube", "origin":
"simple-icons", "author": "Framasoft" }`.

**Titles: a known trade-off.** Because a `title` present in the manifest is kept, a title Simple Icons
renames in a later release is not followed until someone deletes it from the manifest. Titles change
rarely, and the six that differ on purpose today (`Argo CD`, `qBittorrent`, `Radarr`, `SonarQube`,
`Sonarr`, `Sonatype Nexus`) need exactly this behaviour; a separate `title_override` field was rejected
as one more field for the same effect.

Rejected:

- **Keep `NAMES`/`TITLES`/`SCALE` in the script and only write the manifest as output.** Then a manual
  entry's metadata (hand-written) and a Simple Icons entry's (generated) would have different homes, and
  the owner asked for "one folder holding all logos plus metadata".
- **A sidecar file per logo** (`forgejo.json` next to `forgejo.svg`). About 250 files instead of one, and the
  page needs them all anyway.
- **Metadata inside each SVG** (`<metadata>` or comments). Served to every browser that loads a logo,
  and the files are generated.
- **YAML.** The generator is Node and the reader is Go; both read JSON with their standard library.
- **Serving the picker list from the manifest over the admin API** instead of generating `app-logos.ts`.
  A new endpoint for a list that changes only when the binary does. The manifest itself cannot be
  imported into the Angular build either: it would put every `notice` text into the admin bundle.

### Decision 2: Logo licences: everything known except non-commercial; the duties are recorded, not avoided

**The owner's decision (2026-12-05), replacing the four-licence rule this proposal first had.** The
owner accepts terms that are "slightly problematic" in exchange for coverage: a logo is refused only
when its licence is **non-commercial**, or when its licence string is one the generator does not know.
Every other licence is accepted, and what it asks for is recorded in the manifest and shown on the
attributions page.

Simple Icons 16.39.0's own data, counted by licence, shows what the rule lets in and what it keeps out:

| Licence in the data | Marks | Under this rule |
|---|---|---|
| (none, i.e. `CC0-1.0`) | 3262 | accepted |
| `Apache-2.0` | 49 | accepted |
| `MIT` | 30 | accepted |
| `CC-BY-SA-4.0` / `-3.0` / `-2.5` / `-2.0` | 29 / 11 / 3 / 1 | accepted |
| `CC-BY-4.0` / `-3.0` / `-2.5` | 19 / 4 / 1 | accepted |
| `custom` (with a `url` to the terms) | 23 | accepted as `LicenseRef-custom`, terms recorded |
| `GPL-2.0-*`, `GPL-3.0-*`, `AGPL-3.0-*` | 4 / 12 / 2 | accepted |
| `MPL-2.0` | 7 | accepted |
| `BSD-3-Clause` | 5 | accepted |
| `Unlicense` | 1 | accepted |
| `CC-BY-ND-4.0` | 2 (`jpeg`, `slint`) | accepted, drawn unaltered |
| `CC-BY-NC-4.0`, `CC-BY-NC-SA-*`, `CC-BY-NC-ND-4.0` | 4 / 4 / 3 | **refused** (Misskey, Let's Encrypt, Vue.js, Sass, …) |

**The known table.** The generator knows these ids, each with what it requires of the entry (Decision 1)
and how the page presents it (Decision 8); `<v>` is `2.0`, `2.5`, `3.0` or `4.0`, `<g>` is `-only` or
`-or-later`:

| Ids | Entry must have | Page shows |
|---|---|---|
| `CC0-1.0`, `Unlicense` | nothing more | the licence, linked |
| `CC-BY-<v>`, `CC-BY-SA-<v>` | `author` | the composed credit; for `-SA-` "this rendering is licensed <same licence>" |
| `CC-BY-ND-<v>` | `author`, `unaltered: true` | the credit, "shown unaltered" |
| `MIT`, `ISC`, `BSD-2-Clause`, `BSD-3-Clause` | `author`, `notice` | the credit, the notice folding out |
| `Apache-2.0` | `author`; `notice` if upstream has a `NOTICE` | the credit, a link to the licence text the binary carries, the `NOTICE` folding out |
| `MPL-2.0` | `author` | the credit, the licence linked, "this file is its own source" |
| `GPL-2.0<g>`, `GPL-3.0<g>`, `LGPL-2.1<g>`, `LGPL-3.0<g>`, `AGPL-3.0<g>` | `author` | the credit, a link to the licence text the binary carries, "this file is its own source" |
| `LicenseRef-custom` | `author`, `terms`; `unaltered` and `notice` when the terms ask for them | the credit, "under its owner's own terms" linking `terms`, the notice folding out if any |

Refused: every id containing `-NC` (`CC-BY-NC-*`, `CC-BY-NC-SA-*`, `CC-BY-NC-ND-*`), and every id not in
the table, so a licence nobody has read cannot slip in under a typo or a new Simple Icons value. Adding a
licence later is a row in the generator's table, a row here, and nothing in the spec (the spec states the
rule, not the list).

`MPL-2.0` and `Unlicense` were not in the owner's list. They are added to the known table here because
they ask less than licences the owner did accept (`Unlicense` is a public-domain dedication like CC0;
MPL-2.0 is file-level copyleft, weaker than the GPL). No logo the owner listed uses them; the sweep
(Decision 5) may. **Confirmed by the review** (the owner left it to the review): both stay in the table.
The owner's rule is "refuse only non-commercial and unknown"; both are known, neither is non-commercial,
and each asks no more than a licence the owner accepted (Unlicense is a public-domain dedication like
CC0; MPL-2.0 for a single SVG file, which is its own source form, asks for the licence to be named and
linked, as the page does). Refusing them would be the one place the rule is stricter than the owner's.

**Why non-commercial is refused.** PicoIDP is Apache-2.0: anyone may run it, sell it, ship it inside a
product or offer it as a paid service. A file under CC BY-NC inside the binary carries its own condition,
"not primarily intended for or directed towards commercial advantage or monetary compensation" (CC BY-NC
4.0 §1(i)), and that condition travels with every copy of the binary. Someone who uses PicoIDP
commercially, as Apache-2.0 plainly allows, would be in breach of the logo's licence without ever having
chosen that logo. Unlike every other duty in this table, NC cannot be met by a credit or a text: it
restricts *who may use the binary at all*. That rules out **Misskey** (`CC-BY-NC-SA-4.0`), which the owner
named; any other NC mark the sweep meets is refused the same way, by the generator, naming it.

**Why GPL, LGPL and AGPL are acceptable.** A GPL-family licence, applied to a logo, asks for two things:
that the licence text accompany the work, and that whoever receives the work in non-source form can get
its source. For an SVG logo both are cheap:

- *The SVG is its own source.* The GPL defines source as "the preferred form of the work for making
  modifications to it". For a vector logo that is the SVG itself, which is exactly what the idp serves at
  `/static/app-logos/<name>.svg`, our change (the white disc around it) included, in plain text. Anyone
  who receives the binary or loads the logo has the source in hand. The manifest's `source` additionally
  points at the upstream file at a fixed commit.
- *The licence text travels with it.* The texts of the GPL-family licences in use are committed under
  `backend/internal/applogos/licenses/` and served under `/attributions/licenses/` (Decision 8). An
  `LGPL-3.0` entry needs `GPL-3.0.txt` as well, since LGPL-3.0 is a set of additional permissions on top
  of the GPL and asks for both texts.
- *The change is marked and the result stays under the same licence.* Putting the mark on a disc (and,
  for Stalwart, cutting the symbol out of the wordmark) makes a modified version, and GPL-3.0 §5(a)/(c)
  (GPL-2.0 §2(a)/(b) alike) ask for "prominent notices stating that you modified it, and giving a relevant
  date", and that the modified version be licensed under the same licence. The page's credit for a
  GPL-family logo therefore states the change with the entry's `added` date and that "this rendering is
  licensed <same licence>" (Decision 8). (Review fix: the first version carried neither.)
- *It does not reach the rest of the binary.* The logo is a separate file, not linked or combined with the
  program: GPL-3.0 §5 says "inclusion of a covered work in an aggregate does not cause this License to
  apply to the other parts of the aggregate", and GPL-2.0 has the same "mere aggregation" sentence. AGPL-3.0
  §13 (network use) concerns a modified *program* users interact with; the logo is not a program, and its
  complete source is what is served anyway.

The earlier version of this decision rejected the GPL family as "an argument nobody wants to have". The
owner accepts that argument in exchange for marks like HedgeDoc, Akaunting, Deluge and Stalwart; the
reasoning above is what this change would answer it with.

**Why "custom" is acceptable, and how it is recorded.** Simple Icons marks a licence `custom` when the
mark's owner publishes their own terms; its data then carries a `url` to them. Examples from the owner's
list: Harbor and Keycloak (the Linux Foundation's trademark usage page), Lemmy (the project's `LICENSE`),
Pleroma (the project's `COPYING`). These are not SPDX licences, so the manifest records
`"license": "LicenseRef-custom"` (SPDX's own convention for a licence outside its list: `LicenseRef-`
followed by a local name) together with `"terms": "<url>"`. The implementer reads each set of terms once,
when adding the mark, and sets `unaltered` or `notice` when the terms ask for them. The attributions page
says next to each such logo that it is used "under its owner's own terms" and links them.

**Custom terms must actually permit the use; otherwise the mark is skipped (review fix).** "Custom" in
Simple Icons' data means only "not an SPDX licence"; it does not mean the terms grant anything. A
trademark policy, in particular, governs use of the *mark*, and need not license the *artwork*'s
copyright at all. So the rule for a `custom` entry, applied by the implementer and recorded in the
implementation report with the decisive sentence quoted:

- **accept** when the terms (or the artwork's own `LICENSE`/`README` they lead to) allow showing the
  artwork to identify the product or state compatibility with it, without asking for permission per use;
- **record the standard licence instead** when the "terms" are in fact a standard licence covering the
  file (the manifest then holds that SPDX id by hand, with the data's URL kept in `terms` as evidence;
  the generator keeps both);
- **skip** when they require written permission, forbid use in other software, grant nothing for the
  artwork, or cannot be read.

What the review found on 2026-12-05, for the implementer to re-verify:

| Mark | Simple Icons' `url` | Finding | Expected outcome |
|---|---|---|---|
| Harbor | the Linux Foundation's trademark usage page | Simple Icons' `source` is `cncf/artwork` (`projects/harbor/icon/black/harbor-icon-black.svg`), whose `LICENSE.md` says "All artwork in this repo is made available under the Linux Foundation trademark usage guidelines" and quotes that "certain marks … have been created to enable you to communicate compatibility or interoperability of software or products", provided nothing implies sponsorship or endorsement | **add**, `terms` set by hand to `https://github.com/cncf/artwork/blob/<commit>/LICENSE.md` (more specific than the general page); a sign-in tile naming the application is a statement of interoperability, and the page's trademark sentence disclaims endorsement |
| Keycloak | the same page | Simple Icons' `source` is `keycloak/keycloak-misc` (`logo/icon-black.svg`), a repository with no licence file. The general page itself grants no copyright licence ("A copyright license … does not include an implied right or license to use a trademark") and asks for written permission for logo use in products or marketing. `cncf/artwork` has a `projects/keycloak/` directory | **add only** if the Simple Icons path matches Keycloak's icon in `cncf/artwork` (then `terms` = that `LICENSE.md`, as Harbor); otherwise **skip** |
| Lemmy | `LemmyNet/lemmy`'s `LICENSE` | that file is the GNU AGPL 3.0, a standard licence | **add** with `license` set by hand to the AGPL id the file states (`AGPL-3.0-only` unless it says "or later"), `terms` kept as evidence; the GPL-family duties then apply |
| Pleroma | Pleroma's `COPYING` | could not be read here (the GitLab host refused) | the implementer reads it and applies the rule above: a standard licence for the logo → that id by hand; own terms → accept or skip |


The rejected alternative was a separate id per owner (`LicenseRef-linuxfoundation-trademark`,
`LicenseRef-openwebui`, …): more precise, but every new one would be a new id in the generator's known
table, and the `terms` URL already says which terms apply.

**No-derivatives marks ("may not be altered"): drawn unaltered.** CC BY-ND licences and some custom
terms (Open WebUI's licence forbids "altering, removing, obscuring, or replacing any 'Open WebUI'
branding, including … the logo") allow the mark to be shown but not changed. The manifest records this
as `"unaltered": true`, and the generator then:

- never recolours the mark: a Simple Icons mark is drawn exactly as Simple Icons' file renders it. The
  files carry no `fill` (`icons/forgejo.svg` in 16.39.0 is `<svg role="img" viewBox="0 0 24 24" …><path
  d="…"/></svg>`), so they render black; the brand colour is a separate field of Simple Icons' data that
  the generator applies to every *other* mark. An unaltered mark therefore gets no `fill` (black), which is
  always visible on white, and no contrast check applies to it. (Review fix: the first version drew it in
  the brand colour and failed below 1.5:1; but applying the brand colour is itself a change to the file
  as published, and the failure rule guarded against a problem the black rendering cannot have.)
- never applies a `scale` (a `scale` on an `unaltered` entry fails the generator), and the edge-to-edge
  treatment of Decision 4 is not applied to it;
- for a manual mark, keeps the upstream rendering exactly: cleaning (Decision 3) may change markup
  (CSS classes turned into `fill` attributes, editor metadata dropped) but never a shape, a colour, a
  proportion or a crop. Open WebUI's file is a single embedded image and is kept byte for byte.

**What "drawn inside the disc" means for an unaltered mark.** Every mark, of either origin, is fitted into
the same 24 × 24 box, centred, its aspect ratio kept and nothing cut off (`preserveAspectRatio="xMidYMid
meet"`, Decision 3). That box sits in the middle of the white disc of radius 19: its corners are
12 × √2 ≈ 17 from the centre, so the whole mark lies on the disc and the rim never cuts or covers any of
it. The disc is the ground the mark is shown on, as a page's background is; the mark itself is not
touched. "Unscaled" means no `scale` factor is applied on top of that fit: the mark is drawn at the
same size as every other logo in the set, which is the size any display of it (a favicon, a README) has
to choose. Fitting a vector mark into a box is not an alteration in the licences' sense either: CC BY-ND
4.0 §2(a)(4) lets the licensee "make technical modifications necessary to exercise the Licensed Rights
… in all media and formats", and says such modifications "never produce Adapted Material"; displaying a
logo at all means choosing its size. The optional `scale` is refused on unaltered entries anyway, so the
question only arises for the fit, which every display makes. A worked example, Open WebUI's 500 × 500 image:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><title>Open WebUI</title><circle cx="12" cy="12" r="19" fill="#fff"/><svg width="24" height="24" viewBox="0 0 500 500"><image width="500" height="500" href="data:image/png;base64,iVBORw0KGgo…"/></svg></svg>
```

The credit on the page says "shown unaltered on a white disc" instead of listing changes.

The rejected alternative was to skip every no-derivatives mark, as the first version of this decision
did ("ND forbids the white disc"). On reflection the disc does not alter the mark, which is drawn
whole and unchanged on top of it; and the owner wants the marks.

**OpenBao.** Simple Icons records OpenBao's mark as `CC-BY-SA-4.0`. The upstream artwork repository,
`https://github.com/openbao/artwork` (the file Simple Icons names, `black/openbao-single-black.svg`), is
licensed `CC-BY-4.0` (its `LICENSE`, committed 2024-03-04). The owner left the choice open ("record
upstream's value next to Simple Icons', or as Simple Icons says"). **Decision: the manifest records
Simple Icons' value only**, as for every other Simple Icons entry: Simple Icons' file is what we take, its
declaration is the stricter of the two, and a credit under CC BY-SA satisfies CC BY as well. A second
licence field for one logo was rejected as a field that would be empty 249 times; the upstream's
licence is noted here instead.

### Decision 3: Hand-added marks are cleaned by hand, drawn by the generator, and limited to plain shapes

An upstream logo file is rarely fit to embed: LiteLLM's `litellm_monogram.svg` styles its paths through a
`<style>` block and class names, Open WebUI's `favicon.svg` is a PNG wrapped in `<image
xlink:href="data:…">`, and design tools leave ids, `<defs>`, clip paths and editor metadata behind. So
the implementer turns the upstream file into a **mark**: `marks/<name>.svg` holding a root `<svg>` with
the upstream `viewBox` and only `<path>` elements carrying `d`, `fill` and optionally `fill-rule`,
`clip-rule` and `transform` (and `<g>` grouping them, with `fill`/`transform`). Colours stay the
upstream's own: a multi-colour mark (NetBird's orange and red) keeps its colours.

The generator draws a manual mark exactly as it draws a Simple Icons one, with the mark nested so that
any `viewBox` is centred in the same 24 × 24 box:

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="-7 -7 38 38"><title>NetBird</title><circle cx="12" cy="12" r="19" fill="#fff"/><svg width="24" height="24" viewBox="0 0 31 23"><path d="M21.46 0.52…" fill="#F68330"/>…</svg></svg>
```

A nested `<svg>` with a `viewBox` scales its content to fit and centres it (the default
`preserveAspectRatio="xMidYMid meet"`), so NetBird's 31 × 23 mark sits in the middle of the disc without
the implementer recomputing a single coordinate.

**Shape rules**, checked by the generator on every mark and by a Go test (`applogos_test.go`) on every
served file, so a hand edit of a generated file cannot slip past:

- elements only `svg`, `title`, `circle`, `g`, `path`, and `image` under the one exception below;
- no attribute whose name starts with `on`, no `href`/`xlink:href` outside that exception, no `style`
  attribute, no `url(` anywhere: no script, no external reference, no CSS;
- at most 32 KiB per served file (the largest Simple Icons file today is under 10 KiB), 48 KiB for a
  file carrying an embedded image;
- every served `*.svg` has a manifest entry and every entry a file.

**The one exception: an embedded raster image in an `unaltered` manual mark.** Open WebUI publishes its
logo only as `static/static/favicon.svg`, which is a 500 × 500 PNG wrapped in an SVG (`<image
xlink:href="data:image/png;base64,…">`, 29 094 bytes on `main`, 2026-12-05). Its licence forbids altering
the logo, so it cannot be traced into paths (that would be an alteration and a guess), and the owner wants
it if it is small and safe. So a manual mark with `"unaltered": true` may hold **exactly one** `<image>`
element, and the generator and the Go test check all of this:

- its only attributes are `width`, `height`, `x`, `y` and one `href` (or `xlink:href`, written out by the
  generator as `href`);
- the `href` matches `^data:image/(png|jpeg|webp);base64,[A-Za-z0-9+/]+={0,2}$`: a `data:` URI, so
  nothing is fetched; one of three raster types, so it cannot be a nested SVG (`data:image/svg+xml` could
  carry script) or anything else;
- the decoded bytes start with the declared type's signature (`\x89PNG\r\n\x1a\n`, `\xff\xd8\xff`,
  `RIFF….WEBP`), so the type is not merely claimed;
- the served file is at most 48 KiB (the owner's "under ~50 KB").

Why this is safe: a raster image is pixels; it cannot run script, load anything or style the page. The
only risks in SVG are script, external fetches and nested documents, and the three checks above exclude
each of them.

**The CSP change, and why it is still made.** In the places the idp shows logos (the `<img>` of the
apps' `idp-app-logo`, the attributions page) the SVG is loaded as an image: browsers then run no script
in it and fetch nothing external, but do decode `data:` images, so Open WebUI's mark shows whatever the
logo response's own CSP says, at least in Chromium. Whether a browser applies the image response's CSP
to an SVG used as an image is not uniform (Firefox has applied it in the past), and when someone opens
`/static/app-logos/openwebui.svg` directly the SVG is a document and `default-src 'none'` blocks the
embedded PNG for certain. So the built-in logo route's CSP becomes `default-src 'none'; img-src data:;
sandbox`: it still sandboxes the file, as oidc "Client logo files" requires, and admits only inline
images, which the shape rules already limit to one checked raster in one kind of mark. The change is made
in `appLogo` only: `logoHeaders` is shared with the uploaded logos at `/client-logos/{id}`, which are PNG
or JPEG and gain nothing from it. (Review fix: the first version did not say where, and changing the
shared helper would have widened the uploads' policy for no reason.)

If re-verification finds Open WebUI's file over 48 KiB, or its content failing these checks, it is
skipped and the reason reported (Decision 5).

Rejected for this exception: **tracing the PNG into paths** (an alteration the licence forbids, and an
approximation); **allowing `data:` URIs generally** (a `data:image/svg+xml` would be a nested document);
**allowing it for marks that are not `unaltered`** (a mark that may be altered can be cleaned into paths,
which is better in every way: smaller, sharp at every size, recolourable).

Rejected:

- **Committing the finished disc SVG by hand.** Two drawings of the same disc (generator and human)
  drift; a rescale for one logo would mean editing coordinates by hand.
- **Sanitising arbitrary upstream SVG automatically** in the generator. A real sanitiser (CSS classes
  into attributes, clip paths, transforms flattened) is a dependency or a lot of code, for four logos.
  A person cleaning one file and a strict allow-list check is less code and more certain. (The "sanitiser"
  this change has is that allow-list check: it never rewrites a file, it only accepts or refuses.)

### Decision 4: The per-logo scale is a manifest field for both origins

Commit `69c2f1f` added `SCALE` to the generator: OPNsense, pfSense and Roundcube, whose marks fill their
24 × 24 box to the edge, are drawn at 0.8 so they keep clear of the disc's rim:

```svg
<path fill="#d94f00" transform="translate(12 12) scale(0.8) translate(-12 -12)" d="…"/>
```

The constant moves into the manifest as the optional `scale` of those three entries (`0.8`), and the
generator applies it the same way to a manual mark, as a `transform` on the nested `<svg>`'s wrapping
`<g>`. A manual mark that crowds the disc gets a `scale` like any other; the implementer judges this by
eye in the admin app's picker. Values outside `0 < scale ≤ 1` fail the generator. An `unaltered` entry
may not have a `scale` (Decision 2).

**Applied to every new mark that fills its box.** With about 170 marks added, judging each by eye is not
practical, so the implementer narrows it first: a small throwaway script (not committed) computes each
new Simple Icons path's bounding box from its `d` and lists the marks whose box spans the whole 24 × 24
in both directions (≥ 23.5 wide and high), i.e. those that can reach the box's corners, which lie closest
to the rim. A round mark spanning 24 × 24 touches the box only at four edge midpoints, 12 from the
centre, and needs nothing; a square or nearly square mark puts ink at the corners, 17 from the centre,
against a rim at 19, which is what made OPNsense, pfSense and Roundcube look cramped. The implementer
renders the listed marks in the picker, gives `"scale": 0.8` to those that crowd the rim like those
three, and records which ones in the implementation report. Unaltered marks are excluded. The three
existing scales are kept as they are.

### Decision 5: The hand-added logos, the logos added from Simple Icons, and the skip rule

The rule for the implementer: **add a hand-added logo only when the exact file's licence is verified
from the project's own repository or press kit and is accepted by Decision 2 (not non-commercial, a known
id); otherwise, or when the project publishes no usable file, skip it and list it, with the reason, in
the implementation report.** The `source` is the file's URL at
a fixed commit, never a branch. A trademark does not change this: like every logo here the marks are
their owners' trademarks and are used only to identify the application (the page and `NOTICE.md` say
so).

What this proposal's author found on 2026-12-05 (GitHub API, the repositories' `LICENSE` files):

| Logo | File found | Licence of that file | Expected outcome |
|---|---|---|---|
| **LiteLLM** | `litellm/ui/litellm-dashboard/public/assets/logos/litellm_monogram.svg` in `BerriAI/litellm` (commit `122677a35444…`), one colour `#0117be`, styled by a `<style>` block | `MIT`, "Copyright (c) 2023 Berri AI": the repository's `LICENSE` puts everything outside `litellm/enterprise/` under MIT | **add**: clean to paths with `fill="#0117be"`, `notice` = the MIT text with that copyright line |
| **NetBird** | `client/ui/frontend/src/assets/logos/netbird.svg` in `netbirdio/netbird` (commit `c6e0765ad1d7…`), three paths in `#F68330` and `#F05252`, 31 × 23 | `BSD-3-Clause`, "Copyright (c) 2022-2026 NetBird GmbH & AUTHORS": the `LICENSE` covers the repository except `management/`, `signal/`, `relay/`, `combined/` (AGPL-3.0); `client/` is outside those | **add** |
| **Open WebUI** | `static/static/favicon.svg` in `open-webui/open-webui` (commit `926f826eaef6…` on `main`, 2026-12-05): a 500 × 500 PNG wrapped in SVG, 29 094 bytes | the "Open WebUI License": BSD-3 terms (so the copyright notice must be reproduced) plus a clause forbidding "altering … any 'Open WebUI' branding, including … the logo" except in small deployments or with permission; not an SPDX licence | **add** (owner's decision): `LicenseRef-custom`, `terms` = the `LICENSE` at that commit, `notice` = its text, `"unaltered": true`; the PNG kept byte for byte under the embedded-image exception (Decision 3). Skip only if the file is over 48 KiB or fails those checks. Also check `LICENSE_HISTORY`: if the favicon predates the branding clause it is under the earlier BSD-3-Clause terms, which are recorded instead |
| **Stalwart** | `img/logo-red.svg` in `stalwartlabs/stalwart` (commit `a0b3c630c1da…`), the only image besides `demo.gif`: a wordmark, viewBox 481.62 × 82.75, styled by a `<style>` block (`#DB2D54` red, `#100E42` navy). Its left part, x from 99.5 to 193.9, is the symbol (three `<polygon>`s and one `<path>`); the lettering starts at x ≈ 227 | `AGPL-3.0-only` (the repository; dual-licensed with the proprietary Stalwart Enterprise License); no separate logo licence | **add** (owner's decision): the symbol alone, cleaned into paths (polygons written as `M…L…Z`, classes as `fill`), viewBox of the symbol's own extent; `license` `AGPL-3.0-only`, `author` "Stalwart Labs". Taking the symbol out of the wordmark is a modification, which AGPL allows; the cleaned SVG is its own source. Skip only if the symbol turns out not to be separable |

Simple Icons 16.39.0 has none of the four. The implementer verifies each finding again at the time of
implementation (licences change: Open WebUI's did, see its `LICENSE_HISTORY`) and reports what was added and what was
skipped.

**Refused by name: Misskey** (Simple Icons 16.39.0: `CC-BY-NC-SA-4.0`), non-commercial (Decision 2).

**The Simple Icons marks added (owner's list, every slug checked against 16.39.0's data on 2026-12-05;
none duplicates one of the 81 shipped today):**

- `CC0-1.0`, 101 marks: 1password, adminer, anydesk, appsmith, baserow, bigbluebutton, bitbucket,
  borgbackup, budibase, caddy, caprover, ceph, checkmk, cloudflare, cockpit, coolify, cryptpad, dbeaver,
  diaspora, directus, docker, docusaurus, dovecot, drone, drupal, duplicati, elasticsearch, ente, erpnext,
  esphome, excalidraw, ghostfolio, github, graylog, grocy, haproxy, helm, homebridge, hugo, invidious,
  invoiceninja, jaeger, joomla, joplin, k3s, keepassxc, kodi, kuma, libreoffice, logseq, logstash,
  mariadb, matomo, metabase, mikrotik, mongodb, mysql, nebula, netdata, nginx, obsidian, octoprint, odoo,
  onlyoffice, openhab, openwrt, passbolt, penpot, phpmyadmin, piwigo, plane, plume, pocketbase, podman,
  postgresql, posthog, rabbitmq, rclone, redash, redis, rustdesk, seafile, sentry, signal, sourcehut,
  strapi, supabase, talos, tasmota, teamviewer, tekton, thunderbird, trilium, ubiquiti, unraid, veeam,
  victoriametrics, webmin, xmpp, zerotier, zigbee2mqtt.
- Under other licences, 17 marks (values from the data): `umami` (`MIT`); `authelia`, `apache`
  (`Apache-2.0`; `apache` later skipped, see the verification note at the end); `dolibarr`, `forgejo`, `openbao`, `peertube` (`CC-BY-SA-4.0`); `jenkins`
  (`CC-BY-SA-3.0`); `redmine` (`CC-BY-SA-2.5`); `jekyll` (`CC-BY-4.0`); `akaunting`, `deluge`
  (`GPL-3.0-only`); `hedgedoc` (`AGPL-3.0-or-later`); `harbor`, `keycloak` (`custom`, the Linux
  Foundation's trademark usage page); `lemmy` (`custom`, Lemmy's `LICENSE`); `pleroma` (`custom`,
  Pleroma's `COPYING`). The four `custom` ones go through the custom-terms rule of Decision 2 (accept,
record the standard licence, or skip); the review expects Harbor in, Lemmy in as AGPL, Keycloak and
Pleroma open.

For each non-CC0 mark the implementer finds the `author` (and `notice` where Decision 2's table requires
it) in the upstream named by the data's `source`, and reads each custom `terms` page to decide `unaltered`
and `notice`.

**The sweep.** After the listed marks, the implementer goes through Simple Icons 16.39.0 once more for
self-hostable web applications and common sign-in targets still missing, in the spirit of the
awesome-selfhosted categories: wikis and knowledge bases, git forges, CI/CD, monitoring and logging,
media servers, home automation, office and documents, chat and video, password managers, backup, finance
and accounting, project management, and the services people commonly sign in to with an idp. Each
candidate passes the same rule (refused only when non-commercial or unknown). The additions are written
into this section, as a list in the form above, as part of the implementation, so the change records
what it ships. The aim is about 250 logos in all (81 + 118 listed + 4 hand-added + the sweep).

**The sweep's additions (implementation, 2026-12-05), 49 marks, all checked against 16.39.0's data:**

- `CC0-1.0`, 49 marks: affine, appwrite, backstage, cachet, caldotcom, camunda, chatwoot, cloudron,
  coder, collaboraonline, concourse, consul, fireflyiii, gerrit, glance, gocd, grav, hasura, homepage,
  icinga, jfrog, keystone, kong, mautic, mlflow, monica, moodle, nomad, octopusdeploy, openstack,
  overleaf, payloadcms, plausibleanalytics, prefect, revoltdotchat, rstudioide, rundeck, sensu, siyuan,
  spinnaker, teamcity, temporal, thanos, tiddlywiki, typo3, umbrel, verdaccio, wagtail, yunohost.
- Under other licences: none. Considered and left out: `apacheairflow`, `apacheguacamole`,
  `apachenifi`, `apachesuperset` (`Apache-2.0` in the data, but the ASF's press kit says third parties
  may not use official Apache project logos "without written permission"; `apache` itself was kept at first, as the
  owner listed it, and skipped by the verification for the same reason); `nodebb` (`CC-BY-NC-4.0`, refused); `opentelemetry`, `fluentd`,
  `saltproject` (no web application to sign in to). Most popular self-hosted applications missing from
  the list (DokuWiki, MediaWiki, Zabbix, Navidrome, Wiki.js, …) are not in Simple Icons 16.39.0. Hosted
  services that only take SAML (Notion, Zoom, Datadog, …) were not added: the idp is an OpenID Connect
  provider.

For three of the new Simple Icons marks, the `author` values found: **Forgejo** "Caesar Schinas" (Forgejo's

`branding/README.md`: "The logo was created by Caesar Schinas", CC BY-SA 4.0); **PeerTube** "Framasoft"
(PeerTube's `README.md`: "CC BY-SA 4.0, by Framasoft"); **OpenBao** "OpenBao" as the project (the artwork
repository names no individual; the implementer checks `https://openbao.org/docs/policies/brand/`, which
could not be read here, and uses what it names).

### Decision 6: Go licence texts: a small generator in the repository, its output committed, checked by `check.sh`

**What is generated.** `backend/internal/notices/gen/main.go`, a `main` package using only the standard
library, run as `go generate ./internal/notices` (the directive in `notices.go` is `//go:generate go run
./gen`) from `backend/`:

1. `go list -deps -f '{{with .Module}}…{{end}}' ./cmd/idp` with a fixed environment, `CGO_ENABLED=0
   GOOS=linux GOFLAGS=-mod=readonly GOWORK=off`, no build tags, run once for `GOARCH=amd64` and once for
   `GOARCH=arm64`, the union taken, the main module (`.Main`) left out: the modules whose packages are
   compiled into a release binary, with path, version, directory in the module cache and replacement if
   any. This is 40 modules, not the 45 modules `go.mod` lists: `-deps` without `-test` leaves out
   test-only and tool-only modules, which are not in the binary and need no notice. (Review fix: fixing
   `GOARCH` and taking the union makes the result independent of the machine the check runs on, so
   `-check` gives the same answer on an amd64 CI runner and in an arm64 tools container; the two lists
   are identical today. Other operating systems differ, `darwin` adds `github.com/mattn/go-isatty` and
   `github.com/ncruces/go-strftime`, but no image or release is built for them.) `go list` downloads a
   module missing from the cache, as `go mod tidy -diff` before it already does, so CI's partially
   cached module directory is enough.
2. Per module, every file at the module root whose name matches
   `^(LICEN[CS]E|COPYING|NOTICE|PATENTS)([.-].*)?$`, case-insensitive, sorted, copied verbatim.
3. The module's licence is identified from its main licence file, the first of `LICENSE`, `LICENCE`,
   `COPYING`, matched case-insensitively and with an optional `.txt` or `.md` (today's 40 use `LICENSE`,
   `License`, `LICENSE.txt` and `LICENSE.md`), by fixed phrases: `MIT` ("Permission is hereby granted,
   free of charge"), `BSD-3-Clause` ("Redistribution and use" with "Neither the name"), `BSD-2-Clause`
   (the former without the latter), `Apache-2.0` ("Apache License" and "Version 2.0"), `MPL-2.0`
   ("Mozilla Public License Version 2.0"), `ISC` ("Permission to use, copy, modify, and/or distribute"
   with "provided that the above copyright notice", so that 0BSD, which shares the first phrase, is not
   taken for ISC). A file matching two (as `go.yaml.in/yaml/v3`'s, "MIT and Apache") gets both, joined
   with ` AND `. The run fails naming the module when there is no licence file, when none of these
   phrases matches, or when the main file mentions "GNU General Public License", "GNU Lesser General
   Public License" or "GNU Affero General Public License" at all: a copyleft module creeping in through a
   dependency update, alone or dual-licensed, needs a person's decision before it ships. (Review fix: the
   first version would have labelled an "MIT or GPL" file plain MIT and passed it, and matched 0BSD as
   ISC.) Checked against the module cache on 2026-12-05: all 40 are recognised by these rules.
4. The Go standard library and runtime, which are in every Go binary: `$(go env GOROOT)/LICENSE` and
   `PATENTS`, as the first entry, without a version (so a patch release of the toolchain does not change
   the file).
5. The output, `backend/internal/notices/go-modules.txt`:

```
Licence texts of the Go code compiled into PicoIDP (cmd/idp). Generated by internal/notices/gen; do not edit.

================================================================================
Module: Go standard library
License: BSD-3-Clause
Source: https://go.dev/doc/install/source

--- LICENSE
Copyright 2009 The Go Authors.
…
================================================================================
Module: github.com/go-sql-driver/mysql v1.10.1
License: MPL-2.0
Source: https://pkg.go.dev/github.com/go-sql-driver/mysql@v1.10.1

--- LICENSE
Mozilla Public License Version 2.0
…
```

`notices.go` embeds the file and parses the `Module:`/`License:`/`Source:` header lines once, at start,
into the list the page shows: only the lines directly after each separator line, so a licence text that
happens to hold a line starting with `Module:` cannot add an entry.

**How it stays fresh.** `backend/scripts/check.sh` (CI's check job, `development/dev check`) runs `go run
./internal/notices/gen -check` after `go mod tidy -diff`: it generates into memory and fails when the
result differs from the committed file ("go-modules.txt is stale: run go generate ./internal/notices") or
when a module is unrecognised. A dependency bump therefore fails CI until the notices are regenerated and
committed, exactly as a missing `go mod tidy` does today. The release `Dockerfile` needs no change: CI's
publish stage runs only after the check stage passed, and the committed file is copied with `backend/`.

**MPL-2.0.** Section 3.2 of the MPL asks that recipients of the executable are told how to obtain the
source of the MPL-covered files. The driver is used unmodified; its `Source:` link
(`pkg.go.dev/…@v1.10.1`, which links the module's repository and the Go module proxy's archive of that
exact version) is that information, shown on the page and in the text file.

**Where the standard library's licence is.** In the official Go distribution and in the `golang` images
the checks run in (CI's `golang:1.26-alpine` with `GOTOOLCHAIN=local`, the tools container, the release
`Dockerfile`'s build stage), `$(go env GOROOT)/LICENSE` exists, and its text has not changed in years, so
`-check` is reproducible across them. Some distribution packages move it (Fedora's `golang` puts it in
`/usr/share/licenses/golang/`, checked on the author's machine); the generator then fails with a message
naming the path and saying to run it through `development/dev check`, rather than guessing elsewhere.

Rejected:

- **`github.com/google/go-licenses`** (or `go-licence-detector`, `lichen`). A new tool to install in the
  tools image and in CI, with its own dependency tree and a history of breaking on new Go releases and on
  the standard library, to do what about 150 lines of standard-library Go do: list modules, copy files,
  match six phrases. Its strength (a licence classifier with confidence scores) is not needed for 40
  modules whose licences are all common.
- **Generating at image build time only** (like the apps' `dist/`, gitignored). Every binary not built by
  the Dockerfile (`go build`, `development/dev up`) would ship without notices, and a licence change in a
  dependency would show in no diff. Committed, the file is reviewed like `go.sum`.
- **Reading the module list at run time** (`runtime/debug.ReadBuildInfo`). Gives paths and versions,
  not licence texts; the texts would still have to be embedded from somewhere.
- **Listing `go.mod`.** Includes modules not in the binary and says nothing about which are.
- **Deduplicating identical licence texts** (the `golang.org/x/*` modules share one BSD text). Saves
  some 15 KB of 190 KB at the cost of a file that is no longer "each module's own files, verbatim".

### Decision 7: The web apps' notices are Angular's own `3rdpartylicenses.txt`, linked, not copied

The page links the lists the builds already produce and the spa handler already serves. Which links
depend on the host, because each app is served on one host only (platform "Host routing"):

| Layout | Page on the base host links | Page on the admin host links |
|---|---|---|
| one host (`IDP_ADMIN_URL` unset) | `/profile/3rdpartylicenses.txt`, `/admin/3rdpartylicenses.txt` | (no admin host) |
| admin host (`IDP_ADMIN_URL` set) | `/profile/3rdpartylicenses.txt` | `/admin/3rdpartylicenses.txt` |

A link is shown only when that app's build is in the binary (`spa.App(name)` is ok); a development
binary without builds says the apps are not built into it. Both apps bundle the same packages today, so
in the admin-host layout each host shows a complete list for what it serves.

`frontend/scripts/check.sh` (CI's ui-check) gains one line per app after its build: fail when
`backend/internal/spa/dist/<app>/3rdpartylicenses.txt` is missing, so a configuration change that turns
`extractLicenses` off is caught.

Lucide (ISC) gets its own line in the "UI icons" section of the page, naming it and pointing to the apps'
lists for its text, because the owner asked for UI icons to be visible as such; likewise the apps'
copies of Roboto Condensed are named in the font section. These two lines are template text, the only
hand-maintained part of the page.

Rejected:

- **Copying the apps' lists into the Go binary once more** (embedding them into a Go file or the page).
  They are already in the binary, in the builds.
- **A license-checker step for npm** (`license-checker`, `license-report`). Another dev dependency for
  what Angular's builder already does, and it would list development packages that are not bundled.

### Decision 8: The page: `GET /attributions`, server-rendered, on every host

**Path.** The existing top-level routes are the sign-in flow (`/login`, `/logout`, `/password/…`,
`/signup`), the apps (`/profile/`, `/admin/`), the docs (`/docs/`), the OIDC endpoints (`/oauth2/…`,
`/.well-known/…`) and files (`/static/…`, `/theme/…`, `/avatars/…`, `/client-logos/…`). A page for people
fits the first group: a short, plain English word at the root. `/attributions` is the word the owner used
and what the link says. Its licence file lives under it: `/attributions/go-modules.txt`.

Rejected paths: **`/docs/attributions/`**: the docs site is built by Astro before the Go binary, cannot
see the manifest or the Go notices without a new build step coupling the two, and is base-host only;
**`/static/attributions.html`**: `/static/` holds files with week-long caching, not rendered pages;
**`/licenses`** or **`/legal`**: the page is mostly credits, and "legal" promises an imprint or privacy
policy it is not.

**Rendering.** A template `templates/attributions.html` on the sign-in pages' `layout.html` and
`idp.css`, through the `plain` wrapper the admin host's pages already use (`adminhost.go`), so it carries
the same headers (`Cache-Control: no-store`, `nosniff`, `Referrer-Policy: no-referrer`, the pages' CSP
without scripts) and **never reads the session cookie**, rendered with an empty view. (Review fix: the
first version used the `page` wrapper, which looks the idp session up and may clear its cookie; on the
admin host that breaks the rule "the admin host never reads the idp session cookie", and on the base host
it would put the signed-in user's name and a `/profile/` link into the header, which is a dead link on the
admin host. The page is the same for everyone, so it needs no session on either host.) It uses the
default login theme, as every page without a client does (the header shows the default's logo or the
built-in logo).
It needs a wider body than the sign-in card: a `page` block class `doc` and a few rules in `idp.css`
(wider `main`, a compact table, `<details>` for long texts). No script: long texts fold with `<details>`,
which needs none.

**Sections, in order** (a sketch, not a mock-up):

```
Attributions
  PicoIDP is licensed under the Apache License 2.0 (link). Copyright 2026 Ruben Malchow.
  The favicon and the PicoIDP logo are PicoIDP's own.

Application logos
  The marks are trademarks of their respective owners; their use here identifies the
  applications and implies no endorsement.
  Logo        Licence          Source   Credit
  (o) Forgejo  CC BY-SA 4.0 ↗  source ↗  Forgejo logo by Caesar Schinas, from codeberg.org ↗,
                                         via Simple Icons 16.39.0. Changed: drawn in a single
                                         colour on a white disc. This rendering is licensed
                                         CC BY-SA 4.0.
  (o) Jellyfin CC0 1.0 ↗       source ↗
  (o) NetBird  BSD-3-Clause    source ↗  © 2022-2026 NetBird GmbH & AUTHORS   ▸ Licence text

Font
  Roboto Condensed, Copyright 2011 Google Inc., SIL Open Font License 1.1
  (from @fontsource-variable/roboto-condensed 5.3.0).  ▸ Licence text

UI icons
  Lucide (lucide.dev), ISC licence; text in the web apps' package lists below.

Web apps
  Packages bundled into the profile app: /profile/3rdpartylicenses.txt
  Packages bundled into the admin app:   /admin/3rdpartylicenses.txt

Go modules
  Go standard library            BSD-3-Clause
  filippo.io/edwards25519 v1.2.0 BSD-3-Clause   (each linked to its Source:)
  …
  github.com/go-sql-driver/mysql v1.10.1  MPL-2.0
  Full licence texts: /attributions/go-modules.txt
```

The logo column shows each logo itself (`/static/app-logos/<name>.svg`, already allowed by the pages'
`img-src 'self'`). The credit for a CC BY-SA logo is composed from the manifest: "`title` logo by
`author`, from `upstream` (or `source`), via Simple Icons `version`" for `simple-icons` entries, then the
change made, then the ShareAlike sentence; an `attribution` field replaces the composed text.

**The change note is fixed per kind of entry, not computed per file (review fix).** The first version
said "recoloured black when the generator drew it black", but the page reads only the manifest, which
does not record the colour drawn; and Simple Icons' own files are black, so "recoloured" was backwards
anyway. CC BY asks only that the licensee "indicate if You modified the Licensed Material" (CC BY 4.0
§3(a)(1)(B)), so one honest sentence per kind is enough and needs no new field:

| Entry | Change note |
|---|---|
| `simple-icons`, not `unaltered` | "Changed: drawn in a single colour on a white disc" |
| `manual`, not `unaltered` | "Changed: redrawn as plain shapes on a white disc" |
| either, with `scale` | the above plus ", drawn smaller" |
| `unaltered` | "Shown unaltered on a white disc" |
| any other change (Stalwart: the symbol taken out of the wordmark) | written by hand in `attribution` |

For the GPL family the note is prefixed with the entry's `added` date ("Changed 2026-12-05: …"), and
followed by "This rendering is licensed <same licence>", as for ShareAlike (Decision 2).

For `MIT`, `ISC` and `BSD-*` entries the `notice` folds out under the row. CC0 and
Unlicense rows carry no credit. The same credit, "`title` logo by `author`", heads every other non-CC0 row,
followed by what its licence asks for (Decision 2's table), for example:

```
  (o) HedgeDoc   AGPL-3.0-or-later ↗  source ↗  HedgeDoc logo by <author>, via Simple Icons 16.39.0.
                                                Changed 2026-12-05: drawn in a single colour on a white
                                                disc. This rendering is licensed AGPL-3.0-or-later. The
                                                logo file is its own source; licence text:
                                                /attributions/licenses/AGPL-3.0.txt
  (o) Harbor     Own terms ↗          source ↗  Harbor logo by <author>, via Simple Icons 16.39.0, used
                                                under its owner's own terms (linked).
  (o) Open WebUI Own terms ↗          source ↗  © 2023- Open WebUI Inc. Shown unaltered on a white disc,
                                                as its terms require; used under its owner's own terms.
                                                ▸ Licence text
```

- **Custom terms** (`LicenseRef-custom`): the licence column reads "Own terms", linked to `terms`, and the
  credit says "used under its owner's own terms". The section's intro carries one sentence for all of
  them: "Logos marked 'Own terms' are used under terms their owners publish themselves; follow the link
  for them."
- **Unaltered marks** (`unaltered`): the credit says "shown unaltered on a white disc" instead of the list
  of changes, and the intro has one sentence: "Logos marked 'unaltered' are drawn exactly as published, on
  a white background, as their terms require."
- **GPL family, Apache-2.0** (the licences that ask for a copy of their text, not a link): the credit links
  the full text that the binary carries, and for the GPL family says "the logo file is its own source"
  (Decision 2).

**Licence texts the logos need.** CC licences let the credit link the licence ("include the text of, or
the URI or hyperlink to, this Public License", CC BY 4.0 §3(a)(1)(C)), and MPL-2.0 asks only that
recipients be told how to obtain a copy; the page links those. Apache-2.0 ("give any other recipients …
a copy of this License") and the GPL family ("give all recipients a copy of this License") ask for the
text itself. So the texts of exactly those licences in use are committed, verbatim from SPDX's
`license-list-data` at a fixed tag, under `backend/internal/applogos/licenses/<id>.txt`, one file per
text (the `-only` and `-or-later` ids share one text: `GPL-3.0.txt`, `AGPL-3.0.txt`), embedded, and served
as `text/plain` at `GET /attributions/licenses/<id>.txt`; any other name there is 404. For today's list
that is `Apache-2.0.txt` (about 11 KB), `GPL-3.0.txt` (about 35 KB) and `AGPL-3.0.txt` (about 34 KB). The
generator fails when an entry's licence needs a text that `licenses/` lacks; the Go test fails on a text
no entry uses.

Rejected: **linking `gnu.org` and `apache.org` instead of carrying the texts** (the licences ask for a
copy, not a pointer, and the binary should be complete offline); **folding the texts out on the page**
(about 80 KB of HTML on every visit, for texts nobody reads twice); **reusing the Apache-2.0 text inside
`go-modules.txt`** (it would couple the logo page to whichever Go module happens to be Apache-2.0).

The owner's name appears because `README.md` already states the same copyright line; the page states the
licence and links `https://www.apache.org/licenses/LICENSE-2.0` rather than embedding a copy of
`LICENSE`, which sits outside the Go module (`backend/`) and cannot be embedded. Apache-2.0 asks a
redistributor to pass on the licence; the owner distributing their own work is not bound by it.

**Both hosts.** `/attributions`, `/attributions/go-modules.txt` and `/attributions/licenses/{file}` are
added in `mountShared`, next to the other files both hosts serve, so the admin app on its own host can link it host-relatively (admin-ui
"Admin app": its only absolute link is the profile URL). "Host routing" names it in the admin host's
list. `go-modules.txt` is served as `text/plain; charset=utf-8` with `nosniff` and `Cache-Control:
no-cache`, like `/static/idp.css`.

Rejected:

- **An Angular page in each app.** The page would exist twice, need a JSON endpoint for the manifest and
  the Go list, and be reachable only when signed in; the owner asked for a public page in the existing
  server-rendered style.
- **Rendering every Go licence text on the page** (one `<details>` per module). About 190 KB of HTML on
  every visit for texts few people open; the plain-text file is the conventional form (it is what
  Angular produces too) and costs one route.
- **Caching the page.** It changes only with the binary, but every other rendered page is `no-store`;
  one exception for a rarely visited page is not worth a rule.
- **Linking the public source repository next to the idp's licence** (an open question the owner left
  to the review): rejected. Apache-2.0 does not ask for it; the binary does not otherwise hard-code where
  its source is hosted, and a fork or mirror would ship a wrong link; `README.md` already names the
  repository for anyone who has the source. The Go modules' and logos' source links stay: they are what
  their licences ask for.

### Decision 9: Where the link appears: both apps' footers; not the sign-in pages, not the docs

The admin and profile apps get a footer: a muted line at the bottom of every view holding one link,
**Attributions**, to `/attributions`, a plain `<a href>` (it leaves the app; the browser's back button
returns). One small kit component, `idp-footer` (`frontend/projects/kit/src/footer.ts`), used by both
shells: in the admin app at the end of `main`, so it sits in the content column and not under the
sidebar; in the profile app at the end of its page. Nothing else goes into the footer (no version, no
docs link): when in doubt, leave it out.

**Sign-in pages: no link.** The sign-in card is often branded for a client (theming) and is the one page
every user of every application sees; a footer there competes with the form and with the client's
branding, and nothing about signing in needs it. The page is public and reachable from both apps, which
every user can reach after signing in. If the owner wants the link there later, it is one line in
`layout.html`.

**Docs site: no link.** The docs ship no third-party code of their own; their font is the idp's and is
credited on the page.

**Amendment (owner, 2026-12-05): the footer also links the documentation and the repository.** This
supersedes "nothing else goes into the footer" above and, for the footer only, the rejection of a
source-repository link (Decision 8); the `/attributions` page itself stays as decided, without one. The
footer now holds, in this order, separated by a middle dot, in the same muted small text:

1. **Documentation** → `/docs/`, the embedded docs site. The docs are served on the base host only
   (docs-site Decision 7), so the admin app on its own host links them absolutely, on the base host taken
   from its session's `profile_url` (the same value the top bar's profile link uses); on one host the
   link stays `/docs/`. A binary without the docs build answers 503 there, as `/docs/` already does.
2. **GitHub**, with the GitHub mark → `https://github.com/rmalchow/picoidp`, `target="_blank"`, `rel="noopener
   noreferrer"`. The mark is Simple Icons' `github` path (CC0), inline in `currentColor` at 1em in the
   footer component, not on the white disc and not added to the Lucide icon set (it is not a Lucide
   icon); the page's "UI icons" section credits it.
3. **Attributions** → `/attributions`.

The sign-in pages stay without a footer. The hard-coded repository URL is the trade-off Decision 8
rejected for the page (a fork ships a wrong link); the owner accepts it for the apps' footer.

### Decision 10: The pages' font licence travels with the font

`backend/internal/web/static/roboto-condensed-OFL.txt` is embedded (`//go:embed`, next to the font) and
shown under the font section in a `<details>`. The OFL asks that the licence accompany the font
software, which the page does for every host that serves `/static/roboto-condensed.woff2`. No extra
route: a separate `/static/roboto-condensed-OFL.txt` would be a second place to keep for a 4 KB text.

### Decision 11: Tests

Owner's mode for this round: the new tests are written, but `development/dev test`, `check` and
`ui-check` run once, in the round's final combined checks. New tests: the `applogos` manifest/file test
(Decision 3); the notices parser on a small fixture; a web test that `/attributions` answers 200 without
a session on the base host and on the admin host, carries the pages' CSP, lists `jellyfin` and the
Go standard library, and that `/attributions/go-modules.txt` is `text/plain`; the profile and admin shell
specs see the footer link. Added by the owner's decisions: the `applogos` test also checks the licence
rule (no `-NC`, only known ids, `terms` exactly for `LicenseRef-custom`, `unaltered` for `-ND-`, no `scale`
with `unaltered`), the embedded-image exception (accepted for an `unaltered` manual mark with a valid PNG;
refused for `data:image/svg+xml`, for a non-`unaltered` mark, and over 48 KiB), and that every text in
`licenses/` is used and every needed one present; the web test fetches `/attributions/licenses/GPL-3.0.txt`
as `text/plain` and gets 404 for an unknown name.

### Decision 12: The picker with about 250 logos: checked, not redesigned

The client editor's logo picker (`frontend/projects/admin/src/app/client-logo.ts`) shows "None" and every
built-in logo as a grid of buttons (`grid-template-columns: repeat(auto-fill, minmax(6.5rem, 1fr))`),
filtered by a search over titles and names (`shown`, a `computed` over the generated `APP_LOGOS`, `track
l.name`). The grid has no height limit: it sits in the page, and the page scrolls. With about 250 logos
that is roughly 30 rows on a laptop-width content column, a long but ordinary page; the search sits above
the grid, and the usual way to pick is to type.

The owner asked that the picker stay usable and that nothing else in the UI change. So this change
**checks** rather than redesigns (task 1.9):

- the grid scrolls with the page and every logo is reachable;
- filtering stays immediate: a substring match over 250 short strings in a `computed` is far below a
  frame, and `track l.name` keeps the matching buttons instead of re-creating them;
- opening the picker loads the logo files: about 250 small SVGs, cached for a week (oidc "Client logo
  files"), each under 32 KiB, most under 2 KiB.

If the check finds opening the picker visibly slow, the one fix allowed without asking is invisible:
`loading="lazy"` on the cell images, so only those on screen are fetched. Anything visible (a bounded,
separately scrolling grid; paging; categories) goes back to the owner.

**Spec.** The admin-ui requirement "Client editor" already describes the picker as "a grid of 'None' and
the built-in logos by title, filtered by a search"; it says nothing about height, and a grid in the page
flow scrolls with the page. No word about scrolling is needed, so this change carries no admin-ui delta
for the picker.

Rejected: **a grid of bounded height with its own scroll bar** (keeps the search in view, but it is a
visible UI change the owner did not ask for, and nested scroll areas are awkward on touch); **virtual
scrolling** (a dependency or a lot of code for 250 items); **categories in the manifest** (a field to
maintain for every logo, for a picker whose search already finds any logo in two or three keystrokes).

### Decision 13: The owner's answers (2026-12-05)

Recorded where they changed this design, collected here:

| Question | Answer | Where it lands |
|---|---|---|
| Licence rule for logos | Broad: everything except non-commercial and unknown ids; custom terms recorded with their URL; no-derivatives marks drawn unaltered | Decision 2 |
| The copyright line on the page ("Copyright 2026 Ruben Malchow") | as proposed | Decision 8 |
| `CC-BY-4.0` | yes (and every CC BY / BY-SA version) | Decision 2 |
| OpenBao: Simple Icons' `CC-BY-SA-4.0` or upstream's `CC-BY-4.0` | implementer's call, recorded | Decision 2: Simple Icons' value |
| A link from the docs site | no | Decision 9 |
| Open WebUI and Stalwart | not skipped for licence reasons; Open WebUI unaltered (raster only if small and safe), Stalwart if a logo file exists | Decisions 3 and 5 |
| Misskey | refused (non-commercial) | Decision 2 |
| Which logos | "add as much as possible": the listed 118 Simple Icons slugs plus a sweep | Decision 5 |
| Marks that fill their box | the scale treatment for every such new mark, render-checked | Decision 4 |
| The picker with ~250 logos | must stay usable; no other UI change | Decision 12 |
| `MPL-2.0` and `Unlicense` in the known table (left to the review) | kept | Decision 2 |
| A link to the public source repository on the page (left to the review) | no | Decision 8 |

### Decision 14: Review fixes (adversarial review, 2026-12-05)

Collected here; each is explained where it lands.

| Found | Changed to | Where |
|---|---|---|
| The page went through the `page` wrapper, which reads (and may clear) the idp session cookie, also on the admin host, which never reads it; signed in, the header would show a `/profile/` link that is a 404 on the admin host | through `plain`, empty view: one page for everyone, no cookie read; platform scenario "Signed-in visitor" | Decision 8; platform delta |
| The credit's "recoloured black when drawn black" needs a fact the manifest does not hold, and is backwards (Simple Icons files are black) | one fixed change note per kind of entry; Stalwart's special change in `attribution` | Decision 8 |
| GPL-family logos: no modification date and no "same licence" statement, both of which GPL-3.0 §5 / GPL-2.0 §2 ask for | generator-written `added` date; the credit carries both | Decisions 1, 2, 8; oidc delta |
| LGPL-3.0 needs the GPL-3.0 text too | the generator requires both | Decision 2 |
| Unaltered Simple Icons marks drawn in the brand colour, failing below 1.5:1: applying the colour alters the file as published | drawn as the file renders (black), no failure rule | Decision 2; oidc delta |
| Fitting an unaltered mark into the box was argued only informally | CC BY-ND 4.0 §2(a)(4) cited | Decision 2 |
| "Custom" accepted wholesale; the Linux Foundation's general page grants no copyright licence and asks for written permission | custom terms must permit identifying use, else skip; Harbor via `cncf/artwork`'s `LICENSE.md`, Keycloak conditional, Lemmy recorded as AGPL; spec examples moved from `keycloak` to `harbor` | Decisions 2, 5; oidc and platform deltas |
| The CSP change was to "all built-in logos" without saying where; the helper is shared with uploaded logos | `appLogo` only; the reasoning about `<img>` versus direct opening made honest | Decision 3 |
| `go list` ran with the host's `GOARCH` and unset `GOFLAGS`/`GOWORK`, and included the main module | fixed environment, amd64 ∪ arm64, main module out | Decision 6 |
| Main licence file names were case-sensitive (`License`, `LICENSE.txt`, `LICENSE.md` exist); ISC's phrase matches 0BSD; an "MIT or GPL" file would pass as MIT | case-insensitive with `.txt`/`.md`; ISC needs its "provided that" clause; any GNU licence mention fails | Decision 6 |
| The header parser could be fooled by a licence line starting `Module:` | only lines after a separator | Decision 6 |
| The spec said a scaled mark would otherwise "reach" the disc's edge; geometrically it cannot (corners at 17 of 19) | "crowd" | oidc delta |

## Risks / Trade-offs

- **A hand-added logo's licence is misread.** Mitigated by the skip rule (verify from the project's own
  files, at a commit, else skip), by recording the exact source in the manifest, and by the review pass.
  Removing a logo later is deleting one entry and one mark; clients that use it keep the name, whose
  file then answers 404 (a broken image in the lists) until an administrator picks another logo, so a
  removal should come with a note in the release.
- **Phrase matching misclassifies a licence.** The phrases are the licences' own operative sentences; a
  module carrying an unusual licence fails the check rather than passing silently, which is the safe
  side. The full text is copied either way, so a wrong label does not lose the notice.
- **The generated file is large in diffs** (190 KB on first commit, then only the modules that change).
- **Title drift** from Simple Icons (Decision 1), accepted.
- **Admin-host layout shows one app's list per host.** Both lists name the same packages today; if the
  apps' dependencies diverged, each host still lists what it serves.
- **The broad licence rule is "slightly problematic" by the owner's own words.** GPL-family and custom
  marks carry duties a reader may weigh differently; the page meets the plain reading of each (Decision
  2), and every mark's licence and source are recorded, so one can be removed in a minute if an owner
  objects. Custom terms are mostly trademark policies that can change without notice; the `terms` link
  is to the live page (or a file at a commit, as for Harbor), and the risk is accepted. Terms that grant
  nothing for the artwork are skipped, not argued around (Decision 2).
- **About 170 marks added at once** make the regeneration diff large and the author/notice research long.
  The generator refuses an entry without the fields its licence requires, so a missing credit cannot ship.
- **An embedded raster logo** (Open WebUI) is blurry at large sizes and is the one exception to "plain
  shapes"; it is limited to one kind of mark and checked byte by byte (Decision 3).

## Migration Plan

None at run time: no schema, no setting. The generator's first run converts `NAMES`/`TITLES`/`SCALE`
into the manifest (the 81 existing entries keep their names, so no client's `logo` value changes) and
adds the 118 listed Simple Icons marks; the hand-added ones and the sweep's additions follow under the
skip rule.

## Open Questions

- ~~Should the docs site link the page as well?~~ Answered: no (Decision 13).
- ~~Are `MPL-2.0` and `Unlicense` in the known table acceptable?~~ Decided by the review: yes (Decision 2).
- ~~Should the page name the public source repository?~~ Decided by the review: no (Decision 8).

## Implementation notes (2026-12-05)

What the implementation did where the design left a choice or turned out differently.

**Logos: 251 in all** (81 kept byte-identical, 117 of the 118 listed, 49 from the sweep, 4 hand-added;
`apache` skipped by the verification, below). Licences: 231 `CC0-1.0`, 5 `CC-BY-SA-4.0`, 1 each `CC-BY-SA-3.0`, `CC-BY-SA-2.5`, `CC-BY-4.0`,
2 `MIT`, 1 `BSD-3-Clause`, 1 `Apache-2.0`, 2 `GPL-3.0-only`, 2 `AGPL-3.0-only`, 1 `AGPL-3.0-or-later`,
3 `LicenseRef-custom`. No `MPL-2.0` or `Unlicense` mark is in use. Licence texts: `Apache-2.0.txt`,
`GPL-3.0.txt`, `AGPL-3.0.txt` from SPDX `license-list-data` v3.29.0.

**Custom terms (Decision 2), as found:**

| Mark | Outcome | Decisive text |
|---|---|---|
| `harbor` | added, `LicenseRef-custom`, `terms` = `cncf/artwork` `LICENSE.md` at `ff2b2b5` (Simple Icons' commit) | "All artwork in this repo is made available under the Linux Foundation trademark usage guidelines" … marks "created to enable you to communicate compatibility or interoperability of software or products" |
| `keycloak` | added like Harbor, `terms` = `cncf/artwork` `LICENSE.md` at `64e9b17` | Simple Icons' file (`keycloak-misc` `logo/icon-black.svg`) is byte-identical (sha256 `68044083…`) to `cncf/artwork` `projects/keycloak/icon/black/keycloak-icon-black.svg` |
| `lemmy` | added as **`CC-BY-SA-4.0`**, author Andy Cuccaro, `terms` = Lemmy's `README.md` at `fd95b27` as evidence | README: "Logo made by Andy Cuccaro (@andycuccaro) under the CC-BY-SA 4.0 license." More specific than the repository's AGPL `LICENSE` the review expected |
| `pleroma` | added as `AGPL-3.0-only`, author "Pleroma Authors", `terms` = `COPYING` at `bd641c2` | "Unless otherwise stated this repository is copyright © 2017-2022 Pleroma Authors … distributed under The GNU Affero General Public License Version 3"; the logo is not among the listed CC exceptions; sources carry `AGPL-3.0-only` |

**Hand-added marks.** LiteLLM (`122677a`, MIT, "Copyright (c) 2023 Berri AI", `scale` 0.8), NetBird
(`c6e0765`, BSD-3-Clause, the scope sentence "applies to all parts of the repository except for the
directories management/, signal/, relay/ and combined/"), Open WebUI (`926f826`), Stalwart (`a0b3c63`)
were all added. Open WebUI: the favicon was redrawn on 2026-11-02 (`b659b53`), after the branding clause
(`60d84a3`, 2025-04-18), so the current Open WebUI License applies, not the earlier BSD-3-Clause; the
PNG (512 × 512, in the file's 500 × 500 viewBox) is kept byte for byte, the drawn file is 29 145 bytes.
Stalwart: the symbol uses one colour only (`#DB2D54`; the navy of the stylesheet is not used by any
shape), viewBox `99.5 84.7 94.4 82.1`, author "Stalwart Labs LLC" (README: "Copyright (C) 2020, Stalwart
Labs LLC", dual-licensed AGPL-3.0 and SELv2; the AGPL is taken).

**Findings to know about (reported to the owner):**

- `apache`: the ASF press kit says "Third parties and programs are not allowed to use official Apache
  project logos … without written permission". Kept by the implementation, **skipped by the
  verification** (below).
- `akaunting`: the repository moved from GPL-3.0 to the Business Source License on 2023-10-03; the
  logo page grants use "under the guidelines below", which forbid altering or recolouring. Kept as
  Simple Icons records it (`GPL-3.0-only`), drawn in its brand colour like every other mark; the
  verification confirmed this (below).
- `jekyll`: the brand repository was MIT at Simple Icons' commit and relicensed to CC BY 4.0 later; the
  data's `CC-BY-4.0` is kept.
- `openbao`: author "OpenBao a Series of LF Projects, LLC" (the brand page's company name); its artwork
  repository is CC BY 4.0, Simple Icons' `CC-BY-SA-4.0` is kept as decided.
- Authors otherwise: umami "Umami Software, Inc." (notice: its MIT `LICENSE`), authelia "Authelia" (no
  `NOTICE` at that commit), dolibarr "Dolibarr Foundation" (its README gives "CC-By-SA" without a
  version), jenkins "the Jenkins project (https://jenkins.io/); original logo by Frontside and Charles
  Lowell" (the project asks for attribution to the Jenkins project with a link), redmine "Martin Herr",
  jekyll "Coby Chapple", deluge "Calum Lind" (its `AUTHORS`), hedgedoc "the HedgeDoc developers".

**Scale (Decision 4).** The throwaway bounding-box script listed 38 new Simple Icons marks spanning
≥ 23.5 × 23.5; rendered on the disc, these 14 crowd the rim like the existing three and got `"scale":
0.8`: baserow, budibase, camunda, coolify, erpnext, glance, pocketbase, rundeck, strapi, teamcity,
teamviewer, thanos, zerotier, zigbee2mqtt; and the hand-added LiteLLM. Round or sparse marks were left.

**Deviations:**

- Go classifier: MPL-2.0 names the GNU licences in its own definition of "Secondary License"; that one
  sentence is removed before the GNU check, otherwise the MySQL driver would fail it. Any other GNU
  mention still fails.
- The notices generator works from the module root it finds through `go env GOMOD`, since `go
  generate` runs it in `internal/notices`.
- `go-modules.txt` was generated in the tools container (`docker compose … run --rm --no-deps tools`,
  dev stack not started); on this Fedora host the generator fails as designed (`/usr/lib/golang/LICENSE`
  missing). 40 modules plus the standard library; `go-sql-driver/mysql` `MPL-2.0`, `go.yaml.in/yaml/v3`
  `MIT AND Apache-2.0` with its `NOTICE`.
- The page: an `attribution` replaces the credit and the change note; the licence's duties after them
  ("This rendering is licensed …", "The logo file is its own source", the licence-text link) are still
  shown, so Stalwart's `attribution` carries only credit and change. The unaltered note reads "Shown
  unaltered on a white disc, as its terms require."; the custom one "Used under its owner's own terms."
  Logo images on the page use `loading="lazy"`.
- The picker check (task 1.9) was not run: the dev stack stays stopped this round; it is part of the
  owner's hand-check. `loading="lazy"` was not added to the picker.
- `docs/development.md` gives `go generate ./internal/notices` with an official Go distribution; there
  is no `dev` subcommand for it.

**Verification (2026-12-05).**

- **`apache` skipped.** Simple Icons' `apache` is the Apache Software Foundation's feather, the
  foundation's own logo, not the mark of an application one signs in to. Its copyright licence is
  Apache-2.0, but the ASF's trademark policy (`https://www.apache.org/foundation/marks/`) says "The VP,
  Brand Management or a member of the Brand Management Committee must approve in writing" every use of
  the ASF logos other than a hyperlink to apache.org or a project, and the press kit says third parties
  may not use them "without written permission". Decision 2's rule for terms that require written
  permission is to skip, and the sweep had already left the four `apache*` project logos out for the
  same sentence; keeping the one the owner listed would have been the single exception. It was added
  in this change, after the last release, so no client can refer to it yet. The owner can still decide
  otherwise; re-adding it is one manifest entry.
- **`akaunting` kept, in its brand colour, not marked `unaltered`.** Akaunting's logo page
  (`https://akaunting.com/logo`): "You are free to use it under the guidelines below", among them
  "Don't modify the predefined Akaunting logo colors, except for white usage". The published logo
  (`akaunting-logo.svg`) is drawn in one colour, `#6DA252`, which is Simple Icons' brand colour for it:
  the generator's rendering reproduces the predefined colour, whereas `unaltered` would draw it black,
  which the guidelines forbid. Its shape is unchanged; the white disc is ground, as for every mark.
- **Classifier.** The removal of MPL-2.0's "Secondary License" sentence before the GNU check now happens
  only in a text that is itself the MPL-2.0 ("Mozilla Public License Version 2.0"), and only once.
- **Footer layout (owner, 2026-12-05).** Both shells are a flex column of at least the window's height
  (`min-height: 100dvh`): the top bar, then the content area (admin: the sidebar grid; profile: `main`),
  which takes the free height; inside it the routed view grows (`flex: 1`) and the footer comes last.
  On a short page (an empty list) the footer sits at the window's bottom; on a long one (the audit log)
  it follows the content. Its `margin-top` (`--space-6`) is the least gap above it and no longer
  collapses with the content's last margin. Neither `fixed` nor `sticky`: it never covers content.
