## 1. Index

- [x] 1.1 `docs/site/astro.config.mjs`: index the built pages with Pagefind's Node API in `astro:build:done`, after the checks; exclude `404.html`
- [x] 1.2 `docs/site/src/layouts/Page.astro`: `data-pagefind-body` on `<main>`; the search box in the top bar, hidden in the HTML; the script in a `<script>` tag
- [x] 1.3 `docs/site/src/search.ts` (or the layout's script): load `pagefind/pagefind.js` from the base URL; show the box; list results with DOM calls
- [x] 1.4 `docs/site/src/styles/docs.css`: the box and the result list, classes only, no inline style

## 2. Policy

- [x] 2.1 `backend/internal/docs/docs.go`: the new `CSP`
- [x] 2.2 `backend/internal/docs/docs_test.go`: the overview's policy; a test that `pagefind/` files are served

## 3. Verification

- [x] 3.1 `npx openspec validate docs-search --strict`
- [x] 3.2 `npm test` and `astro build` in `docs/site`; the index covers pages and not `404.html`
- [x] 3.3 `go test ./...` in `backend/`
- [x] 3.4 Browser (headless Chromium over DevTools), against a running binary with the built site: the box appears, typing lists pages, Escape clears it, no console errors and no policy violations

## 4. Land

- [x] 4.1 Sync the delta into `openspec/specs/platform/spec.md` and archive the change

## 5. Also in this change (docs, not in the spec)

- [x] 5.1 Roboto Condensed bundled for the docs, light and dark, from the site's own origin (`src/fonts`, `src/styles/fonts.css`); the idp's /static/fonts link is gone from the docs layout
- [x] 5.2 Docs logo in the primary colour; dark primary `#5e93c9` and dark hover `#8eb3d9`, the apps' derivation (no kit CSS in the docs)
- [x] 5.3 `docs/public/for-agents.md`: a compact page of endpoints, clients, settings and commands, with a menu entry
- [x] 5.4 `frontend/scripts/check.sh`: the docs' inline-code check allows a `<script src>` file, still forbids inline scripts and every style
