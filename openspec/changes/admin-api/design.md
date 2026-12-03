## Context

What exists on `main` after `foundation`, `directory`, `login`, `access-control`, `profile`, `mfa` and
`oidc`:

- **The directory** (`backend/internal/directory`): folders, users, groups and clients, each in a folder;
  every folder has a *materialized path*, the ids from the root down (`/00000000-…-0001/<staff-id>/`), so
  "everything below `staff`" is a prefix match. `directory.Locate(tx, id)` finds any object and returns its
  kind, name and path; a leaf's path is its folder's path plus its own id (`LeafPath`). The service has
  every write the admin needs (`CreateFolder`, `UpdateUser`, `DeleteGroup`, `Move`, `AddMember`,
  `CreateClient`, `RotateClientSecret`, `SetClientGroups`, `SetAvatar`/`RemoveAvatar`, …), each in one
  transaction with its audit event (`audit_events`: `occurred_at`, `actor_id`, `actor_name`, `action`,
  `target_id`, `target_kind`, `related_id`, JSON `detail`; indexed by target, by related object and by
  time). **No function checks permissions**: the directory trusts its caller.
- **Access control** (`backend/internal/access`): `Can(ctx, user, permission, target)`, the batch form
  `Effective(ctx, user, paths)` (one query for a whole listing), `Entries(ctx, target)` (every entry that
  applies to an object, inherited ones marked), `Grant` and `Revoke` (which enforce the grant rule
  themselves), `CanUpdateUser` and `CanChangeAvatar` (the self-service rule: alice may change her own
  display name and avatar without any entry). Its design.md fixed what each permission *means* "so that
  `admin-api` has one reference", and the move rule (`admin` on the object, recursively for a folder, plus
  `create` on the destination), and left the per-endpoint enforcement to this change.
- **Sessions** (`backend/internal/auth`): the cookie `__Host-idp_session` (host-only, Secure, HttpOnly,
  SameSite=Lax) names a `sessions` row by the SHA-256 of its value; `auth.Session(ctx, cookie)` returns the
  valid session and its user and refreshes `last_seen_at` at most once a minute; `SessionValid(ctx, id)`
  checks one without touching it. `SendReset(ctx, userID)` emails a reset link "on behalf of an
  administrator, who never sees it" and is not called by anything yet. Second factors can be removed one
  at a time (`RemoveTOTP`, `RemovePasskey`), each audited (`user.mfa.totp.remove`,
  `user.mfa.passkey.remove`).
- **OIDC** (`backend/internal/oidc`): `grants` holds one row per sign-in of a user to a client: the code
  while fresh (60 s, single use, PKCE-bound), then the hash of the current refresh token. A sign-in
  *without* `offline_access` is **online**: it is valid only while the idp session it was made in is valid
  (`grantAlive` calls `SessionValid`) and at most 8 hours (`defaultOnlineTTL`). Signing out through
  `/oauth2/logout` deletes the session's grants (`EndSessionGrants`); a user becoming inactive deletes all
  of theirs (the `EndGrants` hook); the hourly `Maintain` purges ended ones. `grants.client_id` is a foreign
  key to `clients`. `oidc`'s design.md (Decision 18) sketched the built-in admin client for this change: a
  built-in entry consulted first by the client lookup, its grants kept under "a reserved row created by its
  migration, outside the editable directory".
- **The web layer** (`backend/internal/web`): the server-rendered pages, `/oauth2/authorize` and
  `/oauth2/logout`, the profile app under `/profile/` (served by `spa.Handler` behind `handler.gate`, which
  redirects a signed-out browser to `/login?return=<path>`), and the self-service API, registered by
  `mountAPI` with explicit `/api/me…` patterns "so that an admin API mounted at `/api/` later leaves them
  alone". Its JSON conventions (in `me.go`): `handler.api` answers 401 `{"error":"unauthenticated"}`
  without a session; `Cache-Control: no-store`; errors `{"error": code, "message": …, "field": …}`;
  `http.CrossOriginProtection` (Go's check of `Sec-Fetch-Site` and `Origin`) refuses cross-origin writes
  with 403; `decode` refuses a body that is not `application/json` with 415 and an unknown field with 400.
- **Routing** (`backend/internal/server`): one `http.ServeMux`; `server.New(sqlDB, log, mount...)` lets
  `oidc.Mount` and `web.Mount` add routes, then adds `/livez` and `/readyz`.
- **Configuration** (`backend/internal/config`): `IDP_PUBLIC_URL`, scheme and host only (checked by
  `publicURLProblems`), "the issuer; every absolute URL is built from it". `auth.Config.PublicURL` builds
  email links and the WebAuthn relying-party id; `oidc.New` takes it as the issuer.
- **Dev stack** (`development/docker-compose.yml`): the idp service gets
  `IDP_PUBLIC_URL: https://www.${BASE_DOMAIN}` and a Traefik router for `www.$BASE_DOMAIN`; DNS answers
  `*.idp.acmealias.org` with 127.0.0.1 and the wildcard certificate covers every sub-host.

The shaping proposal (`docs/proposals/idp-core/index.html`, § 1 and § 7) and its split (`changes.html`,
change 8) give this change: the admin endpoints of § 7 (cookie auth with 401, effective permissions in
every response, audit in the same transaction, search, audit listing, client endpoints, removing a user's
avatar), the rename to `IDP_BASE_URL`, `IDP_ADMIN_URL`, host routing, and the separate-host sign-in through
a built-in first-party client with authorization code + PKCE, a host-only admin cookie and RP-initiated
logout (the last one this design deviates from, Decision 7). The owner's decision of 2026-12-02 adds `admin_url` in `GET /api/me` (the field here, the link in
`admin-ui`).

Vocabulary used below, beyond the proposal's:

- **Caller**: the user an admin API request acts for. Every permission check is "does the caller hold X on
  Y".
- **Admin session**: on a separate admin host, the sign-in that the cookie `__Host-idp_admin` names. It is
  *not* a row of `sessions`; it is a grant of the built-in client (Decision 6).
- **Readable**: an object the caller holds `read` on (every permission implies `read`, so: any permission).
- **Roots**: the topmost objects the caller can reach by browsing (Decision 15).
- **Flow cookie**: a short-lived cookie `__Host-idp_admin_flow_<first 8 characters of state>` that carries
  one separate-host sign-in's `state`, PKCE code verifier and return target from its start to its
  callback. One per flow, so that several tabs signing in at once do not overwrite each other (Decision 5).

## Goals / Non-Goals

**Goals:**

- Everything `admin-ui` will show is one or two requests: a folder listing with the permission set of every
  child, an object with its attributes, members, ACL and audit trail.
- The server is the only place that decides: the admin app never re-derives a permission; it reads the set
  the server sends and the server re-checks on every request.
- A delegated administrator sees exactly the part of the directory they hold rights on, and nothing about
  the rest beyond what an object they may read shows of its relations: the names of a group's members, of
  a principal's groups, of a client's admitted groups, and (with `acl`) of the principals and targets of
  its ACL entries. No existence oracle: an id that names nothing and an id the caller cannot read get the
  same answer everywhere (Decision 8).
- Both layouts from one binary and one app build, chosen only by `IDP_ADMIN_URL`; cookies stay host-only.
- No new table, no new dependency, one new setting.

**Non-Goals:**

- **The admin app**, its build, its embedding, the `admin-ui` dev service, the dev proxy routing `/admin`
  to `ng serve`, and the profile app's "Administration" link: `admin-ui`. This change mounts `/admin/` on
  the right host with its gate (Decision 18), which answers 503 until a build exists.
