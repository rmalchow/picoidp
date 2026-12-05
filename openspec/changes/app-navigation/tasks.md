Paths are under `backend/internal/` or `frontend/projects/` unless written out.

## 1. Backend (design Decisions 1, 2, 3)

- [ ] 1.1 `oidc/gate.go`: `Application` gains `ID uuid.UUID` (`json:"-"`, the client's object id) and `LogoURL string` (`json:"logo_url,omitempty"`); `Applications` sets `ID`
- [ ] 1.2 `web/oidc.go`: helper `writeApplications(w, r, userID, fail)` that lists the applications, sets each `LogoURL` from `h.dir.ThemeImageDigest(ctx, a.ID, "logo")` as `"/theme/" + themeKey(a.ID) + "/logo?v=" + version(digest)` (`ErrNotFound`: no logo; any other error: `fail`) and writes the JSON; the self-service `applications` handler calls it with `h.apiFail`
- [ ] 1.3 `web/admin.go`: `GET /api/applications` through `h.adminAPI`, registered only when `h.oidc != nil` (outside the route map, as `/api/me/applications` is in `mountAPI`), calling the helper with the caller's id and `h.adminFail`

## 2. Kit and profile app (Decisions 5, 6)

- [ ] 2.1 `kit/src/user-menu.ts`: `adminHref = input('')`; when non-empty, a first item `<a role="menuitem" [href]="theme.link(adminHref())"><idp-icon name="cog" /> Administration</a>` before "My profile"; doc comment updated
- [ ] 2.2 `kit/src/top-bar.ts`: `adminHref` input passed to `idp-user-menu`; doc comment updated
- [ ] 2.3 `profile/src/app/app.ts`: no projected link; `[adminHref]="me.profile()?.admin_url ?? ''"` on `idp-top-bar`; `.admin` style removed; shell comment updated
- [ ] 2.4 `profile/src/app/me-api.ts`: `Application.logo_url?: string`
- [ ] 2.5 `profile/src/app/apps.ts`: each row starts with the logo box (`<img [src]="a.logo_url" alt="">`, 2.5rem high, at most 6rem wide, `object-fit: contain`) or the `app` icon, then name and host

## 3. Admin Overview (Decision 4)

- [ ] 3.1 `admin/src/app/admin-api.ts`: `Application` type (`client_id`, `name`, `launch_url`, `logo_url?`) and `applications()` → `GET /api/applications`
- [ ] 3.2 `admin/src/app/overview.ts`: load the applications once in the constructor into a signal (a failure leaves it empty); after the existing content, for every caller (also below the no-roots card), a `card` section with `kit-section-head` "My applications" and a tile grid (`repeat(auto-fill, minmax(14rem, 1fr))`), each tile a link to the launch URL (`target="_blank" rel="noopener noreferrer"`) with the logo box or the `app` icon in `big-ico k-client`, the name and the muted host; the section left out when the list is empty

## 4. Tests (Decision 8, owner's no-test mode)

- [ ] 4.1 `profile/src/app/app.spec.ts`: the two administration-link tests open the user menu and look for the "Administration" menu item and its `href`, or its absence; no new tests

## 5. Docs

- [ ] 5.1 `docs/users/signing-in.md`: "Administration link" says the link is the first item of the menu under your picture and name; "My apps" mentions the application's logo where its administrators set one on its login theme
- [ ] 5.2 `docs/users/applications.md`, "My apps": the logo is the client theme's own logo (not the default's), and the same list appears on the admin app's Overview as "My applications"
- [ ] 5.3 `docs/users/admin-app.md`: the Overview bullet adds "My applications" (your own applications, left out when there are none)

## 6. Checks

- [ ] 6.1 `npx openspec validate app-navigation --strict` passes
- [ ] 6.2 `development/dev test`, `check` and `ui-check`: not run in this change (owner's no-test mode); covered by the combined run at the end of the series
