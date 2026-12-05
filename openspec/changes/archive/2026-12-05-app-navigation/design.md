## Context

### The two apps and their hosts

PicoIDP serves two Angular apps from one binary (`backend/cmd/idp`):

| App | Path | Host | API it calls | Cookie it relies on |
|---|---|---|---|---|
| My profile | `/profile/` | always the base host (`IDP_BASE_URL`) | self-service API `/api/me/…` | the idp session cookie |
| Admin app | `/admin/` | the base host, or the admin host when `IDP_ADMIN_URL` is set | admin API, the rest of `/api/…` | the idp session cookie on one host; an *admin session* cookie on the admin host |

The *admin session* is a second session the admin host keeps for itself: the admin host is a different
origin, it never reads the idp session cookie (admin-api "Caller"). *Host routing* (platform "Host
routing") makes the admin host answer 404 to `/api/me/…`, and the base host answer 404 to the admin
API. The admin app's Content-Security-Policy (the same as the profile app's, profile "Profile app
responses") allows connections only from its own origin (`connect-src 'self'`) and images only from its
own origin and `data:`/`blob:` URLs (`img-src 'self' data: blob:`, set in `backend/internal/spa/spa.go`).

So one build of the admin app must work in both layouts:

```
one host (IDP_ADMIN_URL unset)                 two hosts (IDP_ADMIN_URL=https://admin.idp.acmealias.org)
https://www.idp.acmealias.org                  https://www.idp.acmealias.org     https://admin.idp.acmealias.org
  /profile/   /api/me/…   /admin/   /api/…       /profile/   /api/me/…             /admin/   /api/…
  └─────── one origin, one cookie ───────┘       └── idp session cookie ──┘        └── admin session cookie ──┘
                                                 /api/me/… on the admin host: 404
```

### My apps today

`GET /api/me/applications` (handler `applications` in `backend/internal/web/oidc.go`) calls
`oidc.Service.Applications(ctx, userID)` in `backend/internal/oidc/gate.go`. That function reads the
user (an inactive user gets an empty list), their groups, their *principal ids* (the user's own id, the
ids of their groups and of the folders above them: what a client gate may list), then one query for the
clients with a non-empty `launch_url` that list any of those ids, sorted by name, then client id. Each
entry is

```json
{"client_id": "grafana", "name": "Grafana", "launch_url": "https://grafana.example.org/"}
```

where `client_id` is the OAuth client id (the *slug*, column `clients.slug`), not the client's object id
(the UUID primary key). The profile app's `Apps` component shows each as a row: name in bold on the
left, the launch URL's host muted on the right, the whole row a link with `target="_blank"`.

There are no logos in My apps today. The owner's wording ("same data as the profile's My apps, with
logos and launch links") is read as: the Overview shows the same list as My apps, and the list carries
logos, in both places (Decision 3).

### Where logos come from

The *login theme* (capability `theming`) gives the sign-in pages a wordmark, heading, message, accent
colour, logo and background, as a *default theme* and, per client, a *client theme* that overrides it
field by field. The settings table holds one row per scope (`id` = `00000000-…` for the default,
`id` = the client's object id for a client), with `logo_digest` among its columns. The logo is served,
without authentication and on both hosts, at `GET /theme/{key}/logo`, `{key}` being `default` or the
client's object id; a link carries `?v=` with the first 16 hex digits of the digest, which makes the
response cacheable for a year (theming "Theme files"). `backend/internal/web/theme.go` builds such URLs
(`logoURL()`); `directory.Service.ThemeImageDigest(ctx, id, "logo")` returns the digest of a scope's own
logo, with the *configured settings* (values set by configuration rather than in the database, platform
"Configured settings") laid over the stored row, and `ErrNotFound` when that scope has none.

A logo is fitted into 512 × 128 pixels when uploaded (theming "Theme images"): logos are wordmark-shaped
as often as square.

### The user menus today

`UserMenu` (`frontend/projects/kit/src/user-menu.ts`) is one component used by both apps through the
kit's `TopBar`. Its items, in order: "My profile" (only when `profileHref` is given, link carried
through `Theme.link()` so the colour theme the user picked travels to the other host as `?theme=`), the
theme switch, a separator, "Sign out". The admin app passes `profileHref` (the profile app's absolute
URL from `GET /api/session`); the profile app passes none, so its menu is theme switch and Sign out, and
it projects `<a class="admin" [href]="theme.link(url)">Administration</a>` into the top bar when
`GET /api/me` carries `admin_url` (present for users whose principals hold any ACL entry).

## Goals / Non-Goals

**Goals**

- An administrator sees and opens their own applications from the admin Overview, in both layouts.
- Applications show the client's logo where it has one, in My apps and on the Overview.
- The way from one app to the other is the same in both: the first item of the user menu.

**Non-Goals**

- No new application directory: the list stays "clients with a launch URL whose gate admits the user".
- No new image field on clients: the logo is the client theme's logo, which already exists.
- No change to the admin app's own user menu, to sign-out, or to the theme carrying.
- No change to the Overview's other sections.

## Decisions

### Decision 1: A new admin API endpoint `GET /api/applications`

The Overview needs the caller's applications. With one host it could simply call
`GET /api/me/applications`: same origin, same cookie. With an admin host it cannot:

- `https://admin.idp.acmealias.org/api/me/applications` is 404 by host routing;
- `https://www.idp.acmealias.org/api/me/applications` is another origin: the admin app's CSP
  (`connect-src 'self'`) blocks it, the request would need CORS headers on the self-service API, and
  the admin host's browser context is meant not to rely on the idp session cookie at all.

So the admin API gets its own route, `GET /api/applications`, in `mountAdminAPI`
(`backend/internal/web/admin.go`) and wrapped by `adminAPI` like every admin route: the caller is
whoever the admin API accepts (the idp session's user on one host, the admin session's user on the
admin host, in both cases only if the session meets the default's sign-in policy), and the response
carries `Cache-Control: no-store`. It needs no ACL entry: it reveals only what the caller may already
see in My apps. It is registered only when the OIDC service is configured (`h.oidc != nil`), as
`/api/me/applications` is.

Worked example, two hosts, carol may open Grafana:

```
GET https://admin.idp.acmealias.org/api/applications      (admin session cookie)
200  [{"client_id":"grafana","name":"Grafana","launch_url":"https://grafana.example.org/",
       "logo_url":"/theme/0193a4c2-5d1e-7b7a-9c3e-2f61d0a4b8e1/logo?v=3f9c1a7d0b2e4c58"}]
```

Rejected:

- **Call `/api/me/applications` when on one host and hide the section otherwise.** The admin host is
  exactly the production layout an owner who cares about separation picks; the section would be
  missing there. And "one build, both layouts" (admin-ui "Admin app") says the app does not branch on
  the layout.
- **Allow `/api/me/applications` on the admin host.** Host routing deliberately keeps the whole
  self-service API off the admin host; one exception there is harder to reason about than one more
  admin route, and the self-service handler authenticates with the idp session cookie, which the admin
  host never reads.
- **Put the list into `GET /api/session`.** The session response is loaded once by the shell and read by
  every view; the gate query (user, groups, principal ids, clients) would run on every admin app load
  for a section only the Overview shows, and the session would mix identity with content.
- **CORS on the self-service API for the admin origin.** A new cross-origin surface on the API that
  changes passwords and second factors, for a read-only list. No.

### Decision 2: One handler body for both routes

`applications` in `backend/internal/web/oidc.go` takes the `me` the self-service wrapper produces; the
admin route gets an `adm`. Both reduce to a user id. The body becomes a small helper,
`writeApplications(w, r, userID, fail)`, that calls `oidc.Service.Applications`, fills the logo URLs
(Decision 3) and writes the JSON; the two handlers are one-line adapters that pass `h.apiFail` or
`h.adminFail` as the error writer, so each API keeps its own error table.

Rejected: registering the self-service handler under the admin pattern. The wrappers produce different
types and authenticate differently; sharing is cleanest below them.

### Decision 3: The client's own logo, as a host-relative versioned URL, else nothing

Each `Application` gains `LogoURL string` (`json:"logo_url,omitempty"`) and the client's object id
(`json:"-"`, needed to look the logo up; the JSON keeps the OAuth client id). The web layer fills
`LogoURL` from `ThemeImageDigest(ctx, objectID, "logo")` (it returns content type, digest and error; only the digest is
used): when it returns a digest, the URL is built by
the same rule as the sign-in pages' (`"/theme/" + themeKey(id) + "/logo?v=" + version(digest)`, reusing
`themeKey` and `version` from `backend/internal/web/theme.go`); `ErrNotFound` means no logo; any other
error fails the request.

Three rows, the default theme having the logo "ACME":

| Client | Own theme logo | `logo_url` | Shown |
|---|---|---|---|
| `grafana` | yes, digest `3f9c1a7d0b2e4c58…` | `/theme/0193a4c2-…/logo?v=3f9c1a7d0b2e4c58` | Grafana's logo |
| `wiki` | none (theme sets only an accent) | absent | the generic `app` icon |
| `crm` | none, no theme row at all | absent | the generic `app` icon |

Why these choices:

- **Own logo only, not the merged one.** The sign-in page of `wiki` shows the default logo ("ACME")
  because the default theme fills what the client theme leaves empty. In a list of applications the
  same fallback would put the organisation's logo on every application without one, making them look
  alike; the generic icon says "no logo" honestly.
- **Host-relative.** The theme files are served on both hosts (platform "Host routing") and carry
  `Cross-Origin-Resource-Policy: same-origin`; a host-relative URL loads from whichever host the app runs
  on, and stays within `img-src 'self'`. An absolute base-host URL would be blocked by CORP on the admin
  host.
- **Versioned.** With `?v=` the browser caches the image for a year and a new upload changes the URL;
  without it every list load would revalidate every logo.
- **Absent rather than `null`.** `omitempty` keeps today's entries byte-for-byte unchanged for clients
  without a logo; the frontends read it as optional.

The client's object id becomes visible in the URL. That is not new information: the sign-in page of any
themed client already links `/theme/{object id}/logo` to anonymous visitors.

Cost: one settings read per listed application (`ThemeImageDigest` reads the default's and the client's
row, configured overlay included). A user's application list is short (tens at most), and the call is
one per page load. Rejected: **a batch query on the settings table joined into the gate query.** One
query instead of N, but it would bypass the configured-settings overlay (a configured logo lives in
memory, not in the row), which `readSettings` exists to apply in one place; correctness over a handful of
primary-key reads.

Rejected: **a logo field on the client itself.** A second place for a client's image, with its own
upload endpoint, limits and audit; the client theme's logo already exists and is what the user sees when
signing in to that application.

### Decision 4: The Overview section

`overview.ts` loads `AdminApi.applications()` once in its constructor (independent of the session's
roots) into a signal, and renders, after the existing content (after the stats and audit cards for a full
administrator, below the "nothing to administer" card for a caller without roots):

```
┌ My applications ───────────────────────────────────────────────────────────┐
│ ┌──────────────────────┐ ┌──────────────────────┐ ┌──────────────────────┐ │
│ │ [GRAFANA▸]  Grafana   │ │ [ ⧉ ]  Wiki          │ │ [CRM logo]  CRM      │ │
│ │             grafana.… │ │        wiki.example… │ │             crm.exa… │ │
│ └──────────────────────┘ └──────────────────────┘ └──────────────────────┘ │
└────────────────────────────────────────────────────────────────────────────┘
```

- A `card` section headed "My applications" (the `kit-section-head` pattern of "Recent activity"),
  holding a grid of tiles (`repeat(auto-fill, minmax(14rem, 1fr))`), each an `<a>` to the launch URL with
  `target="_blank" rel="noopener noreferrer"`, as My apps opens them.
- A tile: the logo in a box 2.5rem high and at most 6rem wide (`object-fit: contain`, so a 4:1 wordmark
  and a square icon both fit), `alt=""` because the name follows; without a logo the `app` icon in the
  `big-ico k-client` style the Clients tile uses. Then the name and, muted, the launch URL's host.
- The tile reuses the Overview's existing `.tile` look (the counts' card: border, shadow, hover lift),
  with its own classes for the logo box, name and host, so the dashboard's tiles look alike. Rejected: a
  second tile style for applications, more CSS for a look the page already has.
