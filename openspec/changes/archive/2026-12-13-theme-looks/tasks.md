## 1. Store and configuration

- [x] 1.1 Migrations `00015_theme_looks.sql` (sqlite, postgres, mysql): `background_preset`, `corners`, `shadow`
- [x] 1.2 `directory/theme.go`: the three fields, `ThemePatch`, `ThemeFields` (`corners shadow` after `font`), value lists and validation
- [x] 1.3 `directory/settings.go`: columns; `UpdateTheme` writes them, a preset removes the image; `SetThemeImage` with an image clears the preset; locks (`background_preset` under `background`)
- [x] 1.4 `directory/configured.go`, `config/settings.go`: the three as configurable fields; a configured background image refuses a preset and the reverse

## 2. Pages

- [x] 2.1 `web/theme.go`: merge (the background as one unit, unknown values to the built-in ones), body classes
- [x] 2.2 `layout.html`: the classes on `<body>`; `idp.css`: the seven presets, corners and shadow levels, built-in `aurora`
- [x] 2.3 `web/admin_theme.go`: read and patch the three; `PUT`/`DELETE` background refused when the preset is configured

## 3. Admin app

- [x] 3.1 `admin-api.ts`, `login-theme.ts`: the fields, built-in values, `applied` with the background unit
- [x] 3.2 `theme-preview.ts`: presets, corners, shadow
- [x] 3.3 `theme-editor.ts`: Background row with preset tiles and upload, Corners and Shadow rows
- [x] 3.4 `i18n/*/admin.json`: labels in all seven languages

## 4. Docs and checks

- [x] 4.1 `docs/users/theming.md`, `docs/admin/configuration.md`, `CHANGELOG.md` (unreleased)
- [x] 4.2 Tests: directory (validation, preset/image exclusivity, audit), admin API, page classes, golden pages, admin specs
- [x] 4.3 `development/dev test`, `check`, `ui-check` pass
