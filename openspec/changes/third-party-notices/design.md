## Context

### What "third-party notices" means here

When software is passed on in binary form, most open-source licences attach a small duty to that act.
The duties that matter for this binary, with the parts of PicoIDP they apply to:

| Licence (SPDX id) | What it asks of whoever ships a binary | Who in PicoIDP |
|---|---|---|
| `MIT`, `ISC` | include the copyright line and the permission text | most Go modules (`gorm.io/gorm`, `github.com/jackc/pgx/v5`, …), Angular, tslib, Lucide |
| `BSD-2-Clause`, `BSD-3-Clause` | reproduce copyright, conditions and disclaimer "in the documentation and/or other materials provided with the distribution" | `golang.org/x/*`, `github.com/google/uuid`, `modernc.org/*`, the Go standard library |
| `Apache-2.0` | give a copy of the licence, and pass on the `NOTICE` file if there is one | `rxjs`, `github.com/google/go-tpm`, `github.com/sethvargo/go-retry`, `go.yaml.in/yaml/v3` (MIT and Apache-2.0, with a `NOTICE`) |
| `MPL-2.0` | tell recipients of the executable where the source code of the MPL files can be had | `github.com/go-sql-driver/mysql` |
| `OFL-1.1` | the licence must accompany the font | Roboto Condensed |
| `CC-BY-SA-4.0` | credit the author, name and link the licence, link the source, say what was changed; adaptations under the same licence | the Forgejo, PeerTube and OpenBao marks this change adds |
| `CC0-1.0` | nothing | the 81 Simple Icons marks shipped today |

