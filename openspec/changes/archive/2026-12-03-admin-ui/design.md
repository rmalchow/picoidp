## Context

What exists on `main` after every earlier change of the series (`foundation`, `directory`, `login`,
`access-control`, `profile`, `mfa`, `oidc`, `admin-api`):

- **The `frontend/` workspace** (created by `profile`). An Angular *workspace* is one `angular.json` and one
  `node_modules` holding several *projects*. Today it has one application project, `profile`
  (`projects/profile/`, `baseHref` `/profile/`, built by `ng build profile` into
  `backend/internal/spa/dist/profile/`), and the **kit** (`projects/kit/src/`): design tokens (CSS custom
  properties such as `--color-primary`, `--space-3`), base, form and tab styles (`kit-form`, `kit-tabs`,
  `kit-section`, `kit-msg`), the `Icon` component over lucide (an open-source icon set, imported per icon
  in `icons.ts` so the bundle carries only the icons used), and the light/dark/system `Theme` with its
  `ThemeButton`. The kit is *source, not a library*: each app compiles it through the TypeScript path alias
  `@idp/kit` (`frontend/tsconfig.json`) and the SCSS include path `projects/kit/src/styles`.
- **The profile app's plumbing**, which the admin app needs as well but which lives in the profile project
  today: `unauthorized.ts` (an HTTP *interceptor*, a function Angular runs around every `HttpClient`
  request, that turns any 401 into `location.assign('/login?return=<current path>')`, with the navigation
  behind the injection token `GO_TO` so a test can replace it), `apiError()` and `initials()` in
  `me-api.ts`, and the top bar (brand with the keyhole mark, avatar or initials, theme button, "Sign out")
  written inline in `app.ts`. The app uses standalone components, `ChangeDetectionStrategy.OnPush`,
  *signals* (Angular's reactive values: `signal()`, `computed()`; a template re-renders when a signal it
  reads changes) and `firstValueFrom(http.get(…))` promises; sections are lazy routes
  (`loadComponent: () => import('./security')`), so each is its own small bundle chunk. Tests are vitest
  through `ng test profile --watch=false` (`@angular/build:unit-test`).
- **Embedding** (`backend/internal/spa`): `//go:embed all:dist` takes every app build under
  `backend/internal/spa/dist/<app>/` (git-ignored except `.gitkeep`); `spa.App("admin")` returns the admin
  build when `dist/admin/index.html` exists. `spa.Handler` serves regular files as they are (hashed names
  cached a year, others `no-cache`), answers a missing name with an extension (`chunk-AAAAAAAA.js`) with 404,
  and answers every other path with the entry page after a *gate* function allowed the request; a missing
  build is 503. Every app response carries the CSP `default-src 'self'; script-src 'self'; … connect-src
  'self'; … frame-ancestors 'none'`.
- **The admin mounts** (`backend/internal/web/web.go`, from `admin-api` Decision 18). One host:
  `GET /admin/{path...}` with `handler.gate` (idp session `__Host-idp_session`, else redirect to
  `/login?return=<path>`). Separate host: the base host answers `/admin…` with 308 to the same path on the
  admin URL; the admin host mounts `/admin/{path...}` with `handler.adminGate` (admin session
  `__Host-idp_admin`, else its own `/login?return=<path>`, which starts the OIDC flow against the base
  host). `GET /admin` redirects to `/admin/`. Until a build exists, both answer 503. These routes are
  tested for the separate host (`admin_test.go`: `/admin/folders` signed out → `/login?return=/admin/folders`
  on the admin host, signed in → 200); the one-host gate of `/admin/` has no test yet.
- **The admin API** (`admin-api` spec and design.md): everything the app needs, one or two requests per
  view. The shapes this design relies on:
  - `GET /api/session` → `{"user": {"id", "username", "display_name", "avatar_url"}, "roots": [objects],
    "profile_url": "https://www.idp.acmealias.org/profile/"}`.
  - Objects: common fields `id`, `kind` (`folder|user|group|client`), `name`, `folder_id`, `permissions`,
    `created_at`, `updated_at`, then the kind's fields (a user's `username`, `email`, `display_name`,
    `given_name`, `family_name`, `enabled`, `expires_at`, `active`, `avatar_url`, `second_factor`; a
    group's `description`; a client's `client_id`, `display_name`, `confidential`, `restricted`,
    `redirect_uris`, `post_logout_redirect_uris`, `grant_types`, `launch_url`, `groups_claim`
    (`client|all`), `groups_format` (`name|path`), four lifetimes (`null` = default),
    `admitted_groups`). `GET /api/objects/{id}` adds `path`, the readable ancestors from the root down.
  - Lists are `{"items": […]}`; the audit listing adds `"next"` (a cursor, or `null`).
  - Errors are `{"error": code, "message": text, "field": name?}` with 400/403/404/409/415/422.
  - Bodies are JSON with **unknown fields refused**, the field names those of the object JSON, so the app
    can send back what it read.
- **The dev stack** (`development/docker-compose.yml`): the `idp` service with
  `IDP_ADMIN_URL=https://admin.${BASE_DOMAIN}` and two Traefik routers, `idp` (`www.`) and `idp-admin`
  (`admin.`), both to the binary; `profile-ui` (`node:24-bookworm-slim`, `ng serve profile` on 4420) with a
  router `Host(www.…) && PathPrefix(/profile)` at priority 100, mounting `node_modules`, the Angular cache
  and the npm cache from `development/data/ui/`. `development/.env.example` already reserves port 4410 "for
  the admin app". `dev status` prints "503 until admin-ui builds the app".
- **The profile app** has no "Administration" link yet; `GET /api/me` already carries `admin_url` when the
  caller holds any ACL entry (`admin-api`: the field; the owner's decision of 2026-12-02: the link belongs
  to this change).

What the shaping proposal (`docs/proposals/idp-core/index.html` § 7 "App", § 8) and its split
(`changes.html`, change 9) give this change: the admin app in the existing workspace on the shared kit; a
two-pane directory browser with the tabs Attributes, Members/Memberships, Access (ACL) and Audit; the client
editor; a global search; the audit log; the production build embedded beside the profile app, working under
either layout with no per-layout build; the dev service `admin-ui` on port 4410 behind
`admin.$BASE_DOMAIN`; the profile app's "Administration" link.