- **Untrusted values on the admin origin.** The admin origin is the more privileged of the two, and the
  names and launch URLs are written by client administrators. Nothing new is opened: the name is text
  interpolation (Angular escapes it); a launch URL is an absolute `https` URL (or `http` on `localhost` or a
  loopback address) by oidc "Client settings", so no `javascript:` URL is storable, and Angular's URL sanitising
  of `[href]` is the backstop; `rel="noopener noreferrer"` keeps the opened tab from reaching back into
  the admin app; the logo URL is built by the server from an id and a hex digest, and the image is served
  with `Content-Security-Policy: default-src 'none'; sandbox` and `nosniff`.
- **Left out when the list is empty or the request fails.** The Overview is a dashboard; an empty
  "My applications" card, or an error card for a convenience list, would push the administrative content
  down for nothing.

Placement: last. The Overview is the admin app's page; the scope, counts, statistics and audit are what
it is for. Rejected: **first, above the scope.** It would make the admin landing page read like a second
My apps. Rejected: **only for callers with roots.** A user with no roots is offered "My profile" on the
empty card; their applications are just as useful to them there, and the endpoint needs no entry.

Rejected: **an empty state like My apps' "No applications available."** On My apps the list is the
page's whole content, so silence would look broken; on the Overview it is one section among several.

