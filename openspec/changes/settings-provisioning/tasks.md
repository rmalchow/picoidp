Paths are under `backend/` or `frontend/projects/admin/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Reading the configuration (design Decisions 1–5)

- [ ] 1.1 `go.mod`: `go.yaml.in/yaml/v3` as a direct requirement (already in `go.sum` at v3.0.6; `go mod tidy` adds no module)
- [ ] 1.2 `internal/directory/theme.go`: export `NormalizeThemeText(field, v string) (string, error)` and `NormalizeAccent(v string) (string, error)` wrapping the unexported validators; `ThemePatch.normalize` unchanged in behaviour
- [ ] 1.3 `internal/directory/configured.go`: `Configured`, `ConfiguredScope` (values as a `Settings`, `Logo`/`Background *ThemeImage`, `SignupFolder` path, `Source` map of API field name → `IDP_SETTINGS_FILE` | `IDP_SETTING_…`) as in design Decision 8; no behaviour yet
- [ ] 1.4 `internal/config/settings.go`: read `IDP_SETTINGS_FILE` (absent → nothing); `yaml.NewDecoder` with `KnownFields(true)`, one document (a second refused), `null` refused, `strictBool` accepting only `true`/`false`, texts only as strings; `clients` keys checked as client ids, `idp-admin` refused; `overridable` on the default only, names from the configuration's field names (`signup_folder` → `signup_folder_id`), theming names refused; folder path syntax (`/`, no empty segment, no trailing `/`); image paths absolute, read with a 2 MiB + 1 byte limit, `NormalizeLogo`/`NormalizeBackground` one after another; texts and accent through the exported validators; a client field the configured `overridable` does not allow refused; every problem appended to `config.Error` as `IDP_SETTINGS_FILE: <key path>: <message>`
- [ ] 1.5 Same file: `IDP_SETTING_<FIELD>` for the twelve default fields (design Decision 4): empty = unset, booleans exactly `true`/`false`, `OVERRIDABLE` comma-separated with trimmed items and no empty item, image paths absolute; a variable over the file, its source its own name; an unknown `IDP_SETTING_` name refused (not returned as unknown); errors as `IDP_SETTING_X: <message>`
- [ ] 1.6 `config.go`: `IDP_SETTINGS_FILE` in `known`; `Config.Settings *directory.Configured` (nil when nothing is configured); the settings errors joined with the others in one `config.Error`
- [ ] 1.7 Tests `internal/config/settings_test.go` (no database): the cases of design Decision 17, first bullet, including one message holding a bad accent and a missing `IDP_SMTP_URL`; images from `t.TempDir()` (2000×400 PNG → 512×102 PNG; 3 MiB refused; a header declaring 30000×30000 refused without decoding; a missing file named by key)

## 2. Overlay and resolution (design Decisions 6–9, 12)

- [ ] 2.1 `internal/directory/folders.go`: `FolderByPath(ctx, path string) (Folder, error)` walking from `RootID` by `parent_id` and `name_key = db.Key(segment)`, `/` the root, `ErrNotFound` at the first missing segment
- [ ] 2.2 `configured.go`: `(*Service).Configure(ctx, *Configured)`: client ids → object ids (`ClientBySlug`; not found → warning `settings: client not found` with the key, skipped); folder paths → ids (`FolderByPath`; not found → warning `settings: folder not found` with key and path, configured as the nil UUID, which names no folder); stores `def`, `byID`, `bySlug` on the `Service` once; one info line `settings configured` with the file path and the configured keys per scope (names only), nothing when nothing is configured
- [ ] 2.3 `settings.go`: `readSettings` lays the overlay over the rows read (texts, accent, image type and digest, the five policy fields, `overridable`), `found` true for a client with configured values; for a `client_id` the overlay knows and no row came back, one `SELECT id FROM clients WHERE slug = ?` to match the object id (design Decision 7); no overlay → unchanged code path
- [ ] 2.4 `settings.go`: `readThemeImage` returns a configured image from memory without a query
- [ ] 2.5 `cmd/idp/main.go`: `dir.Configure(ctx, cfg.Settings)` after `FillSearchKeys`, before `net.Listen`; an error there (a database error, not a warning) stops the start with status 1
- [ ] 2.6 Tests `internal/directory/configured_test.go` (all three databases): `FolderByPath` (root, nested, case-folded, missing); `Configure` (client by id and by slug, client not found skipped, folder not found closes sign-up while the stored default names an existing folder, a client created after `Configure` and a client recreated under the same id get nothing); every public read of design Context's table over a stored row that differs (texts, accent, image digest and bytes, each policy field, `Effective` and `Locked` under a configured `overridable`, `SignUpFor`, `/theme`'s `found` for a configured client without a row); the stored row unchanged throughout

## 3. Writes and the API (design Decisions 10, 11)

- [ ] 3.1 `internal/directory`: `ConfiguredError{Field}` ("set by configuration"); `UpdateTheme` and `UpdatePolicy` refuse a patch giving a configured field another value than the configured one (`null`/`""` included) before anything is written, after normalising; the same value is dropped from the patch; `SetThemeImage` refuses a configured image; `UpdatePolicy`'s lock check on a client lays the configured `overridable` over the default's row; `configured` checked before `locked`; `(*Service).Configured(id uuid.UUID) map[string]string` for the answers
- [ ] 3.2 `internal/web/admin.go`: `adminFail` maps `*ConfiguredError` → 409 `configured`, message "set by configuration", field
- [ ] 3.3 `admin_theme.go`: `configured` on `themeJSON` (`{}` when none); `PUT`/`DELETE` of a configured image answered 409 after the permission check and before the body is read
- [ ] 3.4 `admin_policy.go`: `configured` on `defaultPolicyJSON` and `clientPolicyJSON`; a configured folder not found served as `signup_folder_id: null` (the nil UUID never leaves the store) with no ref
- [ ] 3.5 Tests `internal/directory` (all three databases): refused writes record no event and change no column; the same value accepted with only the other fields recorded; the lock check under a configured `overridable`
- [ ] 3.6 Tests `internal/web`: `configured` in the four answers, with each source; 409 `configured` for `PATCH` theme and policy (other value, `null`, `overridable`), for `PUT` with a body reader that fails the test when read, and for `DELETE`; a configured value repeated with another field → 200 and one event; the sign-in page, `/theme/{key}.css` and `/theme/{key}/logo` serving configured values; an authorization of crm demanding a second factor under a configured `require_mfa`; `TestGoldenPages` unchanged
- [ ] 3.7 `cmd/idp/main_test.go`: a bad settings file exits 2 without opening the database; a client id not found starts and logs the warning

## 4. Admin app (design Decision 14)

- [ ] 4.1 `admin-api.ts`: `configured: Record<string, string>` on the theme and both policy types
- [ ] 4.2 `theme-editor.ts`: configured rows: value, lock icon, tag "Set by configuration (IDP_SETTING_…)" or "Set by the settings file"; no own toggle, no input, no upload or remove; `patchOf` skips configured fields; no Edit when every text and the accent are configured (images have no Edit)
- [ ] 4.3 `policy-editor.ts`: configured rows likewise; a configured `overridable` fixes every "Clients may override" toggle with the tag once at the column; a locked and configured client row shows "Locked by the default" and the kept value with the tag, without Clear; `patchOf` skips configured fields; no Edit when everything is configured; 409 `configured` shown at the field
- [ ] 4.4 Tests `theme-editor.spec.ts`, `policy-editor.spec.ts`: the cases of design Decision 17, last bullet

## 5. Docs and example (design Decision 18)

- [ ] 5.1 `deployment/settings.example.yaml`: every key, commented, the image lines commented out
- [ ] 5.2 `deployment/README.md`: rows for `IDP_SETTINGS_FILE` and `IDP_SETTING_<FIELD>` in the "Run" table; a "Preconfigured settings" bullet (authoritative, read once at start; what stops the start and what warns; the client and folder resolved once, restart to apply; stored values kept and back when a field leaves the configuration; nothing audited; a configured default policy applies to the administration at once, and the way back is a restart without it)
- [ ] 5.3 `deployment/docker-compose.example.yml`: commented mount of `./settings.yaml` at `/etc/idp/settings.yaml`, `IDP_SETTINGS_FILE`, and an `IDP_SETTING_REQUIRE_MFA` example
- [ ] 5.4 `development/docker-compose.yml`: `IDP_SETTINGS_FILE: ${IDP_SETTINGS_FILE:-}`; `development/.env.example`: the commented line `IDP_SETTINGS_FILE=/app/deployment/settings.example.yaml`; `docs/development.md`: how to try it, and that the seed then gets 409 `configured` for the fields the file fixes

## 6. Checks

- [ ] 6.1 `development/dev check` passes
- [ ] 6.2 `development/dev test` passes (store tests on all three databases)
- [ ] 6.3 `development/dev ui-check` passes (both apps built, all `*.spec.ts`)
- [ ] 6.4 `npx openspec validate settings-provisioning --strict` passes
- [ ] 6.5 Owner hand check in the browser (deferred to the owner)
