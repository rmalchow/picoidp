## 1. Store and configuration

- [x] 1.1 Migrations `00017_topbar_style.sql` (sqlite, postgres, mysql): `topbar`, `logo_plate` on `settings`, `''` default
- [x] 1.2 `directory/theme.go`: the two fields, `ThemePatch`, `ThemeFields`, `BuiltinLooks` (`follow`, `none`), `lookValues`, validation with the field name in the refusal
- [x] 1.3 `directory/settings.go`: columns, `settingsCols`, `UpdateTheme` writes them, the merge reads them
- [x] 1.4 `directory/configured.go`, `config/settings.go`: `IDP_SETTING_TOPBAR`, `IDP_SETTING_LOGO_PLATE` as configurable fields, in the lock set

## 2. Pages and apps

- [x] 2.1 `web/theme.go`: merge the two fields (unknown values to the built-in); `brandOut` carries `topbar`, `logo_plate`; the page's `BarStyle` and `Plate`
- [x] 2.2 `layout.html`: `header.top` gets `bar-{style}` and `data-plate`; `idp.css`: the bar's tokens, the menus' page tokens, the plate rule; the built-in `follow` unchanged
- [x] 2.3 `kit/src/top-bar.ts`, `brand-mark.ts`: the same classes and plate rule; `ThemeBrand` gains the two fields
- [x] 2.4 `web/admin_theme.go`: read and patch the two fields, with their refusals

## 3. Admin app

- [x] 3.1 `admin-api.ts`, `login-theme.ts`: the fields, built-in values, `applied`
- [x] 3.2 `theme-preview.ts`: a bar per style, the logo on the plate rule
- [x] 3.3 `theme-editor.ts`: "Top bar" (three radios) and "Logo plate" (two) rows after Shadow, in the dirty check and Save
- [x] 3.4 `i18n/*/admin.json` (en, de, es, fr, ja, ko, zh-Hans): labels and help texts; German in native wording

## 4. Docs and checks

- [x] 4.1 `docs/users/theming.md`, `docs/admin/configuration.md`, `CHANGELOG.md` (unreleased): the visible change for the dark scheme
- [x] 4.2 Tests: directory validation and inheritance, admin API, page classes, golden pages, admin specs, audit
- [x] 4.3 `development/dev test`, `check`, `ui-check` pass
