## 1. Storage

- [ ] 1.1 Migrations `backend/migrations/{sqlite,postgres,mysql}/00022_theme_locked.sql`: `theme_locked` on `settings`, `TEXT NOT NULL DEFAULT ''` (MariaDB `VARCHAR(80)`, `IF NOT EXISTS`), with a header comment naming this design's Decision 1 and the negative meaning; Down drops it
- [ ] 1.2 `directory/theme.go`: `Theme.Locked` (`column:theme_locked`, the default's only, canonical order), `ThemeFields` (canonical order), `OverridableTheme()` / locked helpers (complement both ways); `ThemePatch` gains `Overridable *[]string`
- [ ] 1.3 `directory/settings.go`: `theme_locked` in `settingsCols`

## 2. Directory and rendering

- [ ] 2.1 `UpdateTheme`: validate and canonicalise `Overridable` (default only, unknown name → `InvalidError` on `overridable`); store as `theme_locked`; audit `overridable` as old and new positive lists (Decision 6)
- [ ] 2.2 `UpdateTheme` on a client: read the default's row as `UpdatePolicy` does (no lock; configured `theme_overridable` laid over); a non-empty value differing from the current one on a locked field → `LockedError`; `""` accepted
- [ ] 2.3 `SetThemeImage` on a client: setting a locked image → `LockedError` (checked before the image is read: expose a lock check the handler calls before reading the body, Decision 3 order); removal accepted
- [ ] 2.4 `directory/configured.go`: `apply` copies `Theme.Locked` when `theme_overridable` is configured; `themeConfigured` refuses another `overridable` with `ConfiguredError{Field: "overridable"}` and drops an equal one; `ConfiguredFields` gains `theme_overridable`
- [ ] 2.5 `web/theme.go` `merge`: take a client field only when not in `def.Theme.Locked` (texts, accent, logo, background)
- [ ] 2.6 Tests: directory (locked refused / emptied accepted / kept-and-ignored / unlocked returns / default with only locks kept), merge with a locked accent and logo, audit detail of `overridable`

## 3. Admin API

- [ ] 3.1 `web/admin_theme.go`: default answer `overridable`; client answer `locked` and `default` (Decision 2), one read through `SettingsPair`; `configured` reports `theme_overridable`'s source under `overridable`
- [ ] 3.2 `patchTheme`: `overridable` (`null` → 400, on a client → 400)
- [ ] 3.3 `putThemeImage`: order permission, configured, locked, type, size, decode; `deleteThemeImage` unchanged
- [ ] 3.4 Tests in `web/admin_theme_test.go` and `web/configured_test.go` for every new admin-api scenario (carol reading crm's theme without `read` on the root folder included)

## 4. Settings provisioning

- [ ] 4.1 `config/settings.go`: field `theme_overridable` (kind like `kOverridable`, theming names), default only; `IDP_SETTING_THEME_OVERRIDABLE` comma-separated; stored as the complement in `Theme.Locked`
- [ ] 4.2 Messages: a theming name in `overridable` → "… is a theming field; list it in theme_overridable"; a policy name in `theme_overridable` → "… is a policy field; list it in overridable"; `theme_overridable` under a client refused
- [ ] 4.3 `checkClientLocks`: also client theming fields against a configured `theme_overridable`
- [ ] 4.4 Tests in `config/settings_test.go` for the new platform scenarios

## 5. Admin app

- [ ] 5.1 `admin-api.ts`: `LoginTheme` gains `overridable?`, `locked?`, `default?`; `patchTheme` body may carry `overridable`
- [ ] 5.2 `login-theme.ts`: `applied(def, own, locked)` takes the default's value for a locked field; spec test
- [ ] 5.3 `theme-editor.ts` loading: a client loads its own answer only (`default` inside it); the default loads `/api/theme`
- [ ] 5.4 `theme-editor.ts` rows (Decision 7, 8): one grid *label | value | right column*; texts and accent as inputs with the inherited value as placeholder, `readonly` outside editing; drop the Own toggle, the Default/Built-in chips and the tag column; configured pill under the label
- [ ] 5.5 Client right column: reset (↺, accessible name "Use the default …") on an own value while editing; lock icon on a locked field (disabled input); kept line with Clear while editing (staged), configured pill instead of Clear for a configured value
- [ ] 5.6 Accent: inherited swatch muted in a dashed outline, the default's hex as placeholder; picking makes it own
- [ ] 5.7 Default right column: header row "Clients may override" (+ configured pill), one toggle per field, `readonly` outside editing; the section's Edit offered unless texts, images and `overridable` are all configured
- [ ] 5.8 Images (Decision 5): box spans the value column, Upload/Remove inside it only while editing; picked file checked for type and size, staged with an object URL (thumbnail and preview), revoked on cancel and on leaving; no remove confirmation; drop the "saves it at once" hint
- [ ] 5.9 Save sequence: staged image writes first (logo, background), then the `PATCH`; stop at the first refusal, keep the rest in the draft, update `loaded` after each success, one notice naming what was saved
- [ ] 5.10 `theme-preview.ts`: draws staged images and the locked merge
- [ ] 5.11 Spec tests (`theme-editor.spec.ts`): placeholder rows, reset sends `""`, locked row, override column body, upload only on save, cancel sends nothing, image refusal keeps the typed heading

## 6. Docs

- [ ] 6.1 `docs/users/theming.md` "Editing a theme": empty fields follow the default (placeholder), reset button, lock, "Clients may override", images under Edit/Save; "Default theme and client themes": locks and kept values
- [ ] 6.2 `docs/users/admin-app.md`: the Settings › Theming override column and the client Theming tab in the Settings bullet
- [ ] 6.3 `docs/admin/preconfigured-settings.md`: `theme_overridable` in the example and the keys table, the refusals list, "kept but ignored" covering theme fields, the variable's "cannot fix none" sentence
- [ ] 6.4 `docs/admin/configuration.md`: row for `IDP_SETTING_THEME_OVERRIDABLE`

## 7. Checks

- [ ] 7.1 `development/dev test`, `check`, `ui-check` (all three dialects for the migration); `npx openspec validate theming-follow-default --strict`
- [ ] 7.2 By the owner, in the browser: crm's Theming tab in view and edit mode (nothing shifts; placeholders muted, reset ↺, accent swatch dashed when following); Settings › Theming with the override column aligned over all six rows, images included; lock the logo and check crm's tab (lock, kept line, Clear) and crm's `/login`; pick, cancel and save an image