## Goals / Non-Goals

**Goals:**

- An administrator can do every operation of the admin API from the browser, in either layout, from one
  build of the app.
- A delegated administrator sees only what the server shows them, and is offered only what the server
  says they may do. The app never computes a permission: it reads the `permissions` the server sends with
  each object, and the server re-checks every request anyway.
- Every view has a URL: a reload, a bookmark or a pasted link opens the same object on the same tab.
- The kit, not copy-paste, carries what both apps share. The profile app looks and works as before.
- No Go production code, no new dependency, no new endpoint. One new dev setting (`DEV_ADMIN_UI_PORT`).

**Non-Goals:**

- **New API surface.** Anything the app would like but the API does not offer (a list of all groups, a
  paged folder listing, server-side sorting) is out of scope; Decision 9 shows the pickers work with
  search and the tree as they are.
- **Bulk operations** (select ten users, move them all), CSV import/export, drag-and-drop in the tree.
  Each is a later change if asked for; the shaping proposal lists none of them.
- **Real-time updates.** Two administrators editing the same object see each other's changes on the next
  load; the last write wins, as the API defines. No polling, no websockets.
- **End-to-end browser tests.** The testing policy (owner, 2026-12-02) asks for basic tests; Decision 16
  lists them. The full flows are tried by hand in the dev stack.
- **Self-service inside the admin app.** An administrator changes their own password, second factors and
  avatar in the profile app ("My profile" in the top bar). The admin app shows the caller like any other
  user, with whatever their permissions on themselves allow.
- **Translations.** The UI is English, like the profile app and the sign-in pages.

## Decisions

### 1. The project and what moves into the kit

`angular.json` gains a second application project, `admin`, a copy of `profile`'s block with:

| Setting | `profile` | `admin` |
|---|---|---|
| `root`, `sourceRoot` | `projects/profile`, `…/src` | `projects/admin`, `…/src` |
| `baseHref` | `/profile/` | `/admin/` |
| `outputPath.base` | `../backend/internal/spa/dist/profile` | `../backend/internal/spa/dist/admin` |
| budgets | initial 500 kB warning / 1 MB error; component style 6 / 8 kB | the same |
| `serve` CSP header | `frame-ancestors 'none'` | the same |

`frontend/tsconfig.json` gets the two `projects/admin/tsconfig.*.json` references; `package.json`'s
`build` and `test` scripts cover both apps (`ng build profile && ng build admin`). `baseHref` is the
`<base href>` of the entry page: the browser resolves every relative URL of the app (its bundles, its
router links) against it, so `main-FMNEB2EM.js` is fetched from `/admin/main-FMNEB2EM.js` and the router
link `objects/<id>` becomes `/admin/objects/<id>`.

**Moved into the kit** (`projects/kit/src/`, exported from `index.ts`), because both apps need exactly the
same thing and two copies would drift:

| What | From | Kit file |
|---|---|---|
| `unauthorized` interceptor and `GO_TO` token | `profile/src/app/unauthorized.ts` | `http.ts` |
| `ApiError`, `apiError()` | `profile/src/app/me-api.ts` | `http.ts` |
| `initials()` | `profile/src/app/me-api.ts` | `avatar.ts`, with an `Avatar` component (image or initials) |
| the top bar (brand mark, slot for the middle, user chip, theme button, sign-out link) | inline in `profile/src/app/app.ts` | `top-bar.ts`, component `idp-top-bar` |
| icons `folder`, `folder-open`, `users`, `search`, `plus`, `move`, `chevron-right`, `chevron-down`, `history`, `lock`, `refresh` | — | `icons.ts` (lucide `Folder`, `FolderOpen`, `Users`, `Search`, `Plus`, `FolderInput`, `ChevronRight`, `ChevronDown`, `ScrollText`, `Lock`, `RefreshCw`) |

The top bar takes its brand label and href as inputs (`"PicoIDP"` → `/profile/` or `/admin/`, with the
sub-label "Administration" in the admin app), the user as an input (display name, avatar URL), and
projects whatever the app puts between brand and user (`<ng-content>`): the profile app puts the
"Administration" link there (Decision 13), the admin app its search box and links. The existing
`profile/src/app/unauthorized.spec.ts` moves with its subject and is run by the profile project's test
target (it imports from `@idp/kit`); the kit itself has no test target.

*Rejected:* building the kit as an Angular library (`ng-packagr`, a `dist/kit` package the apps depend
on). It adds a build step and a package boundary for a few hundred lines shared by two apps in the same
workspace; `profile`'s design.md chose source on purpose. *Rejected:* a third shared place
(`projects/shared/`) for non-visual code. The kit is already "what the idp's apps share"; splitting it by
"visual or not" buys nothing at this size.

### 2. One build for both layouts

The app must run unchanged at `https://www.idp.acmealias.org/admin/` (one host) and at
`https://admin.idp.acmealias.org/admin/` (separate host). It does, because every request it makes is
host-relative and means the right thing on whichever host served it:

| The app requests | One host (`www.`) | Separate host (`admin.`) |
|---|---|---|
| its bundles, `/admin/…` (via `baseHref`) | served by `spa.Handler` | the same |
| `/api/session`, `/api/folders/…`, … | admin API on `__Host-idp_session` | admin API on `__Host-idp_admin` |
| `/avatars/<id>?v=…` (the `avatar_url` the API sends) | served | served (the admin host serves avatars) |
| `location.assign('/login?return=/admin/objects/…')` on a 401 | the sign-in page | the OIDC flow through `www.` (`admin-api` Decision 5) |
| link `/logout` ("Sign out") | confirmation page, ends the idp session | confirmation page, ends the idp and the admin session (`admin-api` Decision 7) |
| link "My profile" = `profile_url` from `/api/session` | `https://www.…/profile/` | `https://www.…/profile/` |

