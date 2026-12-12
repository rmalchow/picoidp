## Why

The image was meant to be small, and the README said "about 11 MB to download". Since `theme-fonts` (2026-12-06) it
has been 21 MB: 8.7 MB of it are Noto Sans SC and TC, the Chinese fonts, as about 200 slices that do not compress
further. A browser fetches only the slices a page shows, so readers never paid for them; deployers did, on every pull.
They also stand in the way of the planned languages work (docs/proposals/roadmap): the stack draws Japanese text in
Noto Sans SC, that is in Chinese glyph forms, which is acceptable for a stray theme heading, not for a Japanese UI.

Every desktop and phone ships good fonts for Chinese, Japanese and Korean, drawn in each language's own forms, so the
fonts are dropped instead of kept with per-language rules. Building two images, with and without them, was weighed
and rejected: two tags in every doc and twice the CI for a choice few deployers would want to make.

## What Changes

- `fonts.css` and `/static/fonts/` no longer carry Noto Sans SC and TC; the stack becomes
  `var(--font,'Roboto Condensed'),'Noto Sans Hebrew',system-ui,sans-serif`. Chinese, like Japanese and Korean already,
  is drawn in the system's fonts.
- `frontend/scripts/fonts.mjs` drops the two packages and the Hangul cut that only they needed; the
  `@fontsource-variable/noto-sans-sc` and `-tc` dependencies go.
- `fonts.css` shrinks from 195 KB to 4 KB, the fonts directory from 9.4 MB to 0.6 MB, the image to about 12 MB.
- `/attributions` no longer lists the two fonts.

## Impact

`frontend/scripts/fonts.mjs`, `frontend/package.json` and lock, `backend/internal/web/static/fonts/` (regenerated),
`backend/internal/web/{fonts.go,fonts_test.go,attributions_test.go}`, `frontend/projects/admin/src/app/login-theme{,.spec}.ts`,
`docs/users/theming.md`, `README.md`, `CHANGELOG.md`; spec `theming` (Fonts).
