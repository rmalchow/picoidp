## Why

PicoIDP draws every page in **Roboto Condensed**, but the sign-in pages carry only its *latin slice*:
`backend/internal/web/static/roboto-condensed.woff2`, one 51 KB file whose `unicode-range` stops at
U+00FF plus a few punctuation marks. A *slice* (fontsource's word, Google Fonts calls it a subset) is
one woff2 file holding only some characters of a font; a `@font-face` rule names the characters with
`unicode-range`, and the browser fetches the file only when the page shows one of them. Any character
outside the latin slice falls back to a system font, mid-word: the user `Łukasz Dvořák` gets an
`Ł` and an `ř` in DejaVu or Arial between Roboto letters, a Cyrillic or Greek name is all system font
(designer review `findings/persona-designer.html`, D-14). The apps carry all seven Roboto slices but
nothing for Hebrew or Chinese, which then render in whatever the system has.

The owner's decisions:

- Support Simplified and Traditional Chinese and Hebrew, besides Latin, Cyrillic, Greek and
  Vietnamese, with **Noto Sans** (Latin, Cyrillic, Greek, Vietnamese), **Noto Sans Hebrew**,
  **Noto Sans SC** and **Noto Sans TC**, from the `@fontsource-variable/*` packages (one variable
  font per slice, weights 100–900, woff2).
- A theme may choose its font: **Roboto Condensed** stays the built-in default, **Noto Sans** is the
  alternative. Whatever is chosen, Hebrew and Chinese characters are drawn in the Noto fonts.
- No serif font, no Japanese or Korean font (sizes below).

## What Changes

- **New theme field `font`**: `roboto-condensed` or `noto-sans`, empty meaning "inherit", exactly
  like the accent: merged client-over-default, lockable through "Clients may override", configurable
  as `default.font` / `clients.<id>.font` / `IDP_SETTING_FONT`, audited in `theme.update`. One new
  column `settings.font` (migration `00002_theme_font`, all three dialects).
- **One served copy of the fonts.** The idp serves `GET /static/fonts/fonts.css` and the font files
  it names, embedded in the binary from `backend/internal/web/static/fonts/`. The sign-in pages, the
  profile and admin apps and the documentation site all link that one stylesheet; the apps no longer
  bundle `@fontsource-variable/roboto-condensed` (Angular copied its seven files into each app's
  `dist/<app>/media`). The directory is written by `frontend/scripts/fonts.mjs` from the
  fontsource packages and committed; `frontend/scripts/check.sh` fails when it differs from a fresh
  generation.
- **The font stack**, defined once in `fonts.css`:
  `var(--font, 'Roboto Condensed'), 'Noto Sans Hebrew', 'Noto Sans SC', 'Noto Sans TC', system-ui, sans-serif`.
  The theme stylesheet `/theme/{key}.css` sets `--font: 'Noto Sans'` when the merged font is
  `noto-sans`; the apps already link `/theme/default.css`, so they follow the default theme's font.
- **Roboto Condensed in full on the sign-in pages** (D-14): all seven upright slices (latin,
  latin-ext, cyrillic, cyrillic-ext, greek, greek-ext, vietnamese) instead of the latin one.
- **Caching**: font files carry a content hash in their name and are cacheable for a year as
  immutable; `fonts.css` is revalidated (ETag) and sent gzip-compressed when the browser accepts it
  (195 KB → 66 KB, almost all of it the Chinese slices' `unicode-range` lists).
- **Admin**: the Theming sections get a "Font" row (a choice of the two, each option drawn in its
  font) and the preview draws its page in the chosen font.
- **Attributions**: Noto Sans, Noto Sans Hebrew, Noto Sans SC and Noto Sans TC with their OFL texts,
  beside Roboto Condensed's.
- Binary: about **+8.8 MiB** of woff2 (37.6 MiB → about 46 MiB); git: the same 8.8 MiB once.

## Capabilities

### Modified Capabilities

- `theming`: "Themes" (the field), "Themed pages" (the font applies), "Theme changes audited"
  (seven fields); new "Fonts" (the served stylesheet and files, coverage, caching).
- `admin-api`: "Theme administration" (`font` read and patched).
- `admin-ui`: "Theme editing" (the Font row, seven toggles), "Theme preview" (drawn in the font).

`platform` "Settings configuration" and "Attributions page" are general enough already ("any theme
field", "the fonts … each with its licence text").

## Dependencies

The `theming` "Themed pages" and `admin-ui` "Theme preview" deltas are written over the text of the
change `one-top-bar`, which must be archived first.

## Impact

- Backend: `directory/theme.go`, `config/settings.go`, `web/theme.go`, `web/admin_theme.go`,
  `web/web.go`, `web/attributions.go`, `templates/layout.html`, `templates/attributions.html`,
  `static/idp.css`, `static/fonts/` (new, generated), `migrations/*/00002_theme_font.sql`.
- Frontend: `package.json` (four new font packages, all five as devDependencies), `angular.json`,
  both `index.html`, kit `_tokens.scss` / `_base.scss`, admin `login-theme.ts`, `theme-editor.ts`,
  `theme-preview.ts`; `scripts/fonts.mjs` (new), `scripts/check.sh`.
- Docs site: `docs.css`, `Page.astro`. Docs: `docs/admin/configuration.md`, `docs/users/theming.md`.
