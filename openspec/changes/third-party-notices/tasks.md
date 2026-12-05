Paths are under `backend/internal/` or `frontend/projects/` unless written out. "Dn" is design Decision n.

## 1. Logo manifest and generator (D1, D2, D3, D4)

- [ ] 1.1 `frontend/scripts/app-logos.mjs`: read `backend/internal/applogos/logos.json` (`simple_icons` version, `logos[]`) instead of `NAMES`/`TITLES`/`SCALE`/`VERSION`; accepted licences `CC0-1.0`, `CC-BY-SA-4.0`, `MIT`, `BSD-3-Clause` (Simple Icons data without `license` counts as `CC0-1.0`); for `simple-icons` entries write `source` (`https://github.com/simple-icons/simple-icons/blob/<version>/icons/<name>.svg`), `upstream` (the data's `source`), `license`, and `title` only when absent; never touch hand-written fields or `manual` entries; fail, naming the entry and writing nothing, on: name missing from Simple Icons, licence not accepted, `author` missing unless `CC0-1.0`, `notice` missing for `MIT`/`BSD-3-Clause`, `scale` outside `0 < scale ≤ 1`, duplicate name, the name `upload`, a `manual` entry without `marks/<name>.svg`, a mark or drawn file breaking the shape rules of D3, a drawn file over 32 KiB
- [ ] 1.2 Same script, drawing: Simple Icons marks as today (brand colour, black below 1.5:1, `scale` as the existing `transform`); manual marks as a nested `<svg width="24" height="24" viewBox="<mark's viewBox>">` holding the mark's elements, wrapped in a `<g transform=…>` when `scale` is set; remove every `*.svg` in the folder that no entry names; write `logos.json` sorted by name with two-space indentation and `app-logos.ts` from all entries (header: generated from `backend/internal/applogos/logos.json`)
- [ ] 1.3 Create `backend/internal/applogos/logos.json` from the current 81 names, the six title overrides and the three scales (`opnsense`, `pfsense`, `roundcube` at `0.8`), plus `forgejo` (author "Caesar Schinas"), `peertube` (author "Framasoft") and `openbao` (author as `https://openbao.org/docs/policies/brand/` names it, else "OpenBao"); run the script; check that the 81 existing SVGs are byte-identical to before (a diff means the drawing changed) and that the three new ones are drawn
- [ ] 1.4 `applogos/applogos.go`: embed `logos.json` as well; `Logo` struct (the manifest fields) and `Logos() []Logo`, parsed once at start (a broken manifest stops the binary); `Has`/`File` unchanged
- [ ] 1.5 `applogos/NOTICE.md`: reduce to: the logos and their sources and licences are recorded in `logos.json` and shown at `/attributions`; the trademark sentence; how to add a Simple Icons mark, how to add a hand-added mark (`marks/<name>.svg`, shape rules, `manual` entry with exact source at a commit), how to regenerate

## 2. Hand-added logos (D3, D5): skip rule applies to each

For each: verify the licence of the exact file from the project's own repository or press kit at the time of implementation; add it only when the licence is one of the four accepted and covers that file; otherwise skip it and list it with the reason in the implementation report. `source` is the file's URL at a commit. Clean the file into `marks/<name>.svg` (root `<svg viewBox>`, `<path>`/`<g>` with `d`, `fill`, `fill-rule`, `clip-rule`, `transform` only; upstream colours kept), add the `manual` entry (`name`, `title`, `origin`, `source`, `license`, `author`, `notice` verbatim from the upstream licence file), set `scale` if the mark crowds the disc, run the script.

- [ ] 2.1 LiteLLM (`litellm`): expected add, `litellm_monogram.svg`, MIT, "Copyright (c) 2023 Berri AI" (D5)
- [ ] 2.2 NetBird (`netbird`): expected add, `client/ui/frontend/src/assets/logos/netbird.svg`, BSD-3-Clause, "NetBird GmbH & AUTHORS" (D5)
- [ ] 2.3 Open WebUI: expected skip (custom licence with a branding clause; no vector mark) unless re-verification finds an accepted licence for a vector file (D5)
- [ ] 2.4 Stalwart: expected skip (AGPL-3.0 / proprietary; no logo licence found) unless a press kit with an accepted licence is found (D5)

## 3. Go licence texts (D6)

- [ ] 3.1 `backend/internal/notices/gen/main.go` (standard library only): `go list -deps` of `./cmd/idp` with `CGO_ENABLED=0 GOOS=linux` (honouring `Replace`); per module the root files matching `^(LICEN[CS]E|COPYING|NOTICE|PATENTS)([.-].*)?$` (case-insensitive, sorted), verbatim; licence identified from the main file by the phrases of D6 (`MIT`, `BSD-2-Clause`, `BSD-3-Clause`, `Apache-2.0`, `MPL-2.0`, `ISC`, several joined with ` AND `); first entry the Go standard library from `$(go env GOROOT)/LICENSE` and `PATENTS`, without version (missing file: fail naming the path and pointing to `development/dev check`); fail naming the module when no licence file or no recognised licence; `Source:` `https://pkg.go.dev/<path>@<version>`; write `backend/internal/notices/go-modules.txt` in the format of D6; `-check` compares instead of writing and fails "go-modules.txt is stale: run go generate ./internal/notices"
- [ ] 3.2 `backend/internal/notices/notices.go`: `//go:generate go run ./gen`; embed `go-modules.txt`; `Text() []byte`; `Modules() []Module` (`Path`, `Version`, `License`, `Source`) parsed once from the header lines
- [ ] 3.3 Run the generator (inside the tools container, where `GOROOT/LICENSE` exists) and commit `go-modules.txt`; confirm 40 modules plus the standard library, `github.com/go-sql-driver/mysql` as `MPL-2.0`, `go.yaml.in/yaml/v3` as `MIT AND Apache-2.0` with its `NOTICE`
- [ ] 3.4 `backend/scripts/check.sh`: `go run ./internal/notices/gen -check` after `go mod tidy -diff`, with a comment

## 4. Attributions page (D7, D8, D10)

- [ ] 4.1 `web/web.go`: embed `static/roboto-condensed-OFL.txt`; add `attributions` to the parsed pages; in `mountShared`, `GET /attributions` through `h.page` (so on both hosts, with the pages' headers and CSP) and `GET /attributions/go-modules.txt` (`text/plain; charset=utf-8`, `nosniff`, `Cache-Control: no-cache`)
- [ ] 4.2 `web/attributions.go` (new): the view: default theme as other pages without a client; logos from `applogos.Logos()` with the composed credit of D8 (author, upstream/source, "via Simple Icons <version>", the changes made: white disc, recoloured black when drawn black, scaled when `scale` is set; ShareAlike sentence for `CC-BY-SA-4.0`; `attribution` replaces the composed text; `notice` for `MIT`/`BSD-3-Clause`); the apps' list links per D7 (`/profile/…` on the base host, `/admin/…` where the admin app is served on this host, each only when `spa.App` has the build); Go modules from `notices.Modules()`
- [ ] 4.3 `web/templates/attributions.html`: sections in the order of D8 (own licence and own favicon/logo; application logos with trademark sentence; font with the OFL text in `<details>`, naming the apps' copies too; UI icons: Lucide, ISC; web apps; Go modules with the link to `/attributions/go-modules.txt`); page class `doc`; no script, no inline style
- [ ] 4.4 `web/static/idp.css`: `body.doc` rules: wider main column, compact table with the logo at about 1.5rem, `<details>` with preformatted text that wraps; both colour schemes
- [ ] 4.5 `web/web.go` package comment and the `mountShared` comment mention the page

## 5. Footer links (D9)

- [ ] 5.1 `kit/src/footer.ts` (new, exported from `kit/src/index.ts`): `<idp-footer>`, one muted small line with `<a href="/attributions">Attributions</a>`
- [ ] 5.2 `admin/src/app/app.ts`: `<idp-footer>` at the end of `main`
- [ ] 5.3 `profile/src/app/app.ts`: `<idp-footer>` at the end of the page content
- [ ] 5.4 `frontend/scripts/check.sh`: after each `ng build`, fail naming the app when `../backend/internal/spa/dist/<app>/3rdpartylicenses.txt` is missing

## 6. Docs

- [ ] 6.1 `README.md` licence section: the built-in logos come from Simple Icons and from some projects' own files, under CC0 1.0, CC BY-SA 4.0, MIT or BSD-3-Clause, each recorded in `backend/internal/applogos/logos.json`; all third-party credits are on the running idp's `/attributions`; the trademark sentence stays
- [ ] 6.2 `docs/users/applications.md`, "Built-in": drop "(CC0)"; say where sources and licences are listed (`/attributions`, the footer link in both apps)
- [ ] 6.3 `docs/development.md`: after a Go dependency change run `go generate ./internal/notices` (in the tools container) and commit `go-modules.txt`, or `dev check` fails; adding a logo: see `backend/internal/applogos/NOTICE.md`

## 7. Tests (D11): written now, run in the round's final combined checks

- [ ] 7.1 `applogos/applogos_test.go`: every served `*.svg` has a manifest entry and every entry a file; licence accepted; `author`/`notice` present where required; shape rules of D3 on every file; size limit (deferred to the round's final combined checks)
- [ ] 7.2 `notices` test: the header parser on a small fixture; the embedded file parses and starts with the Go standard library (deferred to the round's final combined checks)
- [ ] 7.3 `web` tests: `/attributions` 200 without a session on the base host and on the admin host, the pages' CSP, lists `jellyfin` and `github.com/go-sql-driver/mysql`; app-list links per host as in the "App lists per host" scenario (with test builds in `Deps.Profile`/`Deps.Admin`); `/attributions/go-modules.txt` is `text/plain`; on the admin host `/attributions` is not 404 (deferred to the round's final combined checks)
- [ ] 7.4 Shell specs of both apps: the footer link to `/attributions` is present (deferred to the round's final combined checks)
- [ ] 7.5 `development/dev test`, `check`, `ui-check` (deferred to the round's final combined checks)

## 8. Validation and hand-check

- [ ] 8.1 `npx openspec validate third-party-notices --strict` passes
- [ ] 8.2 Owner's browser hand-check: the footer link in both apps (one host and, if available, admin host); `/attributions` readable in light and dark scheme; the new logos (Forgejo, PeerTube, OpenBao and any hand-added) in the client editor's picker and on the page; the licence texts fold out; `/attributions/go-modules.txt` opens
