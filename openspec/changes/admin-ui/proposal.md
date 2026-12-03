## Why

After `admin-api`, everything an administrator may do exists as JSON endpoints under `/api/` (outside
`/api/me/…`), each checked against the caller's folder ACLs, but nothing a human can click. Opening
`https://admin.idp.acmealias.org/admin/` in the dev stack today answers **503** "the admin app is not built
into this binary": `admin-api` mounted `/admin/` on the right host with its sign-in gate and left the app
itself to this change (its design.md, Decision 18). Creating a user, adding alice to `wiki-editors`,
granting carol `credentials` on `staff/engineering` or registering an OIDC client therefore needs `curl`
and a cookie copied out of the browser.

This change adds the **admin app**: the second Angular app of the `frontend/` workspace that `profile`
created, built into the binary beside the profile app, served at `/admin/` on whichever host the layout
chooses, and run under `ng serve` in the dev stack behind `admin.$BASE_DOMAIN`. It is the last change split
out of the shaping proposal `docs/proposals/idp-core/` (change 9 of `changes.html`); after it the proposal
is fully carried and can be archived.

A few terms used throughout, explained once:

- **Single-page app (SPA)**: one HTML page (the *entry page*, `index.html`) plus JavaScript bundles. The
  browser loads it once and then switches between views (`/admin/objects/<id>/members`, `/admin/search`)
  without reloading, talking to the server only through the JSON API. A reload or a pasted link on any of
  those paths must still return the entry page, which then shows the right view.
- **Layout**: where the admin app lives, chosen by configuration only (owner decision of 2026-12-02,
  implemented by `admin-api`). **One host**: only `IDP_BASE_URL` is set; the admin app is
  `https://www.idp.acmealias.org/admin/` and signs in with the ordinary idp session cookie
  `__Host-idp_session`. **Separate admin host**: `IDP_ADMIN_URL=https://admin.idp.acmealias.org` is set
  too; the admin app and the admin API answer only there, and the admin host signs in through the idp's own
  OIDC flow with the built-in client `idp-admin`, keeping its own cookie `__Host-idp_admin`. The dev stack
  runs the separate layout.
- **Effective permissions**: the set of permissions (`read`, `write`, `members`, `create`, `delete`,
  `credentials`, `acl`, `admin`, implied ones included) the caller holds on an object. `admin-api` sends it
  with every object, e.g. `"permissions": ["credentials", "read"]` on alice for carol.
- **Roots**: the topmost objects the caller can reach by browsing, from `GET /api/session`. The bootstrap
  administrator has one root, the root folder `/`; carol, holding a recursive `credentials` on
  `staff/engineering` and a non-recursive `members` on the group `wiki-editors`, has those two.

## What Changes

- **`frontend/projects/admin/`**: the admin app, added to the existing workspace (`angular.json` gains the
  project `admin`, `baseHref` `/admin/`, output `backend/internal/spa/dist/admin`), built on the shared kit
  like the profile app:
  - **Top bar**: brand, the caller (name and avatar from `GET /api/session`), a global **search** box, an
    "Audit log" link for whole-directory administrators, "My profile" (the absolute `profile_url` from
    `/api/session`), the theme switch, "Sign out" (`/logout` on its own host).
  - **Two-pane directory browser**: the tree on the left, starting at the caller's roots, folders expanding
    lazily (`GET /api/folders/{id}/children`); the selected object on the right with a breadcrumb and
    **tabs**: Attributes, Members (groups), Memberships (users and groups), Access (the ACL, only with
    `acl`), Audit. Every tab has its own URL (`/admin/objects/<id>/access`), so links and reloads work.
  - **Editors** per kind: folder, user, group and **client** (redirect URIs, grant types, lifetimes,
    groups claim, launch URL, admitted groups, secret rotation with the new secret shown once). Create in
    a folder, edit, move (folder picker), delete; user actions: send password reset, remove second
    factors, remove avatar; members: add (with optional expiry and note), renew, remove; ACL: grant,
    revoke, and "why does this user hold what" for a chosen user.
  - **Search** results page and **audit log** (per object in its tab, and the whole directory), paged
    newest first with "Load more".
  - Every action is offered only when the object's effective permissions contain what the operation
    needs; the server still decides, and its refusal is shown.
- **The shared kit grows** by what both apps now need: the top bar component, the 401 interceptor (a
  401 from the API sends the browser to `/login?return=<current path>`), the API error helper and the
  initials helper move from `projects/profile/` to `projects/kit/`, and a few more lucide icons (folder,
  users, search, …). The profile app imports them from `@idp/kit`; it looks and behaves as before.
- **The profile app's "Administration" link**: its top bar links to `admin_url` from `GET /api/me` when
  present (the field came with `admin-api`; the owner's decision assigned the link to this change).
- **Embedding and builds**: no Go code change is needed to serve the app (`spa.App("admin")` and the
  `/admin/` mounts exist); `frontend/scripts/check.sh` (what CI and `dev ui-check` run) builds and tests
  both apps, the release `deployment/Dockerfile` builds both. One build serves both layouts: the app uses
  only host-relative URLs (`/api/…`, `/login`, `/logout`, `/avatars/…`) and the absolute `profile_url` the
  server gives it.
- **Dev stack**: a service `admin-ui` (`ng serve admin` on port 4410, `DEV_ADMIN_UI_PORT`) behind the
  Traefik route `admin.$BASE_DOMAIN` with path prefix `/admin` (the `admin.` host router to the idp exists
  since `admin-api`; this one takes priority for `/admin`). Both UI services install `node_modules` under
  one lock, so they never run `npm ci` into the shared directory at the same time. `dev status` and
  `docs/development.md` describe the admin app instead of "503 until admin-ui".
- A basic Go handler test for the one-host layout (`/admin/<deep link>`: signed out → sign-in with return,
  signed in → entry page) beside `admin-api`'s existing separate-host tests; a few vitest unit tests in
  the admin app.

## Capabilities

### New Capabilities

- `admin-ui`: the admin app at `/admin/`: how it is served in either layout, its sign-in and sign-out
  behaviour, the directory browser and object sections, permission-driven actions, the client editor,
  search and the audit log.

### Modified Capabilities

- `profile`: "Profile app" gains the "Administration" link to `admin_url` in the top bar; it still offers
  no administration functions itself.

## Impact

- **Code**: `frontend/` (new project `admin`, kit additions, profile app switched to the kit's top bar and
  helpers), `frontend/angular.json`, `frontend/package.json` scripts, `frontend/tsconfig.json`
  references, `frontend/scripts/check.sh`; `backend/internal/web` (one test); no Go production code.
- **APIs**: none new and none changed; the app uses `admin-api`'s endpoints as specified.
- **Dependencies**: none new (Angular, lucide and the font are already in `frontend/package.json`).
- **Build and release**: `deployment/Dockerfile` builds `admin` as well; an admin build failure fails the
  image, as the platform spec "Embedded web apps" already requires.
- **Dev stack**: new service `admin-ui`, new setting `DEV_ADMIN_UI_PORT=4410` in
  `development/.env.example` (port reserved there by `profile` already), `development/dev status`,
  `docs/development.md`.
- **Proposal**: with this change every part of `docs/proposals/idp-core/` is carried; archiving the
  proposal is a follow-up of the series, not part of this change.