### Decision 5: My apps shows the logo too

`apps.ts` gets the same logo box at the start of each row (logo, or the `app` icon), followed by the
existing name and host. `Application` in `me-api.ts` gains `logo_url?: string`. The row layout stays a
list (not tiles): My apps is a full page of rows and works as it does.

The names of the rows line up. A box that is "at most 6rem wide" takes each logo's own width: a 4:1
wordmark at 2.5rem high is 6rem wide, a square logo 2.5rem, the icon 2.5rem, so in a list of `grafana`
(wordmark), `wiki` (icon) and `crm` (square logo) the three names would start at three different
places. So when any row of the list has a logo, every row's box is exactly 6rem wide (the list gets
the class `logos`), the logo or icon centred in it; when none has one, the boxes stay 2.5rem, all the
same width anyway. Rejected: **always 6rem.** A list of icons only would carry 3.5rem of empty space
before every name. Rejected: **always 2.5rem.** A wordmark would shrink to 2.5rem wide, a fifth of its
height. The Overview's tiles keep the "at most 6rem" box: each tile is its own card, and a fixed 6rem
box would leave a 14rem tile about 4rem for the name.

Rejected: **a shared kit component `idp-app-logo`.** Two call sites, each a two-branch `@if` of an
`<img>` and an `<idp-icon>` with three CSS lines; a kit component with inputs, a selector and an export
is more code than the duplication it removes. The admin app's `Application` type is declared in
`admin-api.ts` likewise, as each app declares the API types it uses.

