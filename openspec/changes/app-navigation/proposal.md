## Why

PicoIDP has two Angular apps, both embedded in the one binary:

- **My profile** (capability `profile`, project `frontend/projects/profile`), served at `/profile/` on
  the *base host* (the host of `IDP_BASE_URL`, locally `https://www.idp.acmealias.org`). Every
  signed-in user has it. Its default tab **My apps** (`/profile/apps`, component `Apps` in
  `frontend/projects/profile/src/app/apps.ts`) lists the *applications* the user may open: the OIDC
  clients that have a *launch URL* (the address a user is sent to to start the application, a field of
  the client) and whose *client gate* (the list of folders, groups and users a client admits) lets the
  user in. The list comes from `GET /api/me/applications`.
- **The admin app** (capability `admin-ui`, project `frontend/projects/admin`), served at `/admin/`,
  either on the base host or, when `IDP_ADMIN_URL` is set, on an *admin host* of its own (locally
  `https://admin.idp.acmealias.org`). Its landing page is the **Overview**
  (`frontend/projects/admin/src/app/overview.ts`): the caller's scope, object counts, and for whole-
  directory administrators the sign-in statistics and recent audit events.

The two apps link to each other, but not in the same way:

```
admin app top bar                              profile app top bar
┌──────────────────────────────────────────┐   ┌──────────────────────────────────────────┐
│ [≡] ▣ Administration  [search…]  (CS) ▾  │   │ ▣              Administration  (AS) ▾    │
└──────────────────────────────────────┬───┘   └───────────────────┬──────────────┬───────┘
                                       │                           │ plain link   │
                          ┌────────────┴─────┐          ┌──────────┴──────┐  ┌────┴──────────┐
                          │ 👤 My profile     │          │ → /admin/       │  │ ☾ Dark mode   │
                          │ ☾ Dark mode       │          └─────────────────┘  │ ───────────── │
                          │ ───────────────── │                               │ ⎋ Sign out    │
                          │ ⎋ Sign out        │                               └───────────────┘
                          └───────────────────┘
```

In the admin app the way to the other app is an item of the *user menu* (the avatar-and-name button at
the right of the top bar, component `UserMenu` in `frontend/projects/kit/src/user-menu.ts`). In the
profile app it is a bare text link "Administration" in the top bar itself, projected into the kit's
`TopBar` by `frontend/projects/profile/src/app/app.ts`. And an administrator who lands on the admin
Overview has no way to open their own applications without first going to My profile.

The owner's decisions (2026-12-05, change "app-navigation"):

- The admin Overview shows **"My applications"** for the signed-in administrator: the same data as My
  apps in the profile app, with logos and launch links.
- The profile app's **"Administration"** link moves from the top bar into the **user menu**, mirroring
  the admin app's "My profile" item in its user menu.

## What Changes

- **Logos for applications.** Each entry of `GET /api/me/applications` gains `logo_url` when the
  client's own login theme stores a logo (theming already lets an administrator upload a logo per
  client, served at `GET /theme/{client object id}/logo?v=…`). Today an entry is
  `{"client_id":"grafana","name":"Grafana","launch_url":"https://grafana.example.org/"}`; afterwards
  it may carry `"logo_url":"/theme/0193a4c2-…/logo?v=3f9c1a7d0b2e4c58"` as well. A client without a
  logo of its own gets none, not the default theme's (design Decision 3). My apps shows the logo before
  the name, or the generic application icon.
- **A new admin API endpoint `GET /api/applications`** returns the same list for the admin API's caller.
  It exists because on a separate admin host the admin app cannot reach `/api/me/…` (design Decision 1).
- **"My applications" on the Overview**: a section listing the caller's applications as tiles (logo or
  icon, name, host), each opening its launch URL in a new tab; left out when the list is empty. Shown to
  every caller, including one with nothing to administer.
- **"Administration" moves into the profile app's user menu**, as its first item, carrying the picked
  colour theme as today's link does. The kit's `UserMenu` (and `TopBar`, which passes it through) gains
  an `adminHref` input next to `profileHref`; the profile app's top bar no longer projects any link.
- `docs/users/signing-in.md`, `docs/users/applications.md`, `docs/users/admin-app.md` and
  `docs/users/theming.md` follow.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `profile`: "Profile app" (the Administration link becomes the first item of the user menu; the menu's
  items and their order are stated), "My applications" (entries carry the client's own logo URL; My
  apps shows the logo or a generic icon).
- `admin-api`: new requirement "Caller's applications over the admin API" (`GET /api/applications`).
- `admin-ui`: "Overview" (a "My applications" section for every caller, left out when empty).

## Impact

- Backend: `backend/internal/oidc/gate.go` (`Application` gains the client's object id, not
  serialised, and `LogoURL`), `backend/internal/web/oidc.go` (the `applications` handler fills the logo
  URLs; a shared helper serves both routes), `backend/internal/web/admin.go` (route
  `GET /api/applications`, registered only when the OIDC service is configured, as
  `/api/me/applications` is). No schema change, no new setting, no new dependency.
- Frontend: `frontend/projects/kit/src/user-menu.ts`, `top-bar.ts` (`adminHref`);
  `frontend/projects/profile/src/app/app.ts` (link removed, `adminHref` passed), `apps.ts`, `me-api.ts`
  (`logo_url`); `frontend/projects/admin/src/app/overview.ts` (section), `admin-api.ts`
  (`applications()`).
- Tests: the owner's no-test mode of 2026-12-05 applies to this series; no new test. The two existing
  tests in `frontend/projects/profile/src/app/app.spec.ts` that look for `a.admin` in the top bar are
  adapted to open the user menu and look there, and the `AdminApi` stub in
  `frontend/projects/admin/src/app/stats-page.spec.ts` (one of its tests lands on the Overview) gains
  `applications` (design Decision 8).
- Docs: the four user documents named above. The admin layout figure (`docs/users/admin-app-layout.svg`)
  shows a user page, not the Overview, and stays as it is.