The only absolute URL the app shows, `profile_url`, comes from the server, which builds it from
`IDP_BASE_URL` (platform: "Absolute URLs from configuration"). The app has no environment file, no
runtime configuration endpoint and no knowledge of which layout it is in.

*Rejected:* Angular *environment files* (`environment.ts` replaced per build configuration) with the
layout or the URLs in them. One release image must serve both layouts, chosen at start by `IDP_ADMIN_URL`;
a per-layout build would need two images or a rebuild at start. *Rejected:* a `GET /api/config` returning
the layout. Nothing in the app would branch on it, and it would be one more endpoint. *Rejected:* a
`baseHref` of `./` (relative), which would let the app run under any path. The path is fixed at `/admin/`
in both layouts by `admin-api`'s host routing; a fixed base keeps deep links like
`/admin/objects/<id>/access` resolving their bundles from `/admin/`, not from `/admin/objects/<id>/`.

### 3. Serving, signing in, signing out: the walkthroughs

Nothing in Go changes; this decision records how the pieces meet, because the `admin-ui` spec states it as
behaviour of the app (no spec covered the serving of `/admin/` so far: `admin-api` specified the API and
the sign-in, platform the host routing).

**Deep link, one host, signed out.** Carol pastes `https://www.idp.acmealias.org/admin/objects/0193a4c2-…/access`:

1. `spa.Handler("admin", …, handler.gate)`: the path has no extension and names no file, so it is an
   app path; no `__Host-idp_session` → 303 to `/login?return=/admin/objects/0193a4c2-…/access`.
2. She signs in (password, second factor if any) and the sign-in page redirects to the return target.
3. The gate now passes; the response is the entry page (`Cache-Control: no-store`). The router reads
   `objects/0193a4c2-…/access` and opens alice's Access tab.

**Deep link, separate host, signed in on `www.`.** The same link on `admin.`: the admin gate finds no
`__Host-idp_admin` and redirects to the admin host's `/login?return=…`, which runs the code flow through
`www.`'s `/oauth2/authorize` (no form: she has a session there) and back to `/login/callback`, which sets
the admin cookie and redirects to the return target. Same end state.

**Session ends while the app is open.** Alice signs out on `www.` in another tab. Her next click in the
admin app sends `GET /api/objects/…`, answered 401; the kit's `unauthorized` interceptor sends the browser
to `/login?return=<current path>` on the current host, which leads to the sign-in page (one host) or the
OIDC flow and then the sign-in page (separate host). After signing in she is back on the same view.

**Sign out.** "Sign out" in the top bar is a plain link to `/logout` on the app's own host. Both hosts
answer `GET /logout` with the confirmation page and end sessions only on its `POST` (a GET that ended a
session could be triggered by any `<img>`).

**Static files without a session.** `GET /admin/main-FMNEB2EM.js` is served without any session: it is
the same for everyone and contains no data. Only the entry page is gated, so that a signed-out browser is
sent to sign in before an empty app shell flashes up.

*Rejected:* having the app itself check the session first (`GET /api/session`) and redirect, with an
ungated entry page. The gate already exists, works in both layouts, and saves a round trip; the
interceptor covers sessions that end later.

### 4. Routes and structure of the app

Routes (relative to `/admin/`), each view lazily loaded:

| Path | View |
|---|---|
| `` | start: the roots as cards ("Where you can administer"); with exactly one root, a redirect to it; with none, "There is nothing this account may administer." and a link to `profile_url` |
| `objects/:id` | redirect to `objects/:id/attributes` |
| `objects/:id/:tab` | the object pane, `tab` one of `attributes`, `members`, `memberships`, `access`, `audit` |
| `objects/:id/new/:kind` | create form for `kind` (`folder|user|group|client`) in folder `:id` |
| `search?q=` | search results |
| `audit` | the whole directory's audit log |
| `**` | redirect to `` |

The **shell** (`app.ts`) is always present: the kit's top bar, and below it two panes, the tree
(Decision 5) on the left and the `<router-outlet>` on the right; below 48 rem width the tree collapses
behind a "Directory" button. The **`AdminApi`** service (`admin-api.ts`) is a thin typed wrapper over
`HttpClient`, one method per endpoint (`session()`, `children(id)`, `object(id)`, `patch(id, body)`,
`create(folderId, kind, body)`, `move(id, folderId)`, `remove(id)`, `members(id)`, `addMember(…)`,
`memberships(id)`, `acl(id)`, `grant(…)`, `revoke(…)`, `effective(id, userId?)`, `passwordReset(id)`,
`removeMfa(id)`, `removeAvatar(id)`, `rotateSecret(id)`, `setClientGroups(id, ids)`, `search(q)`,
`audit({object?, before?})`), returning promises as `MeApi` does, plus TypeScript interfaces for the object
JSON of `admin-api` Decision 10 (`DirObject` with a `kind` discriminant: `FolderObj | UserObj | GroupObj |
ClientObj`). The **session** (`GET /api/session`) is loaded once by the shell into a signal; roots come
from it.

**A caller with no roots.** Nothing keeps such a user out of the app: on one host the gate admits any idp
session, and on a separate host the built-in client `idp-admin` admits every active user (`admin-api`
Decision 6). Dave, an ordinary user without any ACL entry, who follows a pasted `/admin/` link, gets
`GET /api/session` → 200 with `"roots": []`. The tree is then empty and the start view says "There is
nothing this account may administer." with a "My profile" link to `profile_url`; a deep link to an object
shows the pane's 404 view, as for anyone who cannot read it. No API change: an empty `roots` already says
it. *Rejected:* refusing such users at the gate (403 on `/admin/`). The gate would have to compute "holds
any ACL entry" on every entry-page request, and the answer would still be the same empty app for a user
whose last entry is revoked while the app is open.

