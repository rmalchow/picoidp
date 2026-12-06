## 1. Fonts

- [x] 1.1 `frontend/package.json`: `@fontsource-variable/noto-sans`, `-noto-sans-hebrew`, `-noto-sans-sc`, `-noto-sans-tc` added, all five font packages pinned as devDependencies; `npm run fonts`
- [x] 1.2 `frontend/scripts/fonts.mjs`: kept slices (design Decision 4 table), Hangul removed from SC/TC ranges, hashed names, licences, `fonts.css` with the `:root` stack; output committed in `backend/internal/web/static/fonts/`
- [x] 1.3 `frontend/scripts/check.sh`: regenerate into a temporary directory and fail on a difference
- [x] 1.4 `web.go`: embed `static/fonts`, serve `/static/fonts/{file}` (immutable, 404 otherwise) and `fonts.css` (ETag, no-cache, gzip when accepted); the old `/static/roboto-condensed.woff2` route and files removed
- [x] 1.5 `layout.html` links `fonts.css` and preloads the merged font's latin slice; `idp.css` drops its `@font-face` and `--font-sans`, draws in `var(--font-sans, …)`
- [x] 1.6 Apps: `angular.json` drops the fontsource style; both `index.html` link `../static/fonts/fonts.css`; kit `_tokens.scss` drops `--font-sans`, `_base.scss` uses the fallback form; docs site `docs.css` and `Page.astro` likewise

## 2. Theme field

- [x] 2.1 Migrations `00002_theme_font.sql` (sqlite, postgres, mysql)
- [x] 2.2 `directory/theme.go`: `Theme.Font`, `ThemePatch.Font`, `ThemeFields` with `font` after `accent`, validation; audit diff names it
- [x] 2.3 `config/settings.go`: `font` as a theme field (file and `IDP_SETTING_FONT`)
- [x] 2.4 `web/theme.go`: merge and lock, `--font` in the stylesheet, stylesheet linked for a font-only theme; `admin_theme.go`: read and patch `font`
- [x] 2.5 Admin: `login-theme.ts` (built-in, applied), `theme-editor.ts` Font row, `theme-preview.ts` draws in the font

## 3. Attributions and docs

- [x] 3.1 `/attributions` lists the five fonts with their OFL texts
- [x] 3.2 `docs/admin/configuration.md` (`IDP_SETTING_FONT`), `docs/users/theming.md`, `docs/brand/README.md` if it names the font files

## 4. Tests and checks

- [x] 4.1 Go: font validation and patch (`directory`, `admin_theme_test.go`), configured font, theme stylesheet with `--font`, font routes (cache headers, gzip, 404), golden pages regenerated
- [x] 4.2 Admin specs: editor sends `font`, preview font
- [x] 4.3 `development/dev test`, `check`, `ui-check` pass; release binary (`-s -w`) 35.2 MiB with the fonts (static/fonts 9.5 MiB)