### Decision 6: "Administration" as the first item of the user menu

`UserMenu` gains `adminHref = input('')` beside `profileHref`; `TopBar` passes it through, as it passes
`profileHref`. The menu:

```
profile app, carol (admin_url set)      profile app, alice (no admin_url)      admin app (unchanged)
┌─────────────────────┐                 ┌─────────────────────┐                ┌─────────────────────┐
│ ⚙ Administration    │                 │ ☾ Dark mode         │                │ 👤 My profile        │
│ ☾ Dark mode         │                 │ ─────────────────── │                │ ☾ Dark mode         │
│ ─────────────────── │                 │ ⎋ Sign out          │                │ ─────────────────── │
│ ⎋ Sign out          │                 └─────────────────────┘                │ ⎋ Sign out          │
└─────────────────────┘                                                        └─────────────────────┘
```

- The item renders when `adminHref()` is non-empty, before the theme switch, as an `<a role="menuitem">`
  with `[href]="theme.link(adminHref())"`, so the picked theme travels as `?theme=` exactly as today's
  top-bar link does and as "My profile" does the other way. Icon: `cog`, the kit's existing gear (the
  `shield` is the Security tab's, `layout` the Overview's).
- The profile app passes `[adminHref]="me.profile()?.admin_url ?? ''"` and projects nothing into the
  top bar; the `.admin` style goes. The arrow-key navigation, Escape and outside click already cover
  every `[role=menuitem]`, so the new item needs nothing of its own.