A **notice** in this document is the text such a licence asks to be carried (copyright line plus
licence text). An **attribution** or **credit** is the shorter line CC BY licences ask for ("Forgejo logo
by Caesar Schinas, CC BY-SA 4.0, …").

### What is in the binary, checked file by file

Every `//go:embed` in `backend/` (grepped on `413ecdc`):

| Embed | Contents | Third-party? |
|---|---|---|
| `internal/applogos/applogos.go` `*.svg` | 81 Simple Icons marks on a white disc | yes, CC0 |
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
      "notice": "BSD 3-Clause License\n\nCopyright (c) 2022-2026 NetBird GmbH & AUTHORS\n\nRedistribution and use …" }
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
| `license` | SPDX id; for Simple Icons from its data (`CC0-1.0` when the data has none) | generator | hand |
| `author` | the creator or copyright holder to credit; required unless `CC0-1.0` | hand (Simple Icons' data has no author) | hand |
| `notice` | the upstream licence text, verbatim; required for `MIT` and `BSD-3-Clause` | absent | hand |
| `attribution` | optional: a credit text the upstream asks for in a specific form, shown instead of the composed one | hand | hand |

The generator (`node frontend/scripts/app-logos.mjs`, run by hand as today) reads the manifest, fetches
the pinned Simple Icons release (`npm pack`, as today), checks and fills every `simple-icons` entry,
checks every `manual` entry, draws every SVG, removes `*.svg` files that no entry names, rewrites
`logos.json` (entries sorted by name, two-space indentation, so a regeneration diff is readable) and
`frontend/projects/admin/src/app/app-logos.ts`. It never changes a hand-written field; it rewrites only
`source`, `upstream`, `license` (and a missing `title`) of `simple-icons` entries. It writes nothing when
any check fails, naming the entry: a name missing from Simple Icons, a licence outside the accepted four
(Decision 2), a missing `author` or `notice`, a manual entry without `marks/<name>.svg`, a mark that fails
the shape rules (Decision 3), the reserved name `upload`, a duplicate name.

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
- **A sidecar file per logo** (`forgejo.json` next to `forgejo.svg`). 84 files instead of one, and the
  page needs them all anyway.
- **Metadata inside each SVG** (`<metadata>` or comments). Served to every browser that loads a logo,
  and the files are generated.
- **YAML.** The generator is Node and the reader is Go; both read JSON with their standard library.
- **Serving the picker list from the manifest over the admin API** instead of generating `app-logos.ts`.
  A new endpoint for a list that changes only when the binary does. The manifest itself cannot be
  imported into the Angular build either: it would put every `notice` text into the admin bundle.

### Decision 2: Accepted logo licences: `CC0-1.0`, `CC-BY-SA-4.0`, `MIT`, `BSD-3-Clause`

The CC0-only rule (archived change client-logos, design Decision 3) kept the duty at zero, at the price
of marks the owner wants. Simple Icons 16.39.0's own data, counted by licence: 3262 marks CC0, 29
`CC-BY-SA-4.0`, 30 `MIT`, 49 `Apache-2.0`, 19 `CC-BY-4.0`, and a tail of GPL, AGPL, NC, ND and `custom`.

- **`CC0-1.0`**: no duty. Unchanged.
- **`CC-BY-SA-4.0`**: the owner's choice. The duty is a credit, which the page gives (Decision 8). The
  "ShareAlike" part means our adaptation (the mark recoloured or not, placed on a disc) is itself under
  CC BY-SA 4.0; the page says so next to each such logo. It does not reach the rest of the binary: the
  logo is a separate work collected into it, which CC BY-SA 4.0 §1(a) leaves outside "Adapted Material"
  (an adaptation needs the work to be "translated, altered, arranged, transformed, or otherwise
  modified"; being placed beside other works in a collection is none of those).
- **`MIT`, `BSD-3-Clause`**: needed by the hand-added candidates (LiteLLM's repository is MIT, NetBird's
  client code BSD-3-Clause, Decision 5). The duty is to carry the copyright line and licence text, which
  is why a manual entry under these must have a `notice`, and the page shows it.

The generator applies the same list to both origins. Anything else fails, naming the entry and its
licence.

Rejected:

- **`CC-BY-4.0` and `Apache-2.0`**, though their duties are no heavier. No logo wanted today needs them
  (see the OpenBao note below); "might be useful" is not a reason (AGENTS.md). Adding one later is a
  one-word change to the list plus this rule in the spec.
- **GPL, AGPL, NC (non-commercial), ND (no derivatives) and `custom`.** Copyleft on a file embedded in an
  Apache-2.0 binary invites an argument nobody wants to have; NC conflicts with the Apache-2.0 freedom to
  use the binary commercially; ND forbids the white disc; `custom` means terms someone would have to read
  and keep re-reading.

**OpenBao.** Simple Icons records OpenBao's mark as `CC-BY-SA-4.0`. The upstream artwork repository,
`https://github.com/openbao/artwork` (the file Simple Icons names, `black/openbao-single-black.svg`), is
licensed `CC-BY-4.0` (its `LICENSE`, committed 2024-03-04). The generator records Simple Icons'
declaration, the stricter of the two, because Simple Icons' path is what we take; the credit satisfies
both.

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

- elements only `svg`, `title`, `circle`, `g`, `path`;
- no attribute whose name starts with `on`, no `href`/`xlink:href`, no `style` attribute, no `url(`
  anywhere: no script, no external or embedded reference, no CSS;
- at most 32 KiB per served file (the largest Simple Icons file today is under 10 KiB);
- every served `*.svg` has a manifest entry and every entry a file.

The served files keep today's headers (`image/svg+xml`, `nosniff`, a sandboxing CSP, `CORP
same-origin`; oidc "Client logo files"), so even a file that broke these rules could not run a script
in the idp's origin; the rules keep the files plain anyway.

Rejected:

- **Committing the finished disc SVG by hand.** Two drawings of the same disc (generator and human)
  drift; a rescale for one logo would mean editing coordinates by hand.
- **Sanitising arbitrary upstream SVG automatically** in the generator. A real sanitiser (CSS classes
  into attributes, clip paths, transforms flattened) is a dependency or a lot of code, for four logos.
  A person cleaning one file and a strict allow-list check is less code and more certain.

### Decision 4: The per-logo scale is a manifest field for both origins

Commit `69c2f1f` added `SCALE` to the generator: OPNsense, pfSense and Roundcube, whose marks fill their
24 × 24 box to the edge, are drawn at 0.8 so they keep clear of the disc's rim:

```svg
<path fill="#d94f00" transform="translate(12 12) scale(0.8) translate(-12 -12)" d="…"/>
```

The constant moves into the manifest as the optional `scale` of those three entries (`0.8`), and the
generator applies it the same way to a manual mark, as a `transform` on the nested `<svg>`'s wrapping
`<g>`. A manual mark that crowds the disc gets a `scale` like any other; the implementer judges this by
eye in the admin app's picker. Values outside `0 < scale ≤ 1` fail the generator.

### Decision 5: The four hand-added logos, and the skip rule

The rule for the implementer: **add a hand-added logo only when the exact file's licence is verified
from the project's own repository or press kit and is one of the four accepted (Decision 2); otherwise
skip it and list it, with the reason, in the implementation report.** The `source` is the file's URL at
a fixed commit, never a branch. A trademark does not change this: like every logo here the marks are
their owners' trademarks and are used only to identify the application (the page and `NOTICE.md` say
so).

What this proposal's author found on 2026-12-05 (GitHub API, the repositories' `LICENSE` files):

| Logo | File found | Licence of that file | Expected outcome |
|---|---|---|---|
| **LiteLLM** | `litellm/ui/litellm-dashboard/public/assets/logos/litellm_monogram.svg` in `BerriAI/litellm` (commit `122677a35444…`), one colour `#0117be`, styled by a `<style>` block | `MIT`, "Copyright (c) 2023 Berri AI": the repository's `LICENSE` puts everything outside `litellm/enterprise/` under MIT | **add**: clean to paths with `fill="#0117be"`, `notice` = the MIT text with that copyright line |
| **NetBird** | `client/ui/frontend/src/assets/logos/netbird.svg` in `netbirdio/netbird` (commit `c6e0765ad1d7…`), three paths in `#F68330` and `#F05252`, 31 × 23 | `BSD-3-Clause`, "Copyright (c) 2022-2026 NetBird GmbH & AUTHORS": the `LICENSE` covers the repository except `management/`, `signal/`, `relay/`, `combined/` (AGPL-3.0); `client/` is outside those | **add** |
| **Open WebUI** | `static/static/favicon.svg` in `open-webui/open-webui`: a PNG wrapped in SVG | the "Open WebUI License": BSD-3 terms plus a clause forbidding "altering … any 'Open WebUI' branding, including … the logo" except in small deployments or with permission; not an SPDX licence | **skip**: custom licence, the disc and recolouring would alter the logo, and there is no vector mark |
| **Stalwart** | `img/logo-red.svg` in `stalwartlabs/stalwart` | the repository is `AGPL-3.0-only` or the proprietary Stalwart Enterprise License; no press kit or logo licence found | **skip**: AGPL is outside the accepted four |

Simple Icons 16.39.0 has none of the four. The implementer verifies each finding again at the time of
implementation (licences change: Open WebUI's did, see its `LICENSE_HISTORY`) and reports what was added and what was
skipped.

For the three new Simple Icons marks, the `author` values found: **Forgejo** "Caesar Schinas" (Forgejo's
`branding/README.md`: "The logo was created by Caesar Schinas", CC BY-SA 4.0); **PeerTube** "Framasoft"
(PeerTube's `README.md`: "CC BY-SA 4.0, by Framasoft"); **OpenBao** "OpenBao" as the project (the artwork
repository names no individual; the implementer checks `https://openbao.org/docs/policies/brand/`, which
could not be read here, and uses what it names).

### Decision 6: Go licence texts: a small generator in the repository, its output committed, checked by `check.sh`

**What is generated.** `backend/internal/notices/gen/main.go`, a `main` package using only the standard
library, run as `go generate ./internal/notices` (the directive in `notices.go` is `//go:generate go run
./gen`) from `backend/`:

1. `CGO_ENABLED=0 GOOS=linux go list -deps -f '{{with .Module}}…{{end}}' ./cmd/idp`: the modules whose
   packages are actually compiled into the release binary, with path, version, directory in the module
   cache and replacement if any. This is 40 modules, not the 45 modules `go.mod` lists: test-only and
   tool-only modules are not in the binary and need no notice.
2. Per module, every file at the module root whose name matches
   `^(LICEN[CS]E|COPYING|NOTICE|PATENTS)([.-].*)?$`, case-insensitive, sorted, copied verbatim.
3. The module's licence is identified from its main licence file (`LICENSE`/`LICENCE`/`COPYING`, in that
   order) by fixed phrases: `MIT` ("Permission is hereby granted, free of charge"), `BSD-3-Clause`
   ("Redistribution and use" with "Neither the name"), `BSD-2-Clause` (the former without the latter),
   `Apache-2.0` ("Apache License" and "Version 2.0"), `MPL-2.0` ("Mozilla Public License Version 2.0"),
   `ISC` ("Permission to use, copy, modify, and/or distribute"). A file matching two (as
   `go.yaml.in/yaml/v3`'s, "MIT and Apache") gets both, joined with ` AND `. No licence file, or none of
   these, fails the run naming the module: a GPL module creeping in through a dependency update is
   caught here, before it ships.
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
into the list the page shows.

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
the checks run in, `$(go env GOROOT)/LICENSE` exists. Some distribution packages move it (Fedora's
`golang` puts it in `/usr/share/licenses/golang/`); the generator then fails with a message naming the
path and saying to run it through `development/dev check`, rather than guessing elsewhere.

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
`idp.css`, through the same `page` wrapper, so it carries the same headers (`Cache-Control: no-store`,
`nosniff`, `Referrer-Policy: no-referrer`, the pages' CSP without scripts). It uses the default login
theme, as every page without a client does (the header shows the default's logo or the built-in logo).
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
                                         via Simple Icons 16.39.0. Changed: placed on a white
                                         disc. This rendering is licensed CC BY-SA 4.0.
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
change made ("placed on a white disc", plus "recoloured black" when the generator drew it black, plus
"scaled" when `scale` is set), then the ShareAlike sentence; an `attribution` field replaces the
composed text. For `MIT` and `BSD-3-Clause` entries the `notice` folds out under the row. CC0 rows carry
no credit.

The owner's name appears because `README.md` already states the same copyright line; the page states the
licence and links `https://www.apache.org/licenses/LICENSE-2.0` rather than embedding a copy of
`LICENSE`, which sits outside the Go module (`backend/`) and cannot be embedded. Apache-2.0 asks a
redistributor to pass on the licence; the owner distributing their own work is not bound by it.

**Both hosts.** `/attributions` and `/attributions/go-modules.txt` are added in `mountShared`, next to the
other files both hosts serve, so the admin app on its own host can link it host-relatively (admin-ui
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
specs see the footer link.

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

## Migration Plan

None at run time: no schema, no setting. The generator's first run converts `NAMES`/`TITLES`/`SCALE`
into the manifest (the 81 existing entries keep their names, so no client's `logo` value changes) and
adds the three new Simple Icons marks; the hand-added ones follow under the skip rule.

## Open Questions

- Should the docs site link the page as well (e.g. from its footer)? Proposed no (Decision 9).
- Should the page name the public source repository next to the idp's licence? Proposed no: the binary
  does not otherwise hard-code where its source is hosted.
