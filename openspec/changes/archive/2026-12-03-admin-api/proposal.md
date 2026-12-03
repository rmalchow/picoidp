## Why

After `oidc`, the idp has everything an administrator manages (folders, users, groups, clients, ACL
entries, memberships, the audit trail) as Go functions in `internal/directory`, `internal/access` and
`internal/auth`, and nothing an administrator can reach. Clients can be created only by Go code (the dev
relying party registers itself); a lost authenticator can be removed only in the database. The admin app
(`admin-ui`, the next change) needs a JSON surface over those functions, and every such endpoint needs the
ACL check that `access-control` defined but left to "admin-api" (its design.md, Non-Goals: "`admin-api`
will call `Can` on every request").

The owner also decided (2026-12-02) that the admin app may live on **its own host**, chosen by
configuration. That decision touches routing, configuration and sign-in, and it belongs here because the
admin API is the first thing that would move.

The words used throughout this change, each with what it means here:

- **Base host** and **base URL**: the host users sign in on, e.g. `https://www.idp.acmealias.org`. It
  serves the OIDC endpoints, the sign-in pages, the profile app (`/profile/`) and the self-service API
  (`/api/me/…`). The setting that names it is today `IDP_PUBLIC_URL`; this change renames it
  **`IDP_BASE_URL`**. It is also the **issuer**, the identifier every token names as its maker.
- **Admin host** and **admin URL**: an optional second host for the admin app and the admin API, e.g.
  `https://admin.idp.acmealias.org`, named by the new optional setting **`IDP_ADMIN_URL`**.
- **Layout**: which of the two arrangements a deployment runs. **One host** (only `IDP_BASE_URL` set): the
  admin app is `https://www.idp.acmealias.org/admin/` and its API `…/api/…`, beside everything else.
  **Separate admin host** (`IDP_ADMIN_URL` set too): the admin app and its API are served only on the
  admin host, and the base host serves neither.
- **Admin API**: every endpoint under `/api/` except `/api/me/…`. Example:
  `GET /api/folders/{id}/children` lists a folder; `POST /api/users/{id}/password-reset` emails a user a
  reset link. `/api/me/…` (from `profile`) is the **self-service API**: it acts only on the caller and
  always stays on the base host.
- **Host-only cookie**: a cookie the browser sends back only to the exact host that set it, never to a
  sibling such as `admin.` (no `Domain` attribute; the `__Host-` name prefix makes the browser enforce
  this). The idp's session cookie `__Host-idp_session` is one. Because of it, a browser signed in on
  `www.` arrives at `admin.` with no session at all.
- **Effective permissions**: the full set of permissions (`read`, `write`, `members`, `create`, `delete`,
  `credentials`, `acl`, `admin`) the caller holds on an object, computed by `access.Effective` from the
  ACL entries of every principal the caller counts as. Example: carol, who holds a recursive
  `credentials` on the folder `staff/engineering`, has `["credentials","read"]` on the user `alice`
  inside it.

## What Changes

- **The admin API**, plain JSON REST over the directory, under `/api/`:
  - `GET /api/session`: who the caller is, and the **roots**: the topmost objects the caller holds any
    entry on, where the admin app's tree starts (a delegated administrator of `apps/wiki` cannot list
    the root folder).
  - Browsing and editing: `GET /api/folders/{id}/children`; `GET|PATCH|DELETE /api/objects/{id}`;
    `POST /api/folders/{id}/{folders|users|groups|clients}`; `POST /api/objects/{id}/move`.
  - Memberships: `GET|POST /api/groups/{id}/members`, `DELETE /api/groups/{id}/members/{member}`;
    `GET /api/principals/{id}/memberships`.
  - ACLs: `GET|POST /api/objects/{id}/acl`, `DELETE /api/objects/{id}/acl/{entry}`;
    `GET /api/objects/{id}/effective?user={id}` ("what does this user hold here, and through which
    entries").
  - Credentials: `POST /api/users/{id}/password-reset`, `DELETE /api/users/{id}/mfa`,
    `DELETE /api/users/{id}/avatar`; `POST /api/clients/{id}/secret`; `PUT /api/clients/{id}/groups`
    (the client gate's admitted groups).
  - `GET /api/search?q=` and `GET /api/audit`.
  - Every object in every response carries the caller's effective permissions on it, so the admin app
    shows only the buttons the server will accept. An object the caller cannot `read` is answered
    exactly like one that does not exist (404), so the API reveals nothing about the rest of the
    directory.
  - Every endpoint checks the permission the `access-control` table assigns to it (spec "Operation
    permissions"), and every write is audited with the caller as actor, in the same transaction, by the
    existing directory, access and auth services.
- **`IDP_PUBLIC_URL` is renamed `IDP_BASE_URL`** (**BREAKING** for every deployment: the binary refuses
  to start without `IDP_BASE_URL` and says that `IDP_PUBLIC_URL` was renamed). Same value, same rules.
- **`IDP_ADMIN_URL`**, optional, same rules (scheme and host only, `https` except on localhost), and its
  host name must differ from the base URL's.
- **Host routing.** Without `IDP_ADMIN_URL` everything is served on the base host. With it, a request
  whose `Host` is the admin host gets only the admin app (`/admin/…`), the admin API, the admin sign-in
  and sign-out, avatars, the pages' static files and health; the base host no longer serves the admin
  API (404) and redirects `/admin…` to the admin host. `/profile/` and `/api/me/…` stay on the base host
  in both layouts.
- **Admin sign-in on a separate host.** The base host's cookie never reaches the admin host, so the admin
  host signs in like any application: through the idp's own OIDC authorization-code flow with PKCE,
  using a **built-in admin client** `idp-admin` that exists only while `IDP_ADMIN_URL` is set and is not
  a directory object (nobody can list, edit, move or delete it, and no consent is asked). On the callback
  the admin host sets its own host-only cookie `__Host-idp_admin`. That admin session lives exactly as
  long as the idp session it came from (at most 8 hours), so signing out on the base host signs out of
  the admin host too. Signing out in the admin app (a confirmed `POST /logout` on the admin host) ends
  the idp session the admin session came from, so it signs out of both hosts; it deliberately does not
  go through the base host's RP-initiated logout, as the shaping proposal had it (design.md Decision 7).
- **`/admin/`** is mounted on the host the layout gives it, behind a sign-in gate. Until `admin-ui` builds
  the app into the binary, it answers 503 "not built", as the profile app did before its build existed.
- **`GET /api/me` gains `admin_url`**, the admin app's absolute URL, present only when the caller holds at
  least one ACL entry through any of their principals. (The profile app's "Administration" link to it
  comes with `admin-ui`.)
- **Storage**: migration `00008_admin_client` inserts one reserved row into `clients` (fixed id
  `00000000-0000-0000-0000-000000000002`, client id `idp-admin`), the anchor the built-in client's sign-ins
  in `grants` need. No new table.
- **Dev stack**: the idp service gets `IDP_BASE_URL` and `IDP_ADMIN_URL=https://admin.$BASE_DOMAIN`, and
  Traefik routes `admin.$BASE_DOMAIN` to it, so the separate-host layout is what developers run.

## Capabilities

### New Capabilities

- `admin-api`: the admin JSON API: its conventions, the caller in each layout, the separate-host admin
  sign-in and session and the built-in admin client, visibility and effective permissions, the
  permission each operation needs, browsing, directory writes, memberships, ACLs, user and client
  credentials, search and the audit listing.

### Modified Capabilities

- `platform`: "Public URL" is renamed "Base URL" and names `IDP_BASE_URL`; new "Admin URL" and "Host
  routing"; "Absolute URLs from configuration" builds admin-host URLs from `IDP_ADMIN_URL`.
- `oidc`: "Discovery" names `IDP_BASE_URL` as the issuer.
- `authentication`: "Email delivery" names `IDP_BASE_URL` for the default sender.
- `profile`: "Own profile" gains `admin_url`.

`directory` and `access-control` are unchanged in their specs: the admin API calls their functions and
adds the HTTP rules on top (which permission each operation needs is in the `admin-api` spec, using the
meanings `access-control` fixed). The reserved client row is hidden by the directory's code, as the
`admin-api` spec's "Built-in admin client" requires.

## Impact

- New: `backend/internal/web/admin*.go` (the admin API handlers, the caller lookup in both layouts, the
  separate-host sign-in and sign-out), migration `00008_admin_client` in
  `backend/migrations/{sqlite,postgres,mysql}`.
- Changed:
  - `internal/config` (`IDP_BASE_URL`, `IDP_ADMIN_URL`, the rename hint).
  - `internal/server` (dispatch by host to a second mux).
  - `internal/web` (`Mount` returns base-host and admin-host routes; `/admin/` gate; `GET /api/me`
    `admin_url`; `/oauth2/authorize` finds the built-in client through `oidc`).
  - `internal/oidc` (the built-in client, its in-binary code exchange and the admin session on top of
    `grants`).
  - `internal/directory` (listing, search, audit queries, direct memberships with their expiry and note;
    the reserved row hidden).
  - `internal/access` (`Roots`, `CanMove`, `CanRecursively`, `EntriesFor`).
  - `internal/auth` (`RemoveSecondFactors`; `SendReset` takes the actor, records
    `user.password.reset.request`, and sends the set-password text to a user without a password).
  - `cmd/idp/main.go`, `development/docker-compose.yml`, `development/dev` (status line),
    `docs/development.md`, `deployment/README.md`, `deployment/docker-compose.example.yml`.
- No new dependency, no new table, one new setting (`IDP_ADMIN_URL`) and one renamed one.
- Not in this change: the admin app itself, its build and embedding, its dev service and the `/admin`
  route of the dev proxy to it, and the profile app's "Administration" link (`admin-ui`); API tokens for
  automation (later, through a `client_credentials` client); pagination beyond the audit listing.
