## 1. Fonts

- [x] 1.1 `fonts.mjs`: drop Noto Sans SC and TC and the Hangul cut; the stack without them
- [x] 1.2 Remove `@fontsource-variable/noto-sans-sc` and `-tc` from `frontend/package.json` and the lock
- [x] 1.3 Regenerate `backend/internal/web/static/fonts/` (`npm run fonts`)
- [x] 1.4 `fonts.go` comment; `fonts_test.go` (stack, families, no CJK family); `attributions_test.go`
- [x] 1.5 Admin app `fontStack` and its spec

## 2. Docs and release

- [x] 2.1 `docs/users/theming.md` (Languages)
- [x] 2.2 `README.md` image size, measured (12.3 MB compressed, amd64); `CHANGELOG.md` Unreleased
- [x] 2.3 `development/dev test`, `check`, `ui-check`
