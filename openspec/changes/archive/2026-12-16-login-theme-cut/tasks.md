## 1. Migration

- [x] 1.1 `backend/migrations/sqlite/00018_theme_cut.sql`, `postgres/00018_theme_cut.sql`, `mysql/00018_theme_cut.sql`: rewrite `theme_locked`, drop the seven columns, delete zero rows (design.md Decision 3)

## 2. Model, API and configuration

- [x] 2.1 `backend/internal/directory/theme.go`: fields, ThemePatch, ThemeFields, looks, normalisers
- [x] 2.2 `backend/internal/directory/settings.go`: settingsCols, UpdateTheme field list
- [x] 2.3 `backend/internal/directory/configured.go`: ConfiguredFields, apply, themeConfigured
- [x] 2.4 `backend/internal/config/settings.go`: settingFields, kFont, set(), the theme-field list message
- [x] 2.5 `backend/internal/web/admin_theme.go`: themeValues, valuesOf, patch input
- [x] 2.6 `backend/scripts/seed/plan.go` (and its test): the seed's theme

## 3. Sign-in pages

- [x] 3.1 `backend/internal/web/theme.go`: pageTheme, builtinTheme, merge, css, page, brandOut; drop bar and plate, corners, shadow and font classes
- [x] 3.2 `backend/internal/web/templates/layout.html`: header without plate attribute, body classes without corners and shadow
- [x] 3.3 `backend/internal/web/templates/login.html`, `resume.html`: heading row and message removed
- [x] 3.4 `backend/internal/web/static/idp.css`: top bar rules become the accent fill; corners, shadow, plate and font rules removed
- [x] 3.5 `backend/internal/i18n/keys.go` and `i18n/*/server.json`: drop `login.heading`; regenerate with `frontend/scripts/i18n.mjs`

## 4. Apps

- [x] 4.1 `frontend/projects/kit/src/top-bar.ts`, `brand-mark.ts`: accent fill, no style or plate
- [x] 4.2 `frontend/projects/admin`: theme editor, preview, API types, login-theme mirror, specs
- [x] 4.3 `i18n/*/app/admin.json`: remove the editor labels of the removed fields; regenerate

## 5. Docs

- [x] 5.1 `docs/users/theming.md`, `docs/admin/*.md` that name removed fields; `CHANGELOG.md` entry under unreleased (the operator removes the old settings keys before upgrading)

## 6. Specs and archive

- [x] 6.1 `npx openspec validate --all --strict`
- [x] 6.2 Sync the MODIFIED and REMOVED/ADDED requirements into `openspec/specs/{theming,admin-ui,admin-api,platform,authentication}/spec.md` in place
- [x] 6.3 Move the change to `openspec/changes/archive/2026-12-16-login-theme-cut`

## 7. Verification (owner runs the suites once at the end)

- [ ] 7.1 `development/dev test`, `development/dev check`, `development/dev ui-check`; golden files regenerated with `go test ./internal/web -update` where the markup changed
