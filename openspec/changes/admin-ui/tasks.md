## 1. Kit: what both apps share (design Decision 1)

- [x] 1.1 Move the `unauthorized` interceptor, `GO_TO`, `ApiError` and `apiError()` from `frontend/projects/profile/src/app/` into `frontend/projects/kit/src/http.ts`; move `initials()` into `kit/src/avatar.ts` with an `Avatar` component (image or initials); export them from `kit/src/index.ts`
- [x] 1.2 Add `kit/src/top-bar.ts` (`idp-top-bar`: brand label and href inputs, optional sub-label, user input, projected middle content, theme button, "Sign out" link to `/logout`), carrying the brand-mark and top-bar styles now inline in `profile/src/app/app.ts`
- [x] 1.3 Add the icons `folder`, `folder-open`, `users`, `search`, `plus`, `move`, `chevron-right`, `chevron-down`, `history`, `lock`, `refresh` to `kit/src/icons.ts` (lucide `Folder`, `FolderOpen`, `Users`, `Search`, `Plus`, `FolderInput`, `ChevronRight`, `ChevronDown`, `ScrollText`, `Lock`, `RefreshCw`)
- [x] 1.4 Switch the profile app to the kit: imports from `@idp/kit`, its shell on `idp-top-bar`; move `unauthorized.spec.ts` to import from `@idp/kit`; `ng build profile` and `ng test profile` pass

## 2. Profile app: Administration link (Decision 13)

- [x] 2.1 Add `admin_url?: string` to `Profile` in `profile/src/app/me-api.ts`; the top bar shows "Administration" linking to it when present
- [x] 2.2 Test: the link is shown with `admin_url` and absent without it

## 3. Admin project in the workspace (Decisions 1, 15)