- The two inputs are independent: an app passes the one that leads to the other app. Both set would
  show both items, which no app does.

Rejected: **a generic `links` input (a list of label/href/icon).** One more abstraction for two fixed
items; the menu's spec (admin-ui "Admin app session handling", profile "Profile app") names its items.
Rejected: **keeping the top-bar link as well.** The owner moved it; two ways to the same place in one bar
is the asymmetry this change removes.

### Decision 7: Specs

- `profile` "Profile app" is modified as a whole: the sentence about the top-bar link becomes the user
  menu's items and order; the two scenarios about the link are restated for the menu.
- `profile` "My applications": entries may carry the client's own logo URL; My apps shows logo or icon.
  One scenario for "own logo only" (the rule most likely to be got wrong: the default's logo must not be
  used).
- `admin-api`: a new requirement for `GET /api/applications`, defined as "what
  `GET /api/me/applications` returns for the same user", so the gate and logo rules are stated once.
- `admin-ui` "Overview": the section, for every caller, left out when empty.

### Decision 8: Tests

The owner's no-test mode of 2026-12-05 applies to this series: no new test, no check run in this
change; one combined run at the end of the series. The existing tests are adapted where the change
breaks them:

- `frontend/projects/profile/src/app/app.spec.ts`: "links to the admin app when the profile carries
  admin_url" and "shows no administration link without admin_url" query `a.admin` in the top bar. They
  open the user menu (click the `.who` button) and look for the "Administration" menu item and its
  `href`.
- `frontend/projects/admin/src/app/stats-page.spec.ts`: "sends a delegate to the Overview" redirects to
  the Overview, which is then rendered with the test's `AdminApi` stub; the constructor's new
  `applications()` call would throw on that stub ("not a function"). The stub gains
  `applications: vi.fn(async () => [])`. (No other spec renders the Overview: `sidebar.spec.ts` uses an
  empty route table.)
- `frontend/projects/admin/src/app/user-menu.spec.ts` (the kit menu's test): it sets only `profileHref`, so its expected items (`My profile`, `Dark mode`, `Sign out`) stay.
- `frontend/projects/profile/src/app/apps.spec.ts` and the Go test of `Applications`
  (`backend/internal/oidc/gate_test.go`, which compares client ids only): entries without a logo are
  unchanged (`omitempty`), so they pass as they are.

## Risks / Trade-offs

- **Dark logos on the dark theme.** A client's logo was uploaded for its sign-in page, typically light.
  On the dark colour theme a dark wordmark may be faint. Accepted: the sign-in page has the same issue,
  and a per-theme logo is a theming feature, not this change's.
- **N settings reads per list** (Decision 3): bounded by the user's applications, once per page load.
- **The admin API grows by one read-only route.** It reveals to the caller only their own My apps list.
