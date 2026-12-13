All paths below are under `frontend/projects/admin/src/app/` unless written out. No backend change.

## 1. API client and rules (design Decisions 1, 2, 4, 10)

- [x] 1.1 `admin-api.ts`: type `LoginTheme` (`wordmark`, `heading`, `message`, `accent`: string; `logo`, `background`: `{url, content_type} | null`; `updated_at`: string | null) and the methods `theme(client: string | null)`, `patchTheme(client, body)`, `putThemeImage(client, 'logo' | 'background', file: Blob)` (the blob as body, `Content-Type` its type), `deleteThemeImage(client, which)`; `null` addresses `/api/theme`, an object id `/api/clients/{id}/theme`; every write returns the theme
- [x] 1.2 `login-theme.ts`: `BUILT_IN` (`PicoIDP`, `Sign in`, no message, `#0b5cad`), `applied(def, own)` (own over default over built-in, per field; images own over default), `sourceOf(field, def, own)` (`'own' | 'default' | 'built-in'`), `isHex(v)` (`#rrggbb`, either case)
- [x] 1.3 `rules.ts`: `writesRootFolder(roots)` (a root that is the root folder with `write`); `Tab` gains `'theming'`; `tabsOf` offers it for clients, before `audit`
- [x] 1.4 Tests: `login-theme.spec.ts` (built-in constants pinned; merge of the proposal's worked example: default ACME/"Use your company account."/logo, crm heading/accent/logo; sources for own, default, built-in; `isHex` for `#C2410C`, `#c40`, `orange`, `""`); `rules.spec.ts` (`writesRootFolder` true for `admin` and for `write` alone on the root folder, false for `read` on it and for `write` on `staff`; `tabsOf` for a client with and without `acl`, and for a user)

## 2. Settings page and navigation (Decisions 2, 3)

- [x] 2.1 `settings-page.ts`: page head as `audit-page.ts` (breadcrumb "Administration › Settings", `cog` icon, "Settings", the one-line subtitle, no tabs), a `.kit-stack` holding the Theming section with `<idp-theme-editor [client]="null" [editable]="writes()">`, `writes` = `writesRootFolder(session.roots)`
- [x] 2.2 `app.routes.ts`: route `settings`, title "Settings · Administration"; one `rootGuard(rule)` making both `wholeLog` and `writesRoot` (the session's roots, else the Overview)
- [x] 2.3 `sidebar.ts`: input `settings`; the "Administration" heading when `audit` or `settings`; Audit log, then Settings (`cog`); `sectionOf` maps `settings`; `app.ts` passes `writesRootFolder(session.roots)`
- [x] 2.4 Tests: `sidebar.spec.ts` (heading and entries for admin on the root folder, `write` only, `read` only; `sectionOf('/settings')`); the guard sends a caller without `write` on the root folder to `/`

## 3. Theme editor (Decisions 5, 6, 7, 8, 11)

- [x] 3.1 `theme-editor.ts`: loads the default theme and, for a client, the client's, keyed on the client's id (Decision 13: reset on change, late answers dropped); the section head with Edit, or Save and Cancel; groups "Texts and accent", Images, Preview; its own five-cell row grid (label, switch, value, tag, actions), stacking under 40rem; view and edit in one layout (message box four lines in both modes, scrolling when longer)
- [x] 3.2 Client scope: the "Own" toggle per text and accent (accessible name "Own <field>"), read-only when not editing; off shows the applied value at normal strength with its source tag (`aria-describedby`); on fills from the own value as loaded, else from the applied value; save sends `patchOf` over the four fields, `""` for inheriting or empty, the accent trimmed and lower-cased
- [x] 3.3 Default scope: no toggles; an empty field shows the built-in value tagged "Built-in", and as placeholder while editing
- [x] 3.4 Accent: colour input ("Accent colour") and hex field ("Accent hex") on one value; the swatch follows valid hex only; empty means inherit; no contrast check in the browser
- [x] 3.5 Images: Upload (hidden file input, `accept` png/jpeg/webp, reset after each pick) and Remove (`Confirm`, "Remove the logo?") whenever editable, independent of the edit; accessible names "Upload logo", "Remove logo", … (`confirm.ts` gains an optional `name` input); from an image answer only `logo`, `background`, `updated_at` taken, the draft kept; one write at a time per editor (Save disabled during an image operation, image buttons during a save), "Uploading…"; a file of another type not sent ("Choose a PNG, JPEG or WebP image."); thumbnails (logo ≤ 4rem × 16rem, background 16:10 at 4rem, cover); the default's image at normal strength, tagged "Default" on a client without its own, else "Built-in mark" / "None"
- [x] 3.6 Errors: a save refusal naming a theme field at that field with `aria-invalid`, cleared when the field is edited, the edit kept open; others under the section head; image refusals at their row whatever field they name, a 413 without body as "The image must be at most 2 MiB."; a failed load of either theme (404 included) shown under the head with nothing offered
- [x] 3.7 Notices: "Saved the default theme." / "Saved the theme of crm."; "Uploaded the logo." / "Uploaded crm's logo."; "Removed the background." / "Removed crm's background."
- [x] 3.8 `object-pane.ts`: label "Theming", `@case ('theming') { @if (o.kind === 'client') { <idp-theme-editor [client]="$any(o)" [editable]="can(o, 'write')"> } }`
- [x] 3.9 Tests `theme-editor.spec.ts` (AdminApi stubbed): same labels, groups and boxes before and after Edit; only the changed field in the PATCH body; switching off a client's heading sends `{"heading": ""}`; switching on the accent fills `#0b5cad`; the accent 422 shown at the accent with the edit open; an upload while editing keeps the typed heading; an upload sends the file with its type and shows the returned URL; a GIF is not sent; removal only after confirmation; read-only without `write` (no Edit, Upload, Remove; toggles disabled); built-in and default tags; an image answer does not overwrite the loaded texts; Save disabled during an upload; changing the client id resets the edit and drops the old client's late answer

## 4. Preview (Decision 9)

- [x] 4.1 `theme-preview.ts`: input the applied theme; fixed light colours from `idp.css`, no app `--color-*` token; tab strip with "Sign in · <wordmark>"; header with the logo (alt the wordmark) or the keyhole mark and the wordmark; card with heading, message (`pre-line`), a field placeholder, a button filled with the accent and white text; background `cover`; `role="img"`, nothing focusable; caption about dark mode; its own CSS
- [x] 4.2 The editor feeds it `applied(def, current)`, the draft while editing, the last valid accent while the hex is invalid
- [x] 4.3 Tests `theme-preview.spec.ts`: the merged worked example; nothing stored (mark, `PicoIDP`, `Sign in`, `#0b5cad`, no message); a message with a line break; no `iframe` and no focusable element; in `theme-editor.spec.ts`, a typed heading reaches the preview before saving

## 5. Docs

- [x] 5.1 `deployment/README.md`, Theming bullet: set on the admin app's Settings page (default; needs `write` on the root folder) and on a client's Theming tab, or through the admin API
- [x] 5.2 `docs/development.md`: the seeded themes are seen and edited at `/admin/settings` and on `crm`'s and `wiki`'s Theming tab
- [x] 5.3 Move `docs/proposals/login-theming/` to `docs/proposals/archive/` and move its entry in `docs/proposals/index.html` to the archived table (fully carried by `login-theming` and this change)

## 6. Checks

- [x] 6.1 `development/dev ui-check` passes (both apps built, all `*.spec.ts`)
- [x] 6.2 `npx openspec validate admin-theming-ui --strict` passes
- [x] 6.3 Owner hand check in the browser — deferred: archived while the owner was away (2026-12-04); checked after the fact. — auto-checked 2026-12-12 (headless Chromium, Playwright). The "Own" switches and images saving at once were replaced by theming-follow-default (inherited look, images on Save), checked against the current spec. Settings appears in the sidebar and at `/admin/settings` only for a root-folder writer; client tabs read Attributes · Access · Theming · Audit; read-only without `write`; a user's `/theming` goes to Attributes
