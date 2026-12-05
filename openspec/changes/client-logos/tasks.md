Paths are under `backend/internal/` or `frontend/projects/` unless written out.

## 1. Built-in set (design Decisions 2, 3, 4)

- [ ] 1.1 `frontend/scripts/app-logos.mjs`: pinned `simple-icons@16.39.0`, fetched with `npm pack` into a temporary directory and removed afterwards; the list of names (design Decision 2) with the four title overrides; fails naming the mark when a name is missing or its data carries a licence other than `CC0-1.0`, or a name is `upload`; writes one `backend/internal/applogos/{name}.svg` per name (`viewBox="-7 -7 38 38"`, `<title>`, white circle `cx=12 cy=12 r=19`, the path in the brand colour, black below 1.5:1 against white) after removing the old SVGs, and `frontend/projects/admin/src/app/app-logos.ts` (`APP_LOGOS: readonly { name: string; title: string }[]`, sorted by title, with a generated-file header naming the script)
- [ ] 1.2 Run the script; commit the 78 SVGs and `app-logos.ts`
- [ ] 1.3 `backend/internal/applogos/NOTICE.md`: source (Simple Icons, https://simpleicons.org, npm `simple-icons` 16.39.0), CC0 1.0, the trademark note, how to regenerate; `applogos.go`: `//go:embed *.svg`, `Has(name string) bool`, `File(name) ([]byte, bool)`
- [ ] 1.4 `README.md`: the two sentences on the marks under its licence section

## 2. Schema and directory (Decisions 1, 5, 11)

- [ ] 2.1 `backend/migrations/{sqlite,postgres,mysql}/00021_client_logos.sql`, Up only (no Down section, `migrations/README.md`): `clients.logo` (`TEXT NOT NULL DEFAULT ''`; MariaDB `VARCHAR(80) NOT NULL DEFAULT ''` with `ADD COLUMN IF NOT EXISTS`) and table `client_logos` shaped as `avatars` (FK to `clients` `ON DELETE CASCADE`); in MariaDB `CREATE TABLE IF NOT EXISTS` and the FK named `client_logos_client_fk`, so a rerun after a half-applied start ends in the same schema
- [ ] 2.2 `directory/image.go`: `NormalizeClientLogo(ctx, data)` = `normalizeTheme(ctx, data, "logo", 256, 256, false)`
- [ ] 2.3 `directory/model.go`, `clients.go`: `Client.Logo`; `ClientLogo` row type (`client_logos`); `ClientPatch.Logo *string`; in `UpdateClient` the client read with a locking read on every call (`takeClient(tx.Clauses(clause.Locking{Strength: "UPDATE"}), …)` as `DeleteClient`, design Decision 1), a logo change validated (`""`, `applogos.Has`, or `"upload"`: no change when the value starts with `upload:`, else invalid naming `logo`), a change from an upload deletes the `client_logos` row, recorded in `changes["logo"]` as design Decision 11 describes; `logo` in `clientSettingsCols`
- [ ] 2.4 `clients.go`: `SetClientLogoImage(ctx, actor, id, img ThemeImage)` (the same locking read of the client first, replace the row, `logo = "upload:" + digest`, `updated_at`, `client.update` with the logo change) and `ClientLogo(ctx, id)` (the stored image only while the client's value is `upload:…`, else `ErrNotFound`)

## 3. Web (Decisions 6, 10)

- [ ] 3.1 `web/applogo.go` (new): `clientLogoURL(id, logo string) *string` (`nil`, `/static/app-logos/{name}.svg`, or `/client-logos/{id}?v=` + `version(digest)`); handlers for `GET /static/app-logos/{file}` (only `{name}.svg` of the set; headers of Decision 6) and `GET /client-logos/{id}` (avatar-style: ETag, `no-cache`, `ServeContent`, CORP `same-origin`)
- [ ] 3.2 `web/web.go` `mountShared`: both routes
- [ ] 3.3 `oidc/gate.go`: `Application.Logo string` (`json:"-"`) from the client row; `web/oidc.go` `writeApplications`: `LogoURL` from `clientLogoURL`, no `ThemeImageDigest` reads
- [ ] 3.4 `web/admin.go`: `objectsOf` adds `logo` (`""`, the name, or `"upload"`) and `logo_url` to clients; `refsOf` adds `logo_url` to readable clients; route `PUT /api/clients/{id}/logo` (target kind client, `need(write)`, then type, size with 413 naming `logo`, `NormalizeClientLogo`, `SetClientLogoImage`, answer with the object)
- [ ] 3.5 `web/admin_objects.go`: the `logo` field of a client patch passed to `ClientPatch.Logo`

## 4. Frontend (Decisions 7, 8, 10)

- [ ] 4.1 `kit/src/app-logo.ts` (new, exported from `kit/src/index.ts`): `<idp-app-logo [src]>`, round image with a 1px `--color-border` ring and `object-fit: cover`, or a neutral disc with the `app` icon; size from `--app-logo-size` (default 2.5rem)
- [ ] 4.2 `profile/src/app/apps.ts`: `idp-app-logo` before the name; the `.logos` column and `hasLogo()` removed
- [ ] 4.3 `admin/src/app/overview.ts`: the tiles of My applications use `idp-app-logo`; the 6rem logo box removed
- [ ] 4.4 `admin/src/app/admin-api.ts`: `ClientObj.logo`, `logo_url`; `Ref.logo_url?`; `setClientLogo(id, logo)` (PATCH) and `uploadClientLogo(id, file)` (PUT with the file's type)
- [ ] 4.5 `admin/src/app/client-logo.ts` (new): the Logo card of design Decision 8 (current logo and what it is; for `write`, "Change…" with search, grid of "None" and `APP_LOGOS`, `aria-pressed` on the current, "Upload image…" with a hidden file input; each choice applied at once, emitting the client; errors in the card; a notice on success)
- [ ] 4.6 `admin/src/app/client-editor.ts`: the Logo card between "Identity and protocol" and "Who may sign in", its output wired to `changed`
- [ ] 4.7 `admin/src/app/chip.ts`: every client shows `idp-app-logo` (`logo_url ?? null`: the logo or the generic disc) in the icon slot, sized to it; other kinds keep their icon

## 5. Tests (Decision 12, owner's no-test mode)

- [ ] 5.1 No new tests; existing specs that break on the changed markup (`apps.spec.ts`, Overview stubs, `client-editor.spec.ts` if it counts sections) are adapted only as far as needed

## 6. Docs

- [ ] 6.1 `docs/users/applications.md`: "Logo" (none, built-in, upload; where it shows; the generic icon; not on the sign-in page, which uses the login theme's logo); "My apps" no longer says the logo is the client theme's
- [ ] 6.2 `docs/users/theming.md`: the Logo row's "where shown" drops My apps and the Overview
- [ ] 6.3 `docs/users/admin-app.md`: the client page's Logo card

## 7. Checks

- [ ] 7.1 `npx openspec validate client-logos --strict` passes
- [ ] 7.2 `development/dev test`, `check` and `ui-check`: not run in this change (owner's no-test mode); covered by the combined run at the end of the series