The **object pane** loads `GET /api/objects/{id}` whenever `:id` changes, shows the breadcrumb from `path`
(each ancestor a link), the kind icon, the name, and the tab bar (the kit's `kit-tabs`). Which tabs exist
depends on the kind and, for Access, on the permissions:

| Kind | Attributes | Members | Memberships | Access | Audit |
|---|---|---|---|---|---|
| folder | ✓ (and the folder's contents, with "New …") | — | — | with `acl` | ✓ |
| user | ✓ | — | ✓ | with `acl` | ✓ |
| group | ✓ | ✓ | ✓ (groups it is nested in) | with `acl` | ✓ |
| client | ✓ (the client editor, Decision 8) | — | — | with `acl` | ✓ |

A tab path that does not exist for the object (`/admin/objects/<a folder>/members`, or `access` without
`acl`) redirects to `attributes`. A 404 from `GET /api/objects/{id}` shows "This object does not exist, or
you cannot see it." (the server answers both the same way, `admin-api` Decision 8).

The folder's Attributes tab also lists its children (from the same `children` call the tree makes) as a
table with kind, name and, for users, email and active state: on a folder with 300 users the tree is for
navigating and the table for reading.

*Rejected:* NgRx or another state library. The state is one session, one tree and one open object;
signals in two services carry it. *Rejected:* a modal per object (the classic "edit user" dialog). The
proposal asks for a two-pane browser, and a pane with a URL survives reloads.

### 5. The tree

The tree shows, from the top, the caller's **roots** in the order the API returns them. A folder node
expands to its readable children (`GET /api/folders/{id}/children`, folders first, then users, groups and
clients by name, as the API sorts); leaves (users, groups, clients) do not expand. A `TreeStore` service
keeps `Map<folderId, DirObject[]>` of loaded children and a `Set<folderId>` of expanded nodes in signals;
expanding loads a folder once and keeps it until it is invalidated.

**Opening a deep link** expands the tree along the object's `path`. Worked example, carol (roots
`staff` — reached through her recursive `read` on it — and the group `wiki-editors`) opens alice:

```
GET /api/objects/<alice>  →  "path": [ {"id": <staff>, "name": "staff"},
                                       {"id": <engineering>, "name": "engineering"} ]
```

The root folder `/` is missing from `path` because carol cannot read it. The store finds the first path
entry that is a root (`staff`), expands it and every later path entry (`engineering`), loading their
children, and marks alice as selected:

```
▾ staff
  ▾ engineering
      qa
      alice        ← selected
  ▸ sales
  wiki-editors
```

When no path entry is a root (the object is itself a root, or reachable only as a non-folder root such as
`wiki-editors`), nothing expands; the object is shown in the pane regardless.

**After a write** the store invalidates exactly what changed: create and delete reload the folder they
happened in, a move reloads the source and the destination folder, a rename or a change of a user's active
state reloads the object's folder (the tree shows names and greys out inactive users). A collapsed,
never-loaded folder costs nothing. A created object the caller cannot read (Decision 7, "After a create")
is absent from the reloaded children: the listing shows only readable objects, and the app says so where
the create happened instead of leaving the administrator to wonder where it went.

*Rejected:* loading the whole directory at start. A recursive listing endpoint does not exist and would be
proportional to the directory; delegated administrators would also see the cost of filtering it.
*Rejected:* encoding the expanded nodes in the URL. The URL names the object; which other folders are open
is view state, rebuilt from `path` on a deep link.

### 6. Actions follow the server's permissions

Every action is shown only when the object's `permissions` contain the permission the `admin-api` table
"Operation permissions" names for it. The app uses that table verbatim; it never combines permissions
along the tree or looks at ACL entries to decide.

| Action (where) | Shown when the object's `permissions` contain |
|---|---|
| Edit attributes, save (Attributes) | `write` |
| "New folder / user / group / client" (folder) | `create` |
| Delete (Attributes) | `delete` |
| Move (Attributes) | `admin` |
| Add, renew, remove member (Members) | `members` |
| Access tab, "Grant", "check a user" | `acl` |
| a permission in the grant form's select | `acl` and that permission |
| Revoke on an entry targeting this object | `acl` and the entry's permission |
| Send password reset, remove second factors (user) | `credentials` |
| Remove avatar (user) | `write` |
| Rotate secret (confidential client) | `credentials` |
| Change admitted groups (client) | `write` |
| Audit tab, Members and Memberships lists | always (`read` on the open object is what shows them) |
| "Audit log" in the top bar | a root is the root folder and carries `admin` |

Operations that need a permission on a *second* object (a move needs `create` on the destination, adding
a member needs `read` on the member, a grant needs the granting rule on the principal, admitting a group
needs `read` on it) are offered on the first object's permission. The second object is picked from what
the caller can see anyway (Decision 9), and the server's 403 is shown beside the action ("You may not
move objects into `apps`.").

**Grant and revoke** follow `access-control`'s "Granting" rule, which asks for more than `acl`: granting
needs `acl` *and the granted permission* on the target, revoking needs `acl` *and the entry's permission*.
Worked example: erin holds `acl`, `read` and `write` on the folder `apps`, but not `admin`. Her `apps`
Access tab offers "Grant" with a select of `read` and `write` (and `acl`), not `admin`, `create`,
`delete`, `members` or `credentials`; the entry "`admins`: `admin`, recursive" on `apps` shows no Revoke
for her, the entry "`wiki-team`: `write`" does. Both checks read only the target's `permissions`, so they
stay within "the app never derives a permission". What they cannot see is recursion: "Also everything
below" (a recursive grant, or revoking a recursive entry) needs the permission held *recursively*, which
`permissions` does not say; the server's 403 is shown beside the action in that case, as for the "Audit
log" link below. *Rejected:* gating grant and revoke on `acl` alone and offering all eight permissions.
erin would see "grant `admin`" and a Revoke on the `admins` entry, and both would fail with 403: the
"wall of buttons that all fail" this decision exists to avoid, and a contradiction of the spec's
"Permission-driven actions".

**Objects named in lists may be unreadable.** `admin-api`'s "Visibility" requirement lists a group's
members, a principal's memberships and the principals and targets of ACL entries even when the caller
cannot read them, and these list entries are bare references (`{"id", "kind", "name"}`, no
`permissions`). Example: bob holds `read` and `members` on `wiki-editors`, whose member alice lies in
`staff`, where bob holds nothing. The Members tab lists alice; her name is a link, and following it shows
the pane's "does not exist, or you cannot see it". That is accepted: the app cannot tell readable from
unreadable without one request per row, and the 404 view says exactly what is true. In the same way
"Renew" on alice is offered (it needs `members` on the group, which bob holds) but the server answers
403, because renewing is a re-add and adding needs `read` on the member; the message is shown beside the
row. "Remove" works, since removing needs only `members` on the group. *Rejected:* a `GET` per listed
object to decide link or plain text. Twenty rows would cost twenty requests to hide a link whose failure
is harmless. *Rejected:* adding `permissions` to the references in the API. It is an API change, out of
scope here (Non-Goals), and would make every listing compute permissions for objects it otherwise only
names.

Two consequences, accepted and recorded:

- **Editing oneself.** `access-control`'s self-service rule lets alice change her own names through
  `PATCH /api/objects/{alice}` without `write`. The admin app offers editing only with `write`; alice
  changes her own names in the profile app. The rule is not re-implemented in the app.
- **"Audit log" link.** The whole-directory trail needs `admin` held *recursively* on the root folder; the
  object's `permissions` cannot say whether an entry is recursive. Someone holding a non-recursive `admin`
  on `/` sees the link and gets "Only administrators of the whole directory can read the full audit log."
  (the server's 403). That is one unusual grant; the alternative would be guessing.

*Rejected:* showing every action and letting the server refuse. Most delegated administrators would face
a wall of buttons that all fail. *Rejected:* greying actions out instead of hiding them. A greyed "Delete"
on every object one cannot delete is noise; the Access tab answers "why can't I?" for the one who asks
(an administrator with `acl`).

### 7. Forms, patches and errors

**Edit forms send only what changed.** Each editor keeps the object as loaded and the form's current
values; Save sends `PATCH /api/objects/{id}` with exactly the fields whose value differs. Renaming
`engineering-leads` sends `{"name": "eng-leads"}`, not the description too. Two reasons: the API refuses a
field of another kind with 400 (so a generic "send everything" would have to filter anyway), and a
concurrent edit of another field by someone else is not overwritten.

**Clearing.** A field that can be cleared is sent as JSON `null` (`admin-api` Decision 11's
`optional[T]`): emptying a user's expiry sends `{"expires_at": null}` ("never expires"), emptying a
client's access-token lifetime sends `{"access_token_ttl": null}` ("the default"). An empty text field that
cannot be `null` (given name) is sent as `""`. Dates are entered as `datetime-local` and sent as ISO 8601
in UTC (`2027-01-01T00:00:00.000Z` for midnight in UTC+0); they are shown in the browser's time zone.

**Errors** come from the kit's `apiError()`:

| Answer | Shown as |
|---|---|
| 422 or 409 with `field` | the message under that form field, the field marked invalid |
| 409 without `field` (`not_empty`, `cycle`, `root`, `public_client`, `inactive`) | the message beside the action |
| 403 | the message beside the action ("You may not …"); nothing changed |
| 404 on the open object | the pane's "does not exist, or you cannot see it" |
| 401 | the interceptor's sign-in redirect (Decision 3) |
| anything else, network errors | "Something went wrong. Please try again." beside the action |

**Creating a user.** The create form has username, email, display, given and family name, and a checkbox
"Email a link to set a password", checked by default. A new user has no password (`admin-api` Decision 11).
After a 201, when the box is checked and the answer's `permissions` contain `credentials`, the app sends
`POST /api/users/{id}/password-reset`; without `credentials` (a non-recursive `create` gives none) it says
"Ask an administrator with `credentials` on this user to send the set-password email." Then the
post-create rule below applies. The same two-step pattern applies to nothing else.

**After a create.** `admin-api`'s "Visibility" says the created object's `permissions` may be empty: a
non-recursive `create` on a folder gives no permission at all on what is created in it. Worked example:
frank holds `create` and `read` (both non-recursive) on `staff/contractors` and creates the user `eve`.
The 201 carries `eve` with `"permissions": []`. Had the app opened `/admin/objects/{eve}`, its
`GET /api/objects/{eve}` would answer 404 and the pane would say "does not exist, or you cannot see it"
right after a successful create, and the reloaded folder listing would not show `eve` either. So, by the
answer's `permissions`:

| `permissions` of the 201 | What the app does |
|---|---|
| contain `read` | navigates to the new object (`objects/{id}/attributes`) |
| lack `read` (empty, or e.g. only what a recursive grant below gives) | navigates back to the folder and shows "Created `eve`. You cannot see it here: ask an administrator of `contractors` for access." |

For a confidential client, the secret comes first (Decision 8): the create view itself shows it and
navigates by the table only when the administrator dismisses it.

**Destructive actions** (delete, move, remove member, revoke, remove second factors, remove avatar, rotate
secret) ask for confirmation inline, as the profile app's second-factor removal does: the button turns
into a short sentence with "Confirm" and "Cancel" ("Delete the user alice? Her sessions and sign-ins end.").
*Rejected:* the browser's `window.confirm()`; it cannot say which object, blocks the page, and looks
foreign. *Rejected:* a dialog component library; the inline box is twenty lines in the kit's style.

### 8. The client editor

A client's Attributes tab is the client editor, grouped in three sections:

| Section | Fields (JSON name) | Control |
|---|---|---|
| Identity | `client_id` (read-only after creation), `display_name`, `confidential` (read-only after creation), `launch_url` | text; the two read-only fields as text |
| Protocol | `redirect_uris`, `post_logout_redirect_uris` | textarea, one URL per line; empty lines dropped |
| | `grant_types` | checkboxes `authorization_code`, `refresh_token`, `client_credentials` (the last only for a confidential client) |
| | `access_token_ttl`, `online_ttl`, `offline_idle_ttl`, `offline_max_ttl` | number in seconds; empty = the default, shown as placeholder |
| | `groups_claim` (`client`: only the client's admitted groups; `all`), `groups_format` (`name`, `path`) | two selects |
| Access | `restricted` | "Only members of the admitted groups may sign in" |
| | admitted groups | list with remove; "Add group" with the picker; saved with `PUT /api/clients/{id}/groups` |

The directory validates (`https` URLs, lifetime bounds, `client_credentials` only for confidential
clients) and answers 422 naming the field; the app does not duplicate those rules beyond the checkbox
above.

**The secret.** Creating a confidential client and `POST /api/clients/{id}/secret` answer with `secret`
once. The app shows it in a box ("Copy this secret now. It cannot be shown again.") with a copy button, kept
only in the component's memory: not in the URL, not in `localStorage`, not in the tree store, not logged to
the console. Navigating away drops it. Rotation asks for confirmation first ("The current secret stops
working at once.").

*Where* it is shown matters on create. The create form lives at `objects/<folder>/new/client`; after the
201 the **create view itself** replaces the form with the secret box and a "Done" button, and navigates
(Decision 7, "After a create") only when the administrator presses it. The tempting alternative,
`router.navigate(['objects', id], {state: {secret}})` to show it on the new client's page, writes the
secret into `history.state`: the browser keeps that in its session history, a reload brings it back, and
so does Back from another page, which breaks "kept only in the view that shows it". Router navigation
state, query parameters and shared services never carry the secret. Rotation needs no hand-over: it
happens on the client's own page, which shows the box until it is closed or left.

*Rejected:* saving admitted groups with the rest of the form in one Save. The API keeps them a separate
operation (`admin-api` Decision 14: separate transaction, separate audit event, different permission
check on each group), and the UI follows: the list saves on each add or remove.

**Admitted groups and concurrent edits.** `PUT /api/clients/{id}/groups` replaces the whole list, so a
list built from the client *as loaded* would silently drop a group another administrator admitted in the
meantime, the very overwrite Decision 7's "only changed fields" avoids for attributes. Each add or remove
therefore first re-reads the client (`GET /api/objects/{id}`), applies the one change to its current
`admitted_groups` and sends that list; the editor then shows the answer. Example: carol loaded `wiki` when
it admitted `wiki-editors`; meanwhile bob admitted `eng-admins`; carol adds `qa`, and the PUT carries
`wiki-editors`, `eng-admins`, `qa`. Between the GET and the PUT (milliseconds) the last write still wins;
that remaining window is accepted, as the Non-Goals accept last-write-wins generally. *Rejected:* an
add/remove endpoint per group or an `If-Match` precondition: both are API changes for a race that needs
two administrators editing the same client's groups in the same moment.

### 9. Pickers: search and the tree

Several actions pick a second object: a new member (user or group), an ACL principal (user, group or
folder), an admitted group, a move destination (folder), the user to "check" on the Access tab. One
`ObjectPicker` component does all of them, configured with the kinds it accepts:

- a search field: after 2 characters (the API's minimum) and 250 ms without typing, `GET /api/search?q=`,
  results filtered to the accepted kinds, each shown with its kind icon and its name (a user also with
  email);
- when folders are accepted, the caller's tree below the field (the same `TreeStore`), folders selectable.
  This is how the **root folder** (`/`, which a substring search cannot find with two characters) and
  folders with short names are picked.

Search returns at most 50 readable objects and only matches folder names, usernames, emails, group names
and client ids (`admin-api` Decision 16), so "Alice Smith" is found by `alice`, not by `Smith`; the
picker's hint says "Search by username, email or name of group or folder".

*Rejected:* a dropdown of all groups. There is no such endpoint, and in a directory with thousands of
groups it would be useless; search is what an administrator types anyway. *Rejected:* letting the picker
accept a pasted id. Ids are not what people have at hand, and the server would answer an unreadable id
with the same 403 as a missing one.

### 10. Members, memberships and access

- **Members** (group): `GET /api/groups/{id}/members` as a table: member (link, kind icon), expiry, note,
  and with `members` the actions "Renew" (the same form as add, prefilled, `POST` again: the API replaces
  expiry and note for an existing member) and "Remove". A member the caller cannot read is listed and
  linked all the same; Renew on it is refused with 403 (Decision 6, "Objects named in lists"). "Add member" opens the picker (users and groups),
  then optional expiry and note.
- **Memberships** (user, group): `GET /api/principals/{id}/memberships`. The direct memberships as a
  table with expiry and note; then "Also through nesting": every group in `all` that is not in `direct`.
  Example: alice is a direct member of `engineering-leads`, itself a member of `wiki-editors`; the tab shows
  `engineering-leads` as direct and `wiki-editors` as nested. Read-only: memberships are changed on the
  group's Members tab.
- **Access**: `GET /api/objects/{id}/acl` as a table: principal (link), permission, "recursive", and the
  target, "this object" or, for an inherited entry, "inherited from `staff`" with a link (principals and
  targets may be unreadable to the caller; their links then lead to the 404 view, Decision 6). "Revoke"
  only on entries targeting this object and only when the object's `permissions` contain the entry's
  permission (besides `acl`); an inherited entry is revoked on its target, where the link leads. "Grant"
  opens: principal picker (users, groups, folders), permission (a select of the eight *restricted to those
  in the object's `permissions`*, each with a one-line meaning from `access-control`, e.g. "credentials —
  reset passwords, remove second factors, rotate secrets"), and "Also everything below" (recursive),
  offered only on a folder; whether the caller holds the permission recursively is not visible to the
  app, so a refused recursive grant shows the server's 403 (Decision 6). **Check a user**: a user picker; the
  answer of `GET /api/objects/{id}/effective?user=` shows the permissions and the entries granting them
  ("carol holds `credentials`, `read` through: `credentials`, recursive, on `staff/engineering`, granted
  to the group `eng-admins`").

### 11. Search and the audit log

- **Search**: the top bar's field is a live search (a "combobox": a text field with a list of suggestions
  that opens under it). After 2 characters and 250 ms without typing it asks `GET /api/search?q=` and
  shows the first 8 matches, each with kind icon, name and a muted "user · alice@example.org", then
  "All results for “ali”". Arrow keys move through the list, Enter opens the highlighted match, Enter
  with nothing highlighted (or "All results") opens `search?q=<text>`, Escape or leaving the field
  closes the list; opening anything clears the field. The `search` page lists all results (at most 50)
  with kind icon, name, a secondary line (a user's email, the folder of the object) and links to the objects.
  *Rejected:* Enter-only, the first version: the owner's hand check (2026-12-03) asked for matches while
  typing, which is what administrators expect from a search in a top bar, and the picker already worked
  that way. *Rejected:* dropping the `search` page: the dropdown shows 8, the API returns up to 50, and a
  shareable `search?q=` link costs nothing.
  Fewer than 2 characters: the hint, no request. More than 50 results: "Showing the first 50. Refine the
  search."
- **Audit log**: one `AuditList` component, used by the Audit tab (`GET /api/audit?object=<id>`) and the
  `audit` page (`GET /api/audit`). Each event as a row: time (browser's time zone), actor name, action
  (`user.update`, `membership.add`, …), the target (a link to the object when it still exists; a deleted
  target shows its kind and "deleted"), and the detail as compact `key: value` pairs from the event's JSON
  object, nested values as JSON. "Load more" requests the next page with `before=<next>` and appends;
  it disappears when `next` is `null`. A page with fewer events than its size is normal (`admin-api` filters
  events per target), so the app pages on `next`, never on the count.

*Rejected:* a filter UI for the audit log (by actor, action, period). The API offers only "by object" and
"everything"; filtering a page client-side would mislead across pages.

### 12. Look

The admin app uses the kit's tokens, type and controls, so it looks like the profile app: the same top bar,
`kit-tabs` for the object tabs, `kit-form` for the editors, `kit-msg ok|bad` for results and errors,
light/dark/system theme shared through the same `localStorage` key (the two apps live on the same origin in
the one-host layout, and the choice follows). The tree and tables are the admin app's own styles, within
the 8 kB per-component style budget. Kind icons: folder `folder`, user `user`, group `users`, client `app`
(the plug icon the profile app uses for applications).

### 13. The profile app's "Administration" link

`Profile` in `profile/src/app/me-api.ts` gains `admin_url?: string`. The profile app's top bar (now the
kit's) shows a link "Administration" to it when present, between brand and user. It is a plain link to an
absolute URL: `https://www.idp.acmealias.org/admin/` on one host, `https://admin.idp.acmealias.org/admin/`
on a separate host, as the server built it. In the admin app, "My profile" is the mirror image, from
`profile_url`.

The `profile` spec's "Profile app" requirement says the app "SHALL contain no administration functions";
a link to the admin app is not one, and the modified requirement says so explicitly.

### 14. Dev stack

A service `admin-ui` in `development/docker-compose.yml`, a sibling of `profile-ui`:

```yaml
admin-ui:
  image: node:24-bookworm-slim
  # same user, environment, working_dir and volumes as profile-ui
  ports:
    - "127.0.0.1:${DEV_ADMIN_UI_PORT:-4410}:4410"
  command: ["sh", "-c", "flock /cache/npm/install.lock sh -c '[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund'; exec node_modules/.bin/ng serve admin --host 0.0.0.0 --port 4410 --allowed-hosts admin.${BASE_DOMAIN}"]
  labels:
    - "traefik.enable=true"
    - "traefik.http.routers.admin-ui.rule=Host(`admin.${BASE_DOMAIN}`) && PathPrefix(`/admin`)"
    - "traefik.http.routers.admin-ui.priority=100"
    - "traefik.http.routers.admin-ui.tls=true"
    - "traefik.http.routers.admin-ui.service=admin-ui"
    - "traefik.http.services.admin-ui.loadbalancer.server.port=4410"
```

What the routing does on `admin.idp.acmealias.org`:

| Request | Router | Served by |
|---|---|---|
| `/admin/`, `/admin/objects/…`, `/admin/main.js` | `admin-ui` (priority 100) | `ng serve admin`, live reload |
| `/api/session`, `/api/folders/…` | `idp-admin` | the binary (admin API) |
| `/login`, `/login/callback`, `/logout` | `idp-admin` | the binary (admin sign-in and sign-out) |
| `/avatars/…` | `idp-admin` | the binary |

`ng serve` has no session gate: a signed-out browser gets the app shell, whose `GET /api/session` answers
401, and the interceptor starts the sign-in through `/login` on `admin.`. That is one flash of an empty
shell in dev only; production uses the binary's gate (Decision 3).

**The install lock.** `profile-ui` and `admin-ui` mount the same `development/data/ui/node_modules`. After a
`package-lock.json` change both would run `npm ci` into it at the same time, and `npm ci` first deletes
`node_modules`' contents: two of them interleaved leave a broken tree. `flock` (util-linux, present in
`node:24-bookworm-slim`) serialises the check-and-install on a lock file in the shared npm cache volume:
the second service waits, then sees a fresh `.package-lock.json` and skips. The lock file lives in
`/cache/npm`, not in `node_modules`, because `npm ci` would delete it from there mid-install. `profile-ui`'s
command gets the same `flock` wrapper.

`dev ui-check` is a **third installer**: it runs `frontend/scripts/check.sh` in a one-off `profile-ui`
container on the same `node_modules`, and check.sh's own `[ … -nt … ] || npm ci` would wipe the tree
under a running `ng serve` (the owner keeps the stack up) or race an installing service. So `dev ui-check`
runs the install under the same lock first, then check.sh, whose own check finds the tree fresh and
skips:

```sh
compose run --rm --no-deps --label traefik.enable=false profile-ui sh -c \
  "flock /cache/npm/install.lock sh -c '[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund' && exec sh scripts/check.sh"
```

*Rejected:* taking the lock inside check.sh (`[ -d /cache/npm ] && flock …`). check.sh is what CI runs,
where there is no shared tree and no `/cache/npm`; keeping the dev-only concern in `dev` keeps check.sh
identical for both. A lockfile change still replaces `node_modules` under a running `ng serve` once the
lock is free; that is the same as `npm ci` by hand on the host and is fixed by restarting `profile-ui`
and `admin-ui`, which `docs/development.md` mentions.

**One-host layout in dev.** The dev stack runs the separate layout, as the owner asked. To try the one-host
layout: comment out `IDP_ADMIN_URL` in the `idp` service, `ng build admin` (or `dev ui-check`), and restart
the idp service; `https://www.$BASE_DOMAIN/admin/` is then the embedded build served by the binary (no
`ng serve` route on `www.` for `/admin`). `docs/development.md` describes this.

`development/.env.example`: `DEV_ADMIN_UI_PORT=4410` (the comment there already reserves it).
`development/dev status`: "admin https://admin.$domain/admin/ (ng serve: http://127.0.0.1:4410/admin/)".
`dev ui-check` keeps running `frontend/scripts/check.sh` in a one-off `profile-ui` container, which now
builds and tests both apps, behind the install lock (below).

*Rejected:* routing `www.$BASE_DOMAIN/admin` to `ng serve` too. With `IDP_ADMIN_URL` set the base host
must redirect `/admin…` to the admin host (platform: "Host routing"); a Traefik route in front would hide
that behaviour in dev. *Rejected:* one `ui` service running both `ng serve` processes. The proposal names
the service `admin-ui`; separate services restart, log and fail separately. *Rejected:* `depends_on`
`profile-ui` healthy instead of the lock. It needs a healthcheck that compiles the profile app first and
couples the two services' start for the sake of an install that happens only after a lockfile change.

### 15. Build, CI, release

- `frontend/scripts/check.sh` (CI's `frontend:check` job and `dev ui-check`): `ng build profile`,
  `ng build admin`, `ng test profile --watch=false`, `ng test admin --watch=false`.
- `deployment/Dockerfile`'s Node stage: `ng build profile && ng build admin`; the Go stage already copies
  all of `spa/dist`, so the binary embeds both. A failing admin build fails the image (platform: "Embedded
  web apps").
- `backend/internal/spa` is unchanged: `//go:embed all:dist` picks `dist/admin` up. A checkout without a
  frontend build still compiles and answers `/admin/` with 503.
- Air ignores `internal/spa/dist` (unchanged), so `ng build admin` does not restart the dev binary.

### 16. Tests (basic, per the testing policy)

- **Go** (`backend/internal/web`, `admin_test.go`): the one-host `/admin/` gate with a test build
  (`Deps.Admin: testApp`): `GET /admin/objects/<uuid>/access` signed out → redirect to
  `/login?return=/admin/objects/<uuid>/access`; signed in → the entry page with `Cache-Control: no-store`;
  `GET /admin/chunk-AAAAAAAA.js` → 404. The separate host is covered by `admin-api`'s tests.
- **Admin app** (vitest, `ng test admin`): `patchOf(loaded, current)` sends only changed fields and `null`
  for a cleared expiry; the `TreeStore` expands along a `path` starting at the first root it meets;
  the action visibility helper (`can(obj, 'delete')`) against a permission list, including erin's case of
  Decision 6 (`acl` without `admin`: no `admin` in the grant select, no Revoke on an `admin` entry); the
  `AuditList` appends
  a second page and stops at `next: null`.
- **Profile app**: the moved `unauthorized` spec still passes against the kit; one test that the top bar
  shows "Administration" when `admin_url` is present and not otherwise.
- By hand in the dev stack: both layouts once (Decision 14), the client editor's secret, a delegated
  administrator's view.

## Risks / Trade-offs

- [No browser end-to-end tests: a broken flow between two correct units can ship] → the testing policy
  accepts this; the units most likely to be subtly wrong (patch building, tree expansion, paging) have
  tests, and the server enforces every rule regardless of the app.
- [A client secret is visible on screen and in the clipboard] → shown once, only in component memory, with
  a warning; the server stores only its SHA-256 and can rotate it. Nothing the app could do removes the
  need to hand the secret to the client's operator.
- [Large folders and groups are not paged by the API] → the tree and tables render what the API returns;
  a folder with several thousand users renders a long list. Acceptable for an internal directory
  (`admin-api` accepted the same); paging can be added to API and app together later.
- [Search finds only by username, email, group/folder name and client id] → the picker's hint says so;
  display names are not matched (`admin-api` Decision 16).
- [The "Audit log" link can show for a non-recursive `admin` on `/` and then answer 403] → the server's
  message is shown; one unusual grant (Decision 6).
- [`ng serve` has no session gate in dev] → only the dev loop; the 401 interceptor still sends a signed-out
  browser to sign in, and the production build sits behind the binary's gate.
- [The kit move touches the profile app] → mechanical (imports from `@idp/kit` instead of local files);
  the profile tests and `ng build profile` catch a missed import.

## Migration Plan

Nothing to migrate: no schema, no setting of the binary, no API change. Deploying a release image built by
this change makes `/admin/` serve the app instead of 503 in whichever layout the deployment uses. Rollback
is the previous image (503 again). In the dev stack, `development/dev up` appends `DEV_ADMIN_UI_PORT` to
`development/.env` and starts `admin-ui`.

## Open Questions

None.

## Implementation notes

- **One attribute form for every editor.** `attr-form.ts` renders a list of field descriptors
  (`fields.ts`: text, checkbox, datetime, one-URL-per-line, seconds, select, checkbox set) read-only, in
  edit mode (Save sends `patchOf` of the form converted to API values, the loaded object converted the
  same way, so an untouched `datetime-local` never shows up as a change) and in create mode. Folder,
  user, group and the client's three sections are each one such form; move and delete are one shared
  `ObjectActions` component.
- **Search results' secondary line** shows the kind and, for a user, the email (and "inactive"). Decision
  11 also named "the folder of the object", but search results carry no `path` and the folder may be
  unreadable; one request per result to name it was not worth it.
- **Audit targets** are linked by kind (`user`, `group`, …): an event names its target by id and kind only,
  so a deleted target's link leads to the pane's 404 view rather than being marked "deleted" up front.
- **Notices after a create** ("Created `eve`. You cannot see it here: …", the set-password note) travel
  to the next object view through a one-off signal in `AdminApi`; secrets never do (Decision 8).