- **API tokens and automation.** No bearer tokens on `/api`; automation would use a `client_credentials`
  client and a separate token-protected surface later (proposal § 7).
- **"Who holds what" over the whole directory** (every user who can, through any group or folder, do
  something on an object): that is a transitive expansion of every principal; Decision 13 answers the
  question for one named user instead.
- **Pagination** of folder listings and member lists. Folders and groups of an internal directory hold
  dozens to a few thousand entries; the audit listing, which grows without bound, is paged (Decision 17).
- **A second factor required for the admin app** (`acr=mfa` for the built-in client). Possible later as a
  setting; nothing asks for it now.
- **Auditing reads.** Only writes are audited, as everywhere in the idp.
- **Ending a user's sessions from the admin app.** Disabling the user ends every session and sign-in
  already (`login`, `oidc`); a separate "sign out everywhere" button is not in § 7.

## Decisions

### 1. Where the code lives: package `web`, files `admin*.go`

```
backend/internal/web/
  admin.go          caller lookup in both layouts, adminAPI wrapper, error mapping, object JSON
  admin_objects.go  session, children, objects, create, patch, delete, move, search, audit
  admin_members.go  members, memberships
  admin_acl.go      acl list/grant/revoke, effective
  admin_creds.go    password reset, second factors, avatar, client secret, client groups
  adminhost.go      the separate admin host: /login, /login/callback, /logout, /, its route table
```

The admin API needs exactly what `web` already has: the session lookup (`handler.lookup`), the JSON
helpers (`writeJSON`, `apiError`, `decode`, `hasType`), the error table of `apiFail`, the
cross-origin protection with a JSON deny handler, the gate in front of an app, and the notice page for a
failed sign-in. `web`'s package comment ("the user side on the base host") is widened to "every browser
facing endpoint".

*Rejected:* a package `internal/admin`. It would have to export or copy those helpers and the cookie
handling, for no separation gained: both packages would sit on the same services.

### 2. Configuration: `IDP_BASE_URL` and `IDP_ADMIN_URL`

`config.Config.PublicURL` becomes `BaseURL` (`IDP_BASE_URL`); `AdminURL` is new (`IDP_ADMIN_URL`, `""`
when unset). `publicURLProblems` is renamed `urlProblems` and checks both: absolute, scheme and host with
an optional port, `https` unless the host is `localhost` or a loopback address, no user information, path,
query, fragment or trailing slash. Then one more check for the admin URL: its host name (without port,
case-insensitive) must differ from the base URL's.

| Environment | Result |
|---|---|
| `IDP_BASE_URL=https://www.idp.acmealias.org` | one host; admin app at `https://www.idp.acmealias.org/admin/` |
| … plus `IDP_ADMIN_URL=https://admin.idp.acmealias.org` | separate admin host |
| `IDP_PUBLIC_URL=https://www.idp.acmealias.org` only | refused: `IDP_BASE_URL: required (IDP_PUBLIC_URL was renamed to IDP_BASE_URL)`, and the start-up warning names `IDP_PUBLIC_URL` as unknown |
| `IDP_BASE_URL=http://localhost:8380`, `IDP_ADMIN_URL=http://localhost:8381` | refused: `IDP_ADMIN_URL: must be on another host than IDP_BASE_URL` |
| `IDP_ADMIN_URL=https://www.idp.acmealias.org/admin` | refused: must not have a path |

The same host on another port is refused because **cookies are not isolated by port**: a browser sends
`__Host-idp_session` of `localhost:8380` to `localhost:8381` too, and the whole point of the separate host
is that it never sees the base host's cookie.

Internally `auth.Config.PublicURL` becomes `BaseURL`; `oidc.New` gets the admin URL as one more argument
(Decision 6). The start-up log line `public_url` becomes `base_url` plus `admin_url`.

*Rejected:* accepting `IDP_PUBLIC_URL` as a deprecated alias. Two names for one setting would stay
forever, and the one deployment that exists is the owner's; the refusal names the rename, which costs an
operator one edit. *Rejected:* an admin URL with a path (`https://idp.example.com/admin-ui`). It would
share the host and therefore the cookie; the one-host layout already covers "same host".

### 3. Host routing: two muxes, dispatch by `Host`

`server.New` gains the admin host name. Without it nothing changes: one mux. With it, the server builds a
second mux and a small dispatcher in front of both:

```
request ──▶ requestID ──▶ accessLog ──▶ host == admin host? ──yes──▶ admin mux
                                               │
                                               no (any other Host: www., 127.0.0.1:8380, www.idp.localhost)
                                               ▼
                                            base mux
```

The comparison takes `r.Host` without port, lower-cased, against the admin URL's host name. Health
(`/livez`, `/readyz`) is registered on both muxes. `web.Mount` returns two mount functions instead of one:
`Base` and `Admin` (nil in the one-host layout, where `Base` registers the admin routes itself).

What each host serves:

| Path | One host (`IDP_BASE_URL` only) | Separate: base host | Separate: admin host |
|---|---|---|---|
| `/.well-known/…`, `/oauth2/…` | ✓ | ✓ | 404 |
| `/login`, `/login/mfa`, `/login/passkey`, `/logout`, `/password/…` | ✓ sign-in pages | ✓ sign-in pages | `/login`, `/login/callback`, `/logout`: admin sign-in and sign-out (Decisions 5, 7) |
| `/`, `/account` | redirect to `/profile/` or `/login` | same | `/` redirects to `/admin/` |
| `/profile/…`, `/api/me/…` | ✓ | ✓ | 404 |
| `/api/…` (rest) | admin API, `__Host-idp_session` | 404 | admin API, `__Host-idp_admin` |
| `/admin/…` | admin app, gate → `/login?return=…` | 308 to the same path on the admin URL | admin app, gate → `/login?return=…` (the admin host's) |
| `/avatars/{id}`, `/static/…` | ✓ | ✓ | ✓ (the admin app shows avatars; the failed-sign-in notice uses the stylesheet) |
| `/livez`, `/readyz` | ✓ | ✓ | ✓ |

Routing on `Host` does not contradict "absolute URLs are never built from `Host`": the header only picks
which routes answer; every URL the binary writes still comes from configuration. A forged `Host` gains
nothing, because the cookies the browser sends are chosen by the browser, not by the header.

The admin app uses `/login?return=<path>` on its own host in both layouts and gets the right thing: the
sign-in page on one host, the OIDC flow on the admin host. Its 401 handling is therefore the profile app's,
and the app needs no configuration (one build for both layouts, as `admin-ui` requires).

*Rejected:* host-qualified patterns in one `ServeMux` (`"GET admin.idp.acmealias.org/api/…"`). Patterns
without a host would still answer on the admin host (`/login` would render the base sign-in page there),
so every base route would need a host too, and then requests by IP (`127.0.0.1:8380`) or through the
`www.idp.localhost` alias of the dev stack would match nothing. *Rejected:* leaving the split to the
reverse proxy. The binary would serve the admin API on the base host behind any proxy that is configured
differently; the guarantee belongs in the binary.

### 4. The caller in each layout

One function, `handler.caller(w, r) (*directory.User, error)`, used by every admin endpoint through the
wrapper `adminAPI` (the counterpart of `handler.api`):

- **One host**: the idp session, exactly as `/api/me` finds it (`auth.Session` on `__Host-idp_session`).
- **Admin host**: the admin session (Decision 6) on `__Host-idp_admin`; the idp session cookie is neither
  read nor set there (it would not arrive anyway).

No caller → 401 `{"error":"unauthenticated","message":"sign in first"}`, and a cookie that names nothing
valid is cleared, as `handler.lookup` does for the idp session. The actor of every write is
`directory.Actor{ID: caller.ID, Name: caller.Username}`, as for `/api/me`.

Every admin endpoint also gets: `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`,
`CrossOriginProtection` with the JSON deny handler (403 `forbidden`), and `decode` (415, unknown fields
400, at most 64 KiB). In the separate layout `admin.` and `www.` are *same-site* (same registrable domain)
but not *same-origin*; `CrossOriginProtection` refuses `Sec-Fetch-Site: same-site` as well, so a page on
the base host cannot write through the admin API either.

### 5. Separate-host sign-in: the walkthrough

alice opens `https://admin.idp.acmealias.org/admin/folders` in a browser that is signed in on `www.` but
has never been on `admin.`:

1. `GET admin…/admin/folders`: no `__Host-idp_admin` → the gate redirects to
   `/login?return=/admin/folders` (on the admin host).
2. `GET admin…/login?return=/admin/folders`: the return target is checked by the same `safeReturn` as on
   the base host, default `/admin/`. The handler makes a random `state` (32 bytes, base64url) and a code
   verifier (32 bytes, base64url), seals `{state, verifier, return}` with the key encryption key
   (`kek.Seal`, purpose `idp/admin-flow`, 10 minutes) into `__Host-idp_admin_flow_<first 8 characters of
   state>` (host-only, Secure, HttpOnly, SameSite=Lax, `Max-Age=600`), and redirects to
   ```
   https://www.idp.acmealias.org/oauth2/authorize?response_type=code&client_id=idp-admin
     &redirect_uri=https%3A%2F%2Fadmin.idp.acmealias.org%2Flogin%2Fcallback&scope=openid
     &state=…&code_challenge=<S256 of the verifier>&code_challenge_method=S256
   ```
3. On `www.` the ordinary `/oauth2/authorize` runs with the built-in client (Decision 6). alice's session
   is valid, the client is open, so a code is issued at once and the browser is sent to
   `https://admin.idp.acmealias.org/login/callback?code=…&iss=https%3A%2F%2Fwww.idp.acmealias.org&state=…`.
   Had she not been signed in, `/login` on `www.` would have come in between, with passkeys and second
   factors as usual, returning to the authorize request.
4. `GET admin…/login/callback`: the flow cookie named by the first 8 characters of the `state` parameter
   must exist and open, its sealed `state` must equal the whole parameter, `iss` must equal the issuer. Then `oidc.Service.AdminSignIn(ctx, code, verifier)` exchanges the code **inside
   the binary** (Decision 6) and returns the admin session's cookie value. The handler sets
   `__Host-idp_admin` (host-only, `Path=/`, Secure, HttpOnly, SameSite=Lax, no `Max-Age`: it ends with the
   browser, and the server ends it earlier), clears the flow cookie and redirects (303) to `/admin/folders`.

A callback that fails (no or expired flow cookie, wrong `state` or `iss`, an `error=` parameter, a code the
exchange refuses) sets nothing and answers 400 with the notice page "Signing in to the administration
failed." and a link "Try again" to `/login?return=/admin/`. *Rejected:* restarting the flow automatically:
a browser that drops cookies would loop forever between the two hosts.

**Why one cookie per flow.** After the 8-hour admin session ends, a browser with three admin tabs open
(or a session restore) answers three 401s at once and starts three flows. With a single
`__Host-idp_admin_flow` cookie each start would overwrite the previous one, and two of the three callbacks
would fail with the notice page, routinely. Keying the cookie by the `state` prefix lets each callback
find its own flow; the 8-character prefix only picks the cookie (the full `state` is still compared), and
stale flow cookies disappear after their 10 minutes. *Rejected:* a sealed list of pending flows in one
cookie: concurrent starts would still race on writing the list.

*Rejected for the exchange:* calling the own `POST /oauth2/token` over HTTP. The binary would need its
own public URL to be reachable from inside (in the dev container `www.idp.acmealias.org` resolves to
127.0.0.1, the container itself, not Traefik), a client secret for itself, and token parsing for a result
it could compute directly. The browser legs (steps 2–4) are the standard flow; only the back channel is a
function call. *Rejected:* an ID token and `nonce`. The ID token exists to tell a *remote* client who
signed in, signed so it can be trusted; here the binary reads the grant row it just wrote.

*Rejected:* a shared cookie domain (`Domain=idp.acmealias.org`, the proposal's own rejection: it hands the
session to every sibling host). *Rejected:* a home-made hand-off ("`www.` redirects to `admin.` with a
one-time token"). It would be exactly the code flow without PKCE, `state` and the reviewed code paths.

### 6. The built-in admin client and its sessions: grants under a reserved row

**The client.** When `IDP_ADMIN_URL` is set, `oidc.Service` holds a `directory.Client` built in Go:

| Field | Value |
|---|---|
| `ID` | `00000000-0000-0000-0000-000000000002` (`directory.AdminClientID`) |
| `Slug` (client id) | `idp-admin` |
| `Name` | `Administration` |
| `Confidential` | false (public: it has no secret, it never meets the token endpoint) |
| `Restricted` | false (open: every active user may sign in; what they see is the ACLs' business) |
| `RedirectURIs` | `[<admin URL>/login/callback]` |
| `PostLogoutURIs` | none (sign-out does not use `/oauth2/logout`, Decision 7) |
| `GrantTypes` | `authorization_code` |
| lifetimes | the defaults: online sign-in at most 8 hours |

A new `oidc.Service.Client(ctx, clientID)` returns it for `idp-admin` and asks `directory.ClientBySlug`
otherwise. Only `Authorize` uses it; the token, revocation, introspection and logout endpoints keep
calling `directory.ClientBySlug` and therefore never find it: `idp-admin` at `/oauth2/token` is
`invalid_client`, like any unknown client. Without `IDP_ADMIN_URL` there is no built-in client, and
`/oauth2/authorize?client_id=idp-admin` is the "invalid sign-in link" page.

**The reserved row.** Its sign-ins are rows of `grants`, whose `client_id` is a foreign key to `clients`.
Migration `00008_admin_client` therefore inserts one row into `clients` with that id, `slug = 'idp-admin'`,
in the root folder, with empty URI lists and `grant_types = 'authorization_code'` (Decision 20). Its
columns are never read: the Go definition above is the client. The directory hides the row: `Locate`,
`kind`, `Client` and `ClientBySlug` answer `ErrNotFound` for its id, and the new listing and search queries
exclude it. So no endpoint can list, read, edit, move, delete, grant on or rotate it, and creating a
directory client `idp-admin` fails on the unique `slug` as "conflict on `client_id`".

**The admin session is a grant.** `AdminSignIn(ctx, code, verifier)` applies the checks of
`exchangeCode` (code known, unused, younger than 60 s, issued to the built-in client for its redirect
URI, verifier matching the challenge; a failure deletes the grant) and the gate (`grantAlive`: user
active, idp session valid). Instead of tokens it makes a cookie value with the refresh-token format
(`newRefreshToken`: base64url of the grant id and 32 random bytes) and stores its SHA-256 in
`refresh_hash`, in the same conditional `UPDATE` that consumes the code. `AdminSession(ctx, cookie)`
reverses it on every request: the grant id from the value, the row by primary key, the hash compared in
constant time, `client_id` the built-in one, `expires_at` in the future, then `grantAlive`'s two checks
(the gate through `Admitted`, and the idp session through `UseSession` instead of `SessionValid`, see
below). It returns the user.

What the reuse buys, with nothing new to write:

| Event | Effect on the admin session | Through |
|---|---|---|
| alice signs out on `www.` (`/logout` or `/oauth2/logout`) | ends at once | `EndSessionGrants` deletes the session's grants; the online check fails |
| alice signs out on `admin.` (`POST /logout`) | ends at once, and so does the idp session | `auth.Logout` of the grant's session (Decision 7) |
| alice's idp session idles out or reaches its maximum age | ends | `grantAlive` → `SessionValid` |
| 8 hours after the admin sign-in | ends; the next 401 runs the flow again, silently if the idp session lives | the grant's `expires_at` (online lifetime) |
| alice is disabled, expires or is deleted | ends for good | `EndGrants` hook; `ON DELETE CASCADE` |
| alice signs in again as herself on `www.` | survives | the `SessionRotated` hook moves her grants to the new session |
| ended admin sessions | deleted | the hourly `Maintain` purge |

**Use keeps the idp session alive.** `SessionValid` deliberately does not touch `last_seen_at` ("a
background check is not the user being active"). On the admin host the check *is* the user being active:
alice working for three hours in the admin app, with `IDP_SESSION_IDLE_TIMEOUT=1h` and the base host in a
background tab, must not be signed out. `AdminSession` therefore calls a new `auth.UseSession(ctx, id)`,
`SessionValid` plus the once-a-minute `last_seen_at` update that `auth.Session` does.

The cookie is not rotated per request: parallel API calls from the app would race each other, and the
value never leaves the admin host's cookie jar. (A refresh token is rotated because it travels to a
client's server and its logs.)

*Rejected:* a table `admin_sessions`. It would repeat the code issue, the single use, PKCE, the binding to
the idp session, the cascade on user deletion and the purge, all of which `grants` already has and has
tests for. *Rejected:* making `grants.client_id` nullable. Dropping a foreign key is a table rebuild on
SQLite, and "a grant without a client" would be a special case in every query. *Rejected:* a real,
visible directory client `idp-admin`. Its redirect URI comes from `IDP_ADMIN_URL`, which an edit in the
admin app could contradict, and deleting it would lock every administrator out of the admin host; the
owner's decision says "not a directory object". *Rejected:* sealed, stateless codes for the built-in
client (`kek.Seal` of the session id, user and challenge). They cannot be single-use without storing
something, and the admin session would still need a row to die with the idp session. *Rejected:* a row in
`sessions` for the admin host. It would not end when the idp session ends, and it would show up in the
user's session list as a second browser.

### 7. Separate-host sign-out: the admin host ends the idp session by id

The admin app's "Sign out" links to `/logout` on its own host, as the profile app does on the base host.
On the admin host:

- `GET /logout` renders the same confirmation page as the base host ("Sign out?", one button), whose form
  posts to `/logout` on the admin host. It ends nothing: a GET that ended a session could be triggered by
  any page (`<img src="https://admin…/logout">`).
- `POST /logout` is behind `CrossOriginProtection`, like every admin write (the form is same-origin, so
  `Sec-Fetch-Site: same-origin` passes; a form on `www.` or elsewhere is refused). It looks the admin
  session up (`oidc.AdminSession`, which knows the grant's `session_id`), calls `auth.Logout(ctx,
  sessionID)` (what the base host's `POST /logout` calls: it ends the idp session and, through
  `EndSessionGrants`, every online sign-in made in it, the admin session among them), clears
  `__Host-idp_admin` and redirects (303) to `/admin/`. The gate there starts the sign-in flow, which ends
  on `www.`'s sign-in page, and after signing in again alice is back in the admin app. A cookie that names
  no valid admin session is just cleared before the same redirect.

Walkthrough with alice's two cookies:

| Before | After `POST admin…/logout` |
|---|---|
| `www.`: `__Host-idp_session` → session S | cookie still in the jar, names an ended session; the next request on `www.` clears it (`handler.lookup`) |
| `admin.`: `__Host-idp_admin` → grant G (bound to S) | cleared; G deleted with S |
| other apps' online sign-ins made in S | ended, as on any sign-out |

**Deviation from the shaping proposal.** `docs/proposals/idp-core/index.html` § 7 says "Logout ends the
admin session and goes through RP-initiated logout". This design does the first and not the second, on
purpose:

- RP-initiated logout ends whatever session the *base host's cookie* names. If that cookie is gone
  (cleared for `www.` only, evicted) while session S is still valid, `/oauth2/logout` sees no session and
  redirects straight back: the admin session survives an explicit sign-out, and because every admin
  request calls `UseSession` (Decision 6), S is kept from idling out until `IDP_SESSION_MAX_AGE`. The
  admin host knows S by id from the grant, so it needs no cookie it cannot see.
- `/oauth2/logout` without `id_token_hint` asks for confirmation (Decision 5 issues no ID token). Going
  through it would mean a confirmation the admin host cannot skip, and cancelling it would leave both
  sessions alive although the user asked to sign out.
- Ending a session by id is not new: the profile app's session list does it (`auth.EndSession`), and the
  base host has always learned of such an end through a cookie that suddenly names nothing.

With RP-initiated logout gone from this path, the built-in client needs no post-logout redirect URI and
`/oauth2/logout` treats `idp-admin` as unknown (Decision 6).

*Rejected:* redirecting to the base host's `/oauth2/logout` (the previous version of this design, and the
proposal's wording), for the reasons above. *Rejected:* `POST /logout` ending only the admin grant and then
redirecting to `/oauth2/logout`: two confirmations in a row, and the cookie gap above would still leave S
alive and kept awake. *Rejected:* ending only the admin session and leaving S alone. "Sign out" in an app
of the idp itself means signing out of the idp; the profile app's sign-out does the same.

### 8. Visibility: unreadable is nonexistent

- An object named **in the URL** that the caller cannot `read` is answered **404 `not_found`**, exactly as
  an id that names nothing. carol, who administers `staff/engineering`, asking for
  `GET /api/objects/<id of the root folder>` gets the same 404 as for a random UUID.
- An object the caller **can** read, but without the permission the operation needs: **403
  `forbidden`**. carol deleting alice with `credentials` but not `delete`: 403.
- An object named **in the body** (the destination of a move, a new member, an ACL principal, an admitted
  group) that is missing, unreadable, or lacks the needed permission: **403 `forbidden`**, one answer for
  all three. (`access.Grant` already answers this way, Decision 7 of access-control: "missing and unreadable
  look the same".) A distinct 404 for the body would make every body field an existence oracle.
- An object named **in the query string** (`effective?user=`, `audit?object=`) follows the body rule:
  **403**, whether it is missing, unreadable or lacks the permission. The path rule's 404 exists because a
  URL names *the* resource; a query parameter is an argument to it, like a body field. A value that is not
  well-formed (not a UUID, `q` outside 2 to 100 characters, `limit` outside 1 to 200, a `before` that names
  no event) is **400 `bad_request`** naming the parameter: that says nothing about any object.
- Listings, search and member lists contain only readable objects, except where the listed thing is part
  of an object the caller may read. `access-control`'s table says `read` means "see the object, its
  attributes, members and memberships", and `acl` means "view the ACL entries". So:

  | Shown with … on X | Lists objects the caller may not otherwise read |
  |---|---|
  | `read` on a group | its direct members (id, kind, name) |
  | `read` on a user or group | its direct memberships and every group reached through nesting (id, name) |
  | `read` on a client | its admitted groups (id, name), an attribute of the client |
  | `acl` on an object | the principals of the entries applying to it, and the folders inherited ones target |

  These are named in the Visibility requirement as its exceptions, and the Goal says so.
- **The audit trail of an object is filtered** (Decision 17): its events name other objects in `target`,
  `related_id` and `detail`, and a grant event can name a target the caller has no relation to at all.
- **A fresh object may come back without permissions.** Creating needs only `create` on the folder. A
  caller whose `create` is non-recursive gets 201 with the object they sent and `permissions: []`: a
  non-recursive entry applies to the folder itself, not to what is in it, so the new object is not
  readable to them, and the next `GET` of it is 404. This is intended: a non-recursive `create` is a drop
  box ("may put users here"), and the answer says only what the caller just wrote. The admin app offers
  the follow-up actions (password reset, Decision 11) only when `permissions` contains the one they need.
  Whoever should also manage what they create gets `create` recursively (which makes everything in the
  folder readable) or alongside other recursive rights; the deployment README's delegation advice says so.

*Considered and rejected (Visibility exceptions):* filtering memberships and admitted groups down to
readable groups. It would contradict `access-control`'s meaning of `read` ("members and memberships"), make
alice's membership list differ per viewer in a way the viewer cannot see, and break `PUT` of admitted
groups (a caller who does not see an admitted group would silently drop it). The names of groups one's
readable users are in are the kind of relation `read` is defined to show.

### 9. Which operation needs which permission

From access-control's design.md Decision 2 (the meanings) and its move rule, mapped onto endpoints:

| Endpoint | Needs |
|---|---|
| `GET /api/objects/{id}`, `GET /api/folders/{id}/children`, `GET /api/groups/{id}/members`, `GET /api/principals/{id}/memberships`, `GET /api/audit?object={id}` | `read` on the object |
| `PATCH /api/objects/{id}` | `write` on it; for a user through `access.CanUpdateUser` (own display name, given and family name need nothing) |
| `PUT /api/clients/{id}/groups` | `write` on the client and `read` on every group it adds (one already admitted may be kept or dropped without it) |
| `POST /api/folders/{id}/{kind}` | `create` on the folder |
| `DELETE /api/objects/{id}` | `delete` on it |
| `POST /api/objects/{id}/move` | `admin` on it, held recursively when it is a folder, and `create` on the destination (`access.CanMove`) |
| `POST /api/groups/{id}/members` | `members` on the group and `read` on the member |
| `DELETE /api/groups/{id}/members/{member}` | `members` on the group |
| `GET /api/objects/{id}/acl`, `GET /api/objects/{id}/effective?user=` | `acl` on the object (and `read` on that user, unless it is the caller; else 403 by the query rule) |
| `POST /api/objects/{id}/acl`, `DELETE /api/objects/{id}/acl/{entry}` | `read` on the object, then `access.Grant` / `access.Revoke`'s own rule |
| `POST /api/users/{id}/password-reset`, `DELETE /api/users/{id}/mfa` | `credentials` on the user |
| `DELETE /api/users/{id}/avatar` | `access.CanChangeAvatar` (`write`, or being that user) |
| `POST /api/clients/{id}/secret` | `credentials` on the client |
| `GET /api/audit` without `object` | `admin` held recursively on the root folder |
| `GET /api/session`, `GET /api/search` | a caller; results filtered to readable objects |

Three consequences worth stating, all inherent in the meanings, recorded so nobody mistakes them for bugs:

- **`members` on a group is as strong as the group.** bob holding `members` on `admins` can add himself and
  then holds whatever `admins` holds. The grant rule ("nobody hands out more than they hold") governs ACL
  entries, not memberships. Delegate `members` only on groups whose rights the delegate may have.
- **`write` + `credentials` on a user is acting as that user** (access-control's design.md): change the
  email, send the reset, set the password.
- **`create` in a folder hands out whatever that folder and its ancestors hold as principals.** A folder
  is a principal for every user below it (access-control). Whoever holds `create` on `staff/engineering`
  can create a user `mallory` with an email they control there, use the public `/password/forgot` to set
  its password, and sign in as a user holding every right granted to `staff/engineering`, `staff` and the
  root folder as principals. A move (`admin` on a user plus `create` on the destination) does the same
  with an existing user. access-control's design records this; the API now makes it one request, so the
  deployment README's delegation advice names it: grant folders as principals only rights that everyone
  who may create in them may have.

*Rejected:* requiring `read` on the member to *remove* it. A member one cannot read should still be
removable by whoever runs the group; it is listed (Decision 8) and removing it hands out nothing. The same
reasoning applies to a client's admitted groups: `PUT` needs `read` only on the groups it adds, so the
caller can send back the current set, unreadable groups included, unchanged, or drop one, but not admit a
group they cannot see.

The checks run before the service call, not in its transaction: between `Can` and `UpdateUser` a
concurrent move or revoke could change the answer for a few milliseconds. `access-control` already allows
membership and tree changes 5 seconds to take effect; grants and revokes, where it matters most, decide
inside their own transaction (`access.Grant`).

### 10. Objects in JSON

Every object in every response has the common fields, then its kind's:

```json
{
  "id": "0193a4c2-…", "kind": "user", "name": "alice",
  "folder_id": "0193a4b0-…",
  "permissions": ["credentials", "read"],
  "created_at": "2026-12-03T09:14:02.123456Z", "updated_at": "2026-12-03T09:14:02.123456Z",
  "username": "alice", "email": "alice@example.org", "display_name": "Alice Smith",
  "given_name": "Alice", "family_name": "Smith", "enabled": true, "expires_at": null, "active": true,
  "avatar_url": "/avatars/0193a4c2-…?v=1a2b3c4d", "second_factor": true
}
```

| Kind | `name` | Kind fields |
|---|---|---|
| `folder` | its name (`/` for the root) | — (`folder_id` is `null` for the root) |
| `user` | username | `username`, `email`, `display_name`, `given_name`, `family_name`, `enabled`, `expires_at`, `active`, `avatar_url`, `second_factor` |
| `group` | name | `name`, `description` |
| `client` | client id | `client_id`, `display_name` (the client's name), `confidential`, `restricted`, `redirect_uris`, `post_logout_redirect_uris`, `grant_types`, `launch_url`, `groups_claim`, `groups_format`, `access_token_ttl`, `online_ttl`, `offline_idle_ttl`, `offline_max_ttl` (`null`: default), `admitted_groups` (`[{id, name}]`) |

`permissions` is the caller's effective set, from one `access.Effective` call per response (a listing of
200 children is one query for the permissions, not 200). The single-object answer (`GET`, and the answer of
every `PATCH`, `POST …/move` and create) also carries `path`: the readable ancestors from the root down,
`[{"id": …, "name": "/"}, {"id": …, "name": "staff"}]`, ancestors the caller cannot read left out. The
admin app needs it for a breadcrumb and to open the tree at a deep link.

Field names are the snake_case of the Go fields; the client's `name` is `display_name` in JSON because
`name` is the common field (the client id). A create body for a client uses the same names; a client's
`secret` appears once, in the answer to its creation or rotation, beside the object.

`second_factor` says whether the user has a TOTP secret or a passkey (`auth.HasSecondFactor`), so the app
can offer "Remove second factors" only when there is something to remove.

### 11. Browsing and writing

- `GET /api/folders/{id}/children`: `{"items": [objects…]}`, folders first, then users, groups and
  clients, each by name (`name_key`, `username_key`, `slug`), readable ones only. A new
  `directory.List(ctx, folderID)` returns the four kinds in four queries; the built-in row is excluded.
- `GET /api/objects/{id}`: one object, with `path`.
- `POST /api/folders/{id}/folders|users|groups|clients`: the kind's create function; 201 with the object
  (and `secret` for a confidential client). A new user has no password; the app follows up with
  `password-reset`, which then sends the set-password email (Decision 14), when the answer's
  `permissions` contain `credentials` (Decision 8: a non-recursive `create` gives none).
- `PATCH /api/objects/{id}`: the body is decoded, with unknown fields refused, into a **wire struct** of
  the object's kind defined in `web` (`userPatchJSON`, `groupPatchJSON`, `clientPatchJSON`,
  `folderPatchJSON`), then mapped onto the directory's patch type. A field of another kind is thus an
  unknown field (400). The directory's patch types cannot be decoded into directly, for two reasons:

  - They have no `json` tags, so `display_name` would not match `DisplayName` and would be refused as
    unknown.
  - Their clearable fields are double pointers (`UserPatch.ExpiresAt **time.Time`, `ClientPatch.OnlineTTL
    **int`, …): a pointer to nil means "clear". `encoding/json` decodes JSON `null` into a pointer field as
    nil, the same as an absent field, so `{"expires_at": null}` ("never expires") and `{"online_ttl":
    null}` ("the default") would silently change nothing.

  The wire structs therefore use a small generic `optional[T]` (`set bool; value *T`, with an
  `UnmarshalJSON` that is only called when the key is present, so it records `set = true`, and leaves
  `value` nil for `null`) for every clearable field, and plain pointers for the rest:

  | JSON body | `optional` | Directory patch |
  |---|---|---|
  | `{}` | `set=false` | `ExpiresAt == nil` (unchanged) |
  | `{"expires_at": null}` | `set=true, value=nil` | `ExpiresAt == &nilTime` (never expires) |
  | `{"expires_at": "2027-01-01T00:00:00Z"}` | `set=true, value=&t` | `ExpiresAt == &&t` |

  Field names: a user's `username`, `email`, `display_name`, `given_name`, `family_name`, `enabled`,
  `expires_at`; a group's `name`, `description`; a folder's `name`; a client's `display_name` (→
  `ClientPatch.Name`), `client_id` (→ `Slug`; may only repeat the current value, the directory refuses a
  change naming `client_id`), `confidential` (→ `Confidential`, same rule), `restricted`, `redirect_uris`
  (→ `RedirectURIs`), `post_logout_redirect_uris` (→ `PostLogoutURIs`), `grant_types`, `launch_url`,
  `groups_claim`, `groups_format`, `access_token_ttl`, `online_ttl`, `offline_idle_ttl`, `offline_max_ttl`
  (the four TTLs `optional[int]`). These are the names the object JSON uses (Decision 10), so the app can
  send back what it read. The create bodies use the same names, through the same wire structs' create
  counterparts.

  *Rejected:* adding `json` tags and a custom `UnmarshalJSON` to the directory's patch types. The
  directory is a Go API used by `oidc`, `auth` and tests; its wire format belongs to the layer that owns
  HTTP, and the JSON names (`display_name` for a client's `Name`) are an HTTP decision. *Rejected:*
  decoding clearable fields as `json.RawMessage`: the same presence test, but every field then needs its
  own second decode and error mapping.
- `DELETE /api/objects/{id}`: 204.
- `POST /api/objects/{id}/move` with `{"folder_id": …}`: 200 with the moved object.

Errors, extending `apiFail`'s table:

| From | Status | `error` |
|---|---|---|
| `directory.InvalidError` | 422 | `invalid`, with `field` |
| `directory.ConflictError` | 409 | `conflict`, with `field` |
| `directory.ErrNotEmpty` | 409 | `not_empty` |
| `directory.ErrRoot` | 409 | `root` |
| `directory.ErrTooDeep` | 422 | `too_deep` |
| `directory.ErrCycle` | 409 | `cycle` |
| `access.ErrForbidden`, a failed check | 403 | `forbidden` |
| `directory.ErrNotFound`, unreadable | 404 | `not_found` |
| bad JSON, unknown field, bad UUID in the path | 400 | `bad_request` |

### 12. Memberships

- `GET /api/groups/{id}/members`: `{"items": [{"member": {id, kind, name}, "expires_at": …, "note": …}]}`,
  direct members only, expired ones absent (the directory's rule).
- `POST /api/groups/{id}/members` with `{"member_id", "expires_at", "note"}`: `directory.AddMember`, which
  replaces expiry and note for an existing member and refuses a cycle (409 `cycle`). 204.
- `DELETE /api/groups/{id}/members/{member}`: 204; a member that is not in the group: 404.
- `GET /api/principals/{id}/memberships` (a user or a group): `{"direct": [{"group": {id, name},
  "expires_at", "note"}], "all": [{id, name}]}`: the direct memberships with their attributes, and every
  group reached through nesting (`directory.GroupsOf`), so the app can show "alice is in `wiki-editors`
  through `engineering-leads`" without a second request. Neither list is filtered by `read` on the
  groups: memberships are what `read` on a principal shows (Decision 8).

Two small directory functions return the direct memberships with expiry and note, from either side
(`Memberships(ctx, groupID)`, `MembershipsOf(ctx, memberID)`): `Members` and `GroupsOf` return objects,
not membership rows.

### 13. ACLs and "why does alice hold this?"

- `GET /api/objects/{id}/acl`: `access.Entries`, each as `{"id", "permission", "recursive", "inherited",
  "principal": {id, kind, name}, "target": {id, name}}`, from the root down. Names are resolved with one
  `Locate` per distinct principal and target (a handful per object).
- `POST /api/objects/{id}/acl` with `{"principal_id", "permission", "recursive"}`: `access.Grant`, 201
  with the entry. An unknown permission is 422 naming `permission`.
- `DELETE /api/objects/{id}/acl/{entry}`: `access.Revoke`; an entry that does not target this object is
  404 (an inherited entry is revoked on the folder it targets).
- `GET /api/objects/{id}/effective?user={id}` (default: the caller): `{"permissions": [...], "entries":
  [entries as above]}`: the user's effective set on the object and the applying entries that come from the
  user's principals. A new `access.EntriesFor(ctx, userID, targetID)` is `Entries` filtered to the user's
  principal set, the answer access-control's design.md gave to "why may carol do this?".

*Rejected:* "everyone who holds anything here" (proposal: "who holds what, and through which entry") as a
full expansion. A recursive `read` on the root for the folder `staff` would list every user below `staff`,
every group they are in, through nesting: thousands of rows, computed on each view. The ACL tab shows the
entries (who was *granted* what); this endpoint answers the follow-up question for one person.

### 14. User and client credentials

- `POST /api/users/{id}/password-reset`: `auth.SendReset(ctx, actor, userID)`; 202 `{}`. An inactive user
  is refused with 409 `inactive` (the link would be refused anyway). `SendReset` now takes the actor and,
  **before** queuing the email, records `user.password.reset.request` (actor: the administrator, target:
  the user, detail empty: never a token or link) in its own short transaction. The email itself is sent
  asynchronously by `mailer.Go`, which writes `password_resets` in a later transaction, so the event cannot
  share that transaction; recording the *request* synchronously is what the audit needs: without it, an
  administrator holding `credentials` (or `write` + `credentials`, "acting as that user", Decision 9) could
  trigger a reset and the trail would show only the later `user.password.set via=reset` with the user as
  actor. The event is recorded also when the minute rule then swallows the email: it records who asked,
  not what was delivered. `SendReset` now picks the template: a user without a
  password hash gets the set-password text (`mail.SetPassword`, as the bootstrap administrator does),
  others the reset text. The minute rule (one email per user per minute, whoever asks) is unchanged; the
  answer is the same whether or not the minute rule swallowed the email, since delivery is never confirmed.
- `DELETE /api/users/{id}/mfa`: a new `auth.RemoveSecondFactors(ctx, actor, userID)`: in one transaction
  (with the user's row locked, as factor changes already do) delete the TOTP secret, every passkey and the
  recovery codes, recording `user.mfa.totp.remove` and one `user.mfa.passkey.remove` per passkey with the
  administrator as actor, the same events as when the user removes them. 204, also when there was nothing.
  Her sessions stay: an administrator who suspects a stolen device disables the account instead, which
  ends everything.
- `DELETE /api/users/{id}/avatar`: `directory.RemoveAvatar`; 204.
- `POST /api/clients/{id}/secret`: `directory.RotateClientSecret`; 200 `{"secret": "…"}`. A public client
  is 409 `public_client`.
- `PUT /api/clients/{id}/groups` with `{"group_ids": [...]}`: `directory.SetClientGroups`, 200 with the
  client object. `read` is checked only on ids not currently admitted (Decision 9); a group already
  admitted that the caller cannot read stays when its id is sent back and goes when it is left out. Open or restricted stays a separate `PATCH` field (`restricted`), as the gate defines.

*Rejected:* setting admitted groups inside `PATCH` of the client. `UpdateClient` and `SetClientGroups` are
separate transactions with separate audit events, and the permission differs (`read` on each group).

### 15. `GET /api/session`, roots and `admin_url`

```json
{
  "user": {"id": "…", "username": "carol", "display_name": "Carol", "avatar_url": null},
  "roots": [ {object: the folder staff/engineering, with permissions}, {object: the group wiki-editors} ],
  "profile_url": "https://www.idp.acmealias.org/profile/"
}
```

**Roots** are where the admin app's tree starts. A new `access.Roots(ctx, userID)` reads the entries of
the caller's principals (`target_id`, `target_path`, `inherit`), drops every target that lies below the
target of one of those entries that is recursive (it is reachable by browsing from there), and returns
the rest. Example: carol holds a recursive `credentials` on `/staff/engineering` and a non-recursive
`members` on the group `wiki-editors` in `/apps/wiki`: both are roots. The bootstrap administrator, whose
group `admins` holds `admin` recursively on the root folder, has one root: `/`. A target below a
*non-recursive* entry stays a root, because a non-recursive entry on a folder does not make its children
readable, so browsing could not reach it.

`profile_url` is absolute (`IDP_BASE_URL` + `/profile/`), so the admin app can link back in either layout.

**`admin_url`** in `GET /api/me`: present when `access.Roots` is not empty (the caller holds at least one
entry through any principal), `IDP_ADMIN_URL + "/admin/"` or `IDP_BASE_URL + "/admin/"`. It is a
convenience, not a guard: someone without it can still open the admin app and gets an empty tree.

### 16. Search

`GET /api/search?q=wiki`: `{"items": [objects…]}`, at most 50, readable only. `q` is 2 to 100 characters
(else 400 `bad_request` naming `q`);
it is folded with `db.Key` (the case and Unicode folding the unique keys use) and matched as a substring,
with `%`, `_` and the escape character escaped and an explicit `ESCAPE` clause (the default escape differs
between SQLite and the others), against `folders.name_key`, `users.username_key` and `users.email_key`,
`user_groups.name_key`, and `clients.slug`. Each kind is queried with a limit of 200 ordered by its key,
then the union is filtered through one `access.Effective` call and cut to 50.

A delegated administrator may thus see fewer than 50 results although more readable ones exist further
down the 200: acceptable for a search box ("refine your query"), and it keeps the query free of ACL joins.

*Rejected:* matching display names and client names. They have no folded key column, `LOWER()` folds only
ASCII on SQLite, and the result would differ between the three databases. Usernames and emails usually
carry the name anyway. A key column for display names could be added if this proves wrong.

### 17. Audit listing

`GET /api/audit?object={id}&before={event id}&limit={n}`: `{"items": [events…], "next": "<event id>"|null}`,
newest first, `limit` 1–200 (default 50). Each event: `id`, `occurred_at`, `actor` (`{id|null, name}`),
`action`, `target` (`{id, kind}`), `related_id`, `detail` (the stored JSON object as it is; it never holds
secrets).

- With `object`: events whose `target_id` or `related_id` is the object (the two indexes
  `audit_events_target` and `audit_events_related`), needing `read` on it (403 otherwise, by the query rule
  of Decision 8). A membership event is thus found from the group and from the member, as the directory
  requires. **Each event is then filtered by its target**: it is shown only when the caller holds `acl` on
  the event's target for an `acl.*` event, and `read` for any other. The distinct targets of a page are
  located (a handful) and checked with one `access.Effective` call; a target that no longer exists is not
  readable, so its events are left out. A page may therefore hold fewer than `limit` events; `next` still
  points past the last event *read*, so paging continues.

  Why: an event names more than its object. alice's events include `acl.grant` where alice is the
  *principal* (`related_id` = alice) and the *target* is `finance`; its detail (access/grant.go `detail()`)
  carries `finance`'s name. carol, holding `read` on alice and nothing on `finance`, would learn that
  `finance` exists and what alice may do there, which neither `read` on alice nor any listing shows her.
  Membership events from the member's side name the group, which is fine (memberships are shown anyway)
  and passes the filter whenever the group is readable. The same rule also keeps `acl.*` events targeting
  the object itself from a caller who holds `read` but not `acl` on it: the entries are what `acl` shows.

  The details of an event the caller may see are returned as recorded. They can name an object the caller
  cannot read in one place: a `*.move` event names the folder an object came from. *Considered and
  rejected:* redacting details per field. Each action has its own detail shape, and a per-action redaction
  table would have to follow every new event. The former folder of an object one may read is part of that
  object's history; it is accepted and recorded here.
- Without `object`: the whole trail, needing `admin` held recursively on the root folder
  (`access.CanRecursively`). The trail mentions every object, deleted ones included, whose paths no longer
  exist to check against.
- `before` is the id of the last event of the previous page; the next page is the events strictly older
  in `(occurred_at, id)` order.

*Considered and rejected (Visibility):* adding "an object's audit events" to the Visibility exceptions
instead of filtering. It would let `read` on a user reveal the names of ACL targets the reader has no
relation to, which no meaning of `read` covers.

*Rejected:* filtering the global trail per event by `read` on its target. An event about a deleted user
has no path left to check, and locating every target of a page is a query per event.

### 18. `/admin/` on the right host

`web` mounts `GET /admin/{path...}` with `spa.Handler("admin", spa.App("admin"), gate)`: on the one host
with `handler.gate` (idp session, else `/login?return=<path>`), on the admin host with the admin-session
gate (else the admin host's `/login?return=<path>`). Until `admin-ui` builds the app into
`spa/dist/admin`, the handler answers 503 "the admin app is not built into this binary", as the platform
spec "Embedded web apps" requires. `GET /admin` (no slash) redirects to `/admin/`. On the base host of the
separate layout, `GET /admin` and `GET /admin/{path...}` answer 308 to the same path on the admin URL
(query dropped).

This puts all of "what is served where" in one change; `admin-ui` only adds the build.

### 19. Dev stack and documentation

- `development/docker-compose.yml`, service `idp`: `IDP_BASE_URL: https://www.${BASE_DOMAIN}` and
  `IDP_ADMIN_URL: https://admin.${BASE_DOMAIN}`; a second Traefik router `idp-admin` with
  `Host(\`admin.${BASE_DOMAIN}\`)` to the same service. `development/dev status` prints the admin URL.
- `docs/development.md`: the two hosts, signing in on `admin.`, and that the admin app answers 503 until
  `admin-ui`.
- `deployment/README.md`: the rename, `IDP_ADMIN_URL`, the two layouts and what the reverse proxy must
  route (both host names to the binary, **with the original `Host` header**: the binary picks the admin
  routes by `Host`, so a proxy that rewrites it to the upstream name sends admin traffic to the base
  routes, where the admin API is 404 and `/admin` redirects to itself; Traefik and nginx with
  `proxy_set_header Host $host` keep it), the admin API in one paragraph, and the removal of "until the
  `admin-api` change lands" (clients and second-factor resets now have endpoints). Delegation advice:
  `members` on a privileged group is as strong as the group; `write` + `credentials` on a user is acting as
  that user; `create` (or `admin` on a user plus `create` on the destination) in a folder hands out
  whatever that folder and its ancestors hold as principals; a non-recursive `create` lets one create but
  not manage what was created. A recovery recipe for "no administrator left" (see Risks).
  `deployment/docker-compose.example.yml`: `IDP_BASE_URL`, `IDP_ADMIN_URL` commented out.

This deviates from `changes.html`, which gives the `admin.$BASE_DOMAIN` route to `admin-ui`: without it
the separate-host sign-in, the default dev layout the owner asked for, could not be tried. `admin-ui` adds
the `/admin` routing to its `ng serve` service on that host.

### 20. Storage

Migration `00008_admin_client` in `backend/migrations/{sqlite,postgres,mysql}` (SQLite shown; PostgreSQL
`FALSE`/`TRUE` and `TIMESTAMPTZ` literals, MariaDB `0`/`1`):

```sql
-- The anchor of the built-in admin client's sign-ins (grants.client_id). Not a directory object:
-- the directory hides this row; its settings come from IDP_ADMIN_URL, never from these columns.
-- +goose Up
INSERT INTO clients (id, folder_id, slug, name, confidential, secret_hash, restricted,
                     redirect_uris, post_logout_uris, grant_types, launch_url,
                     groups_claim, groups_format, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001',
        'idp-admin', 'Administration', 0, NULL, 0, '[]', '[]', 'authorization_code', '',
        'client', 'name', '2026-01-01 00:00:00+00:00', '2026-01-01 00:00:00+00:00');
```

A database that already has a client `idp-admin` fails this migration on the unique `slug`, and the binary
refuses to start. Clients have existed only through code for one change (the dev relying party is
`dev-rp`); none is known to use that id.

### 21. Tests (basic, per the testing policy)

Through `dbtest.Each`, so on all three databases: the new directory queries (listing without the reserved
row, search folding and escaping, the audit page with `before`, direct memberships); `access.Roots` and
`CanMove`; `oidc.AdminSignIn`/`AdminSession` (happy path, single use, ends with the idp session);
`auth.RemoveSecondFactors`. Handler tests: config (rename hint, admin URL on the same host), host routing
(admin API 404 on the base host, `/api/me` 404 on the admin host, `/admin` redirect), the separate-host
flow end to end through both muxes, and one happy path plus the main refusal per endpoint group (404 for
unreadable, 403 for a missing permission), plus a `PATCH` clearing `expires_at` with `null` and the
`user.password.reset.request` event of a reset.

## Risks / Trade-offs

- [Renaming `IDP_PUBLIC_URL` breaks every existing deployment's start] → the binary refuses with a message
  that names the rename; the deployment README and the example compose file show the new name.
- [The reserved `clients` row is a hidden special case; a future directory query that forgets to exclude
  it would show the built-in client] → one constant `directory.AdminClientID`, excluded in `Locate`,
  `kind`, `Client`, `ClientBySlug` and every listing; a store test asserts that the root folder's listing and
  a search for `idp-admin` do not contain it.
- [Permission checks run outside the write's transaction] → a window of milliseconds in which a concurrent
  revoke or move is not yet seen; within access-control's own 5-second allowance for membership and tree
  changes; grants and revokes decide inside their transaction.
- [`members` on a privileged group, and `write` + `credentials` on a user, are escalations by meaning] →
  documented in the deployment README's delegation advice (place privileged users and groups only in
  folders nobody else administers).
- [Admin use now keeps the idp session from idling out, although the user never touched `www.`] →
  intended (Decision 6): it is the same person at the same browser; the idp session's maximum age
  (`IDP_SESSION_MAX_AGE`) and the admin session's 8 hours still bound both.
- [An unpaged folder or group with many thousand entries makes a large response] → acceptable for an
  internal directory; paging can be added to `children` and `members` without changing their shape
  (`next` as in the audit listing).
- [Search caps each kind at 200 before filtering by permission] → a delegated administrator may miss
  results in a huge directory; refining the query finds them.
- [One request can remove every administrator: revoking `admins`' recursive root `admin` entry,
  deleting or emptying `admins`, disabling or moving the last root administrator] → no guard in code; the
  bootstrap runs only on an empty directory, so the deployment README documents the recovery in SQL, as it
  does for an MFA lockout: re-insert the root entry for a known user,
  `INSERT INTO acl_entries (id, target_id, target_path, inherit, principal_id, principal_kind, permission,
  created_at, updated_at) VALUES ('<new uuid>', '00000000-0000-0000-0000-000000000001',
  '/00000000-0000-0000-0000-000000000001/', 1, '<user id>', 'user', 'admin', CURRENT_TIMESTAMP,
  CURRENT_TIMESTAMP);` (`TRUE` for `inherit` on PostgreSQL), with the user enabled. *Considered and
  rejected:* refusing to revoke the last recursive root `admin` entry. "Last" would have to count active
  users reachable through every principal kind and nesting, and the same lock-out follows from a delete,
  a disable, a membership removal or an expiry, each needing the same guard; one documented recipe covers
  all of them.
- [A reverse proxy that rewrites `Host` sends admin traffic to the base routes] → the README states that
  both host names must reach the binary with their `Host` header. *Considered and rejected:* a start-up
  hint; the binary cannot tell a rewritten `Host` from a request for the base host.
- [The admin host's `/login` is a different thing from the base host's `/login`] → the same path is on
  purpose (Decision 3): the app's code is layout-independent. The admin host's `/login` never shows a form.

## Migration Plan

1. Rename `IDP_PUBLIC_URL` to `IDP_BASE_URL` in the deployment's environment (same value).
2. Optionally set `IDP_ADMIN_URL` and route its host name to the binary at the reverse proxy.
3. Deploy. Migration `00008` inserts the reserved row at start.

Rollback: the previous image refuses a schema at version 8 (`backend/migrations/README.md`, "Newer schema
refused"), so rolling back means restoring the backup taken before the upgrade and the old variable name.

## Implementation notes

Small points the implementation settled, recorded so they are not mistaken for oversights:

- **Sign-out on the admin host calls `EndSessionGrants` explicitly**, then `auth.Logout`, exactly as
  `/oauth2/logout` does. `auth.Logout` only deletes the `sessions` row; the grants made in it would end
  at their next use anyway (`grantAlive` finds the session gone), but deleting them at once keeps the
  sign-out independent of that check (Decision 7 described both as one step).
- **A replayed code on `/login/callback` ends that sign-in**, as a replayed code does at the token
  endpoint (`exchangeCode` revokes the grant: "someone else may have it"). Decision 6's "a failure
  deletes the grant" covers it; a test asserts it.
- **A user created through the API is enabled unless the body says `"enabled": false`**: an absent
  field on create means the usual case, while `PATCH` leaves an absent field unchanged.
- **`GET /api/me` computes `admin_url` in every profile answer**, so `PATCH /api/me` returns it too.
- **Lists of users carry `avatar_url` and `second_factor` from two batch queries**
  (`directory.AvatarDigests`, `auth.SecondFactors`), not two queries per user.

## Open Questions

None.
