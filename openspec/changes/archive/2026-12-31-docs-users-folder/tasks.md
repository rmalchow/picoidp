Paths are relative to the repository root.

## 1. Content (design Decisions 1–3)

- [x] 1.1 `git mv` the twelve pages of `docs/users/` and the ten of `docs/admin/` into `docs/users/` (`admin/overview.md` as `run-overview.md`); `git rm` the empty `docs/admin/`
- [x] 1.2 Each page: remove the front matter; first line `# <title>`, the title of the old front matter (for `run-overview.md`: "Running PicoIDP")
- [x] 1.3 Each page: links to pages become file links (`permissions.md#principals`), `/docs/users/`, `/docs/admin/` and the admin overview included; links to the outside and same-page links unchanged
- [x] 1.4 `docs/users/README.md`: introduction, then the groups "Using PicoIDP" (overview first, then the pages of the user guide) and "Running PicoIDP" (`run-overview.md` first); one entry per page, the description from the old front matter

## 2. Pictures (design Decisions 5 and 6)

- [x] 2.1 `docs/screenshots/*.webp`: four copied to `docs/users/images/`, resized to 1280 pixels wide (WebP, quality 85); the originals stay in `docs/screenshots/` for the root `README.md`; the two sign-in page screenshots are not used in the pages (design Decision 6)
- [x] 2.2 The thirteen SVG drawings of `docs/users/` and `docs/admin/` → WebP (`magick`, then `cwebp`) in `docs/users/images/`, named `<page>-<what>.webp` with the new page names (`run-overview-deployment.webp`, `keys-and-secrets-rotation.webp`); the SVG sources to `docs/site/drawings/` with a README there; `git rm` the SVG files from `docs/users/` and `docs/admin/`
- [x] 2.3 Replace every `./*.svg` reference with the picture's file in `images/`, with a description of what it shows
- [x] 2.4 Place the four screenshots as in design Decision 6, each with a description
- [x] 2.5 `docs/site/shots.json`: one entry for every picture in `docs/users/images/`, with `file`, `shows`, `taken` (screenshots: 2026-12-04) or `drawn: true`, and `width`

## 3. The site (design Decisions 7 and 8)

- [x] 3.1 `docs/site/src/content.config.ts`: one collection `users` on `../users`, glob `*.md`, the id the file name without `.md`, checked against `^[a-z0-9][a-z0-9-]*$`; no schema
- [x] 3.2 `docs/site/check.mjs`: `menuOf(readme)`, `readSources`, `checkSources` (names, first line, HTML, pictures, menu, shots), `checkPage` and `finishPage` (link addresses, alignment classes, pictures in a link, the class of a drawing), `finish` (every link and heading of the built pages, the size); the functions are the ones picogit's checker has, adapted to front-matter-free pages and to `drawn`
- [x] 3.3 `docs/site/astro.config.mjs`: `base: '/docs'`, output to `backend/internal/docs/dist/site`, the `astro:build:done` hook calling `finish` and removing the output on mistakes; the rest of the config as today
- [x] 3.4 `docs/site/src/layouts/Page.astro`: top bar (brand mark, "PicoIDP", "Documentation", "Open PicoIDP" to `/`); the menu beside the text, and below 48 rem a disclosure "All pages" above it; the current entry `aria-current="page"`; no script, no inline style
- [x] 3.5 `docs/site/src/layouts/Menu.astro` and `src/pages/index.astro` (README, its text and the menu), `src/pages/[page].astro` (title from the first heading); `src/sections.ts` and the old collection pages removed; `404.astro` kept, with the link to `/docs/`
- [x] 3.6 `docs/site/src/styles/docs.css`: a class for drawings (`.picture.drawing`) that turns them over in dark mode, in place of the rule for `img[src*=".svg"]`; the layout of the top bar and of the narrow menu
- [x] 3.7 `docs/site/test/check.test.mjs` with `node --test`: the menu (groups, entries, order), a missing picture, an unused picture, a picture not in `shots.json`, a page not in the menu, a page with front matter, the alignment rewrite, the drawing class; `npm test` in the package file. A missing heading and a missing page are checked by the build (`finish`), run on a fixture with a broken link
- [x] 3.8 The build with zero pages and with the real pages: no `<script`, `<style` or ` style=` in the output; the size under 3 MB

## 4. Documentation and specs

- [x] 4.1 `docs/development.md`, the section "The documentation site": the content contract (flat, no front matter, `README.md` menu, links to files, `images/`, `shots.json`), the checks, the drawing sources
- [x] 4.2 `README.md`: the sources are `docs/users/`; the link `/docs/admin/` becomes `/docs/run-overview/`
- [x] 4.3 `frontend/scripts/check.sh`: unchanged. Its inline-style guard applies to the new pages as it did to the old ones, and its comment still names the decision it enforces

## 5. Verify

- [x] 5.1 `npm test` and `npm run build` in `docs/site/`; the built site is in `backend/internal/docs/dist/site`
- [x] 5.2 `go test -count=1 ./internal/docs/ ./internal/web/` in `backend/`
- [x] 5.3 `npx openspec validate docs-users-folder --strict`
- [x] 5.4 In a headless browser: the start page, a page with a screenshot, the narrow menu, a page with a drawing. Every link is checked by the build; dark mode of a drawing is not seen by eye (the rule is read, not rendered in dark mode)
- [x] 5.5 Archive: move the change to `openspec/changes/archive/2026-12-31-docs-users-folder/` and sync its delta into `openspec/specs/platform/spec.md`