- [x] 3.1 Add the project `admin` to `frontend/angular.json` (`baseHref` `/admin/`, output `../backend/internal/spa/dist/admin`, budgets, serve CSP header and test target as `profile`'s); `projects/admin/tsconfig.app.json`, `tsconfig.spec.json`, `public/favicon.svg`, `src/index.html` (title "Administration · PicoIDP"), `src/main.ts`, `src/styles.scss`
- [x] 3.2 Reference the admin tsconfigs in `frontend/tsconfig.json`; `package.json` scripts `build` and `test` cover both apps
- [x] 3.3 `frontend/scripts/check.sh`: build and test both apps; `deployment/Dockerfile`: `ng build profile && ng build admin`

## 4. Admin app: shell, API and tree (Decisions 2–5)

- [x] 4.1 `admin-api.ts`: the `AdminApi` service, one method per admin endpoint, and the object types (`DirObject` with `kind` discriminant, list, membership, ACL entry, effective, audit event and page, session)
- [x] 4.2 `app.config.ts` with the router (routes of Decision 4, lazy views) and `HttpClient` with the kit's `unauthorized` interceptor
- [x] 4.3 Shell `app.ts`: kit top bar (caller from `GET /api/session`, search box, "Audit log" link per Decision 6, "My profile" to `profile_url`, sign-out), tree pane and router outlet; tree collapsible below 48 rem
- [x] 4.4 `TreeStore` and the tree component: roots, lazy folder expansion, selection, expansion along `path` on a deep link, invalidation after writes
- [x] 4.5 Start view: the roots as cards, redirect to the only root when there is one; with no roots, "There is nothing this account may administer." and a link to `profile_url`
- [x] 4.6 Object pane: load by `:id`, breadcrumb from `path`, tabs per kind and `acl` (Decision 4 table), unknown tab → `attributes`, 404 view
- [x] 4.7 Permission helper `can(obj, permission)` and the inline confirmation component used by every destructive action; tree invalidation after a create whose object is unreadable (Decision 5)

## 5. Admin app: editors and sections (Decisions 6–11)

- [x] 5.1 `patchOf(loaded, current)`: only changed fields, `null` for cleared optional values; error display by `field` (Decision 7 table)
- [x] 5.2 Folder Attributes: rename, children table, "New folder/user/group/client" (with `create`), move (with `admin`, folder picker), delete (with `delete`)
- [x] 5.3 User Attributes: fields, enabled, expiry, active and second-factor state; send password reset, remove second factors (with `credentials`), remove avatar (with `write`)
- [x] 5.4 Create forms per kind under `objects/:id/new/:kind`, the user's "Email a link to set a password" follow-up; after the 201 open the new object only when its `permissions` contain `read`, else back to the folder with "Created …; you cannot see it here" (Decision 7); a confidential client's secret shown once in the create view itself, navigating only on "Done" — never through router navigation state, query parameters or a shared service (Decision 8)
- [x] 5.5 Group Attributes; Members section (list, add with picker, expiry and note, renew, remove; a refused renew of an unreadable member shown beside the row); Memberships section (direct and nested)
- [x] 5.6 Client editor (Decision 8): the three sections, admitted groups via `PUT /api/clients/{id}/groups` built from a fresh `GET` of the client on each add or remove, secret rotation with confirmation, secret kept only in the view
- [x] 5.7 `ObjectPicker`: search after 2 characters with debounce, filtered by kinds; the tree when folders are accepted
- [x] 5.8 Access section: entries with inherited targets linked, grant (principal picker, permission select limited to the object's `permissions`, each with its meaning, recursive only on folders), revoke on own entries only when `permissions` contain the entry's permission, "check a user" via `effective?user=`
- [x] 5.9 Search page `search?q=` (hint under 2 characters, "first 50" note)
- [x] 5.10 `AuditList` (rows, detail as key/value, "Load more" by `next`), used by the Audit section and the `audit` page

## 6. Tests (basic)

- [x] 6.1 Admin app vitest: `patchOf` (changed fields only, `null` for a cleared expiry); `TreeStore` expansion along a `path`; `can()`; the grantable permissions and revocable entries for `acl` without `admin`; `AuditList` appending a page and stopping at `next: null`
- [x] 6.2 Go, `backend/internal/web/admin_test.go`: one-host `/admin/` with `Deps.Admin: testApp`: signed out → `/login?return=/admin/objects/<uuid>/access`, signed in → entry page with `Cache-Control: no-store`, `GET /admin/chunk-AAAAAAAA.js` → 404

## 7. Dev stack and docs (Decision 14)

- [x] 7.1 `development/docker-compose.yml`: service `admin-ui` (`ng serve admin` on 4410, `DEV_ADMIN_UI_PORT`, router `Host(admin.${BASE_DOMAIN}) && PathPrefix(/admin)` priority 100); the `flock /cache/npm/install.lock` install wrapper in `admin-ui` and `profile-ui`, and in `development/dev ui-check` before it runs `scripts/check.sh` (Decision 14); update the `idp` service's label comment
- [x] 7.2 `development/.env.example`: `DEV_ADMIN_UI_PORT=4410`; `development/dev status`: the admin line with the `ng serve` URL instead of "503 until admin-ui"
- [x] 7.3 `docs/development.md`: the admin app, `admin-ui` service and routing, trying the one-host layout, `ui-check` building both apps; `deployment/README.md` if it still says the admin app is missing
- [x] 7.4 Start the new service (`development/dev up`) and check by hand: `https://admin.$BASE_DOMAIN/admin/` signs in through `www.` and shows the tree; the profile app shows "Administration" for `admin`
  - 2026-12-03, without a browser or the admin password: `admin-ui` up and serving `https://admin.$BASE_DOMAIN/admin/` (title "Administration · PicoIDP", deep links fall back to the entry page); `/api/session` on `admin.` → 401; `www./admin/` → 308 to `admin.`; `admin./login` → `www./oauth2/authorize?client_id=idp-admin…` (PKCE S256, `redirect_uri` `admin./login/callback`) → `www./login` form. Still open for the owner: signing in, the tree, the "Administration" link.
  - 2026-12-03, owner's hand check: signed in. Empty tree traced to the dev database (bootstrapped before the `acl_entries` migration existed, so no admins-on-root entry; added by hand, fresh installs are fine). Fixed from the owner's remarks: the top bar search shows matches while typing (`live-search.ts`, design Decision 11, spec scenario "Matches while typing"); the search page's name and secondary line no longer run together; the breadcrumb is always shown (its space reserved), names the root folder "Directory", puts chevrons between folders and ends with the object itself (on the root: just "Directory"). A Playwright run as `e2e-admin` (a dev-only test account in `admins`) signed in on `admin.`, showed the tree and found "Administration" in the profile app linking to `https://admin.$BASE_DOMAIN/admin/`. The owner's further remarks (sidebar sections, entity chips, Access incoming/outgoing, memberships on the first page, audit rows, a dev seed) are carried by the change `admin-ux`.

## 8. Verification

- [x] 8.1 `development/dev ui-check`, `development/dev check`, `development/dev test` and `npx openspec validate admin-ui --strict` pass
