## Context

What exists on `main` after `foundation`, `directory`, `login`, `access-control`, `profile` and `mfa`:

- **The directory** (`backend/internal/directory`) is a tree of folders (`folders`, each with a
  *materialized path* such as `/00000000-…-0001/<staff-id>/<engineering-id>/`: the ids from the root down,
  so "everything below `staff`" is a prefix match) holding users (`users`) and groups (`user_groups`).
  `directory.Locate(tx, id)` finds any object and returns its kind, name and path; a user's or group's path
  is its folder's path plus its own id (`LeafPath`). Every write runs through `Service.write`, in one
  transaction with its audit event (`audit_events`), and calls the hooks `access` installs
  (`ACL.Moved`, `ACL.Deleted`) so ACL entries follow moves and disappear with their objects. Groups nest;
  `directory.GroupsOfTx(tx, userID, now)` expands a user's groups transitively, skipping expired
  memberships.
- **Access control** (`backend/internal/access`): an ACL entry grants a permission (`read`, `write`,
  `members`, `create`, `delete`, `credentials`, `acl`, `admin`) to a principal (user, group or folder) on a
  *target*, "a directory object", optionally recursively below a folder. The check works on paths only, so
  any object `Locate` can find is a valid target.
- **Sessions** (`backend/internal/auth`): the cookie `__Host-idp_session` (host-only, Secure, HttpOnly,
  SameSite=Lax) names a `sessions` row by the SHA-256 of its value. A row records `user_id`, `auth_time`
  (when the user last proved who they are), `amr` (how: `pwd`, `pwd otp mfa`, `pwd hwk mfa`, `hwk mfa`) and
  `Session.ACR()` derives the level: `mfa` when `amr` contains `mfa`, else `pwd`.
  `auth.HasSecondFactor(tx, userID)` says whether a user has a TOTP secret or a passkey. A session ends when
  idle for `IDP_SESSION_IDLE_TIMEOUT` (8 h), `IDP_SESSION_MAX_AGE` (7 d) after sign-in, or when its user
  stops being active.
- **The sign-in pages** (`backend/internal/web`): `/login` takes `?return=`, accepted by `safeReturn` only
  as a same-origin path of at most 2048 bytes (`maxReturn`), anything else becomes `/profile/`. The
  authentication spec's scenario "Own path with a query" already names `/oauth2/authorize?client_id=wiki` as
  a valid return target: this change was planned for. Pages go through `handler.page` (headers
  `Cache-Control: no-store`, `Referrer-Policy: no-referrer`, a strict Content-Security-Policy) and render
  `html/template` files; `notice.html` shows a message with an optional link, `logout.html` a sign-out
  confirmation form with the per-session CSRF token (`csrfToken(cookie)`).
- **The self-service API** (`internal/web/me.go`): explicit patterns under `/api/me`, behind
  `handler.api` (401 without a session, JSON, `no-store`), answering JSON arrays for lists
  (`GET /api/me/sessions`).
- **The profile app** (`frontend/projects/profile`): three tabs; My apps (`apps.ts`) is a placeholder
  that says "No applications yet." `GET /api/me` returns `avatar_url` as
  `/avatars/<user-id>?v=<first 8 hex of the image's SHA-256>`; `GET /avatars/{id}` serves the image to
  anyone, 404 for inactive users.
- **The key encryption key** (`backend/internal/kek`, `IDP_KEY_ENCRYPTION_KEY`, from `mfa`): one 32-byte
  key from which HKDF derives a subkey per *purpose* (`idp/totp-seed`, …); `Encrypt(purpose, plaintext,
  aad)` gives `<kid>.<base64url(nonce‖ciphertext)>`, AES-256-GCM, where `aad` (*additional authenticated
  data*) binds the ciphertext to its record so it cannot be copied into another row.
- **Migrations** go up to `00006_mfa`, under the conventions of `backend/migrations/README.md` (UUID keys
  made in Go, UTC microsecond timestamps set by Go, no SQL date functions, *consume once* by a conditional
  `UPDATE` checked through `RowsAffected`, no upserts).
- **Configuration**: `IDP_PUBLIC_URL` (scheme and host only, e.g. `https://www.idp.acmealias.org`) is the
  base of every absolute URL. `admin-api` will rename it `IDP_BASE_URL`; this change keeps the current name.
- **Dependencies**: `github.com/golang-jwt/jwt/v5` is already in `go.sum`, but only as an indirect
  dependency of `go-webauthn`.

The shaping proposal (`docs/proposals/idp-core/index.html`, § 6) and its split (`changes.html`, change 7)
give this change: tables `clients` (directory objects in folders), `client_groups`, `grants`,
`signing_keys`; discovery, authorize (PKCE, `prompt`, `max_age`, `acr`), token (code, refresh with
rotation and family revocation, client credentials), JWKS with rotation, userinfo, revoke, introspect,
RP-initiated logout; the gate re-checked at every token issue; claims by scope and a groups mode; the
`picture` claim; My applications with a launch URL; and the `dev rp` test relying party.

Vocabulary used below, each with what it stands for here (the proposal explains the basics: client,
authorization code, PKCE, the three tokens, scope, the gate):

- **Issuer**: the URL that names the provider in every token (`iss`) and under which clients find
  `/.well-known/openid-configuration`. Here exactly `IDP_PUBLIC_URL`, no trailing slash.
- **Grant**: OAuth's word for "the permission a user gave a client", here one row of the new `grants`
  table: one sign-in of one user to one client. It holds the authorization code while that is fresh, and
  then the hash of the current refresh token. Every refresh token ever issued for that sign-in belongs to
  the same grant; that set is the **token family**. *Revoking the grant* deletes the row, which kills the
  whole family at once.
- **Online vs. offline**: a sign-in *without* the scope `offline_access` is meant to work only while the
  user is around; *with* it, the client may keep refreshing while the user is away (a nightly sync).
- **JWT** (JSON Web Token, RFC 7519): `base64url(header).base64url(claims).base64url(signature)`. The
  header names the algorithm (`alg`, here always `RS256`: RSA PKCS #1 v1.5 with SHA-256) and the key id
  (`kid`). A **JWKS** (JSON Web Key Set) is the list of public keys, published so clients can check
  signatures; clients look keys up by `kid`.
- **CORS** (Cross-Origin Resource Sharing): the headers by which a server tells a browser that a page from
  another origin may read its responses. A single-page app at `https://spa.example.org` can only call
  `/oauth2/token` from JavaScript if the idp says so.
- **sid**: the session id claim. Here the `sessions.id` UUID of the idp session the user signed in with,
  not the cookie value (which is a secret); the profile app already shows those ids.

## Goals / Non-Goals

**Goals:**

- Any standard OIDC client library (oauth2-proxy, Grafana, Spring Security, `golang.org/x/oauth2` +
  `go-oidc`, oidc-client-ts in a browser) can sign users in from the discovery document alone, with PKCE.
- Nothing is advertised that is not implemented, and nothing is implemented that a small set of internal
  apps does not need.
- Access is decided once, by the gate, and decided again whenever a token is issued or read, so disabling a
  user or removing a membership takes effect within one access-token lifetime (5 minutes by default).
- Stolen artefacts are worth little: codes are single-use and PKCE-bound, refresh tokens rotate and a
  replay kills the family, every secret is stored hashed or encrypted.
- Several replicas work without talking to each other: key rotation is a function of the clock, and every
  consume-once step is a conditional `UPDATE`.
- A user sees, in My apps, the applications they can actually open.

**Non-Goals:**

- **An HTTP API for clients.** Creating, editing and deleting clients, rotating secrets and editing the
  admitted groups get Go functions in `directory` now; the endpoints (`POST /api/folders/{id}/clients`,
  `POST /api/clients/{id}/secret`, …) come with `admin-api`, the editor with `admin-ui`. Until then the dev
  relying party registers itself (Decision 17) and tests create clients directly.
- **The built-in admin client** for a separate admin host: `admin-api` (Decision 18 notes what it needs).
- **Consent screens.** Every client is a first-party internal app; who may use it is the gate's question,
  not the user's.
- **Implicit and hybrid flows** (`response_type=token`, `id_token`, `code id_token`), **`form_post`**
  response mode, the **device code** grant, **token exchange**, **`private_key_jwt`** and
  **`client_secret_jwt`** client authentication, **request objects** (`request`, `request_uri`), the
  **`claims`** request parameter, **pairwise subjects**, **dynamic client registration**, **front- and
  back-channel logout**, **session management** iframes. Each is its own later change if ever needed.
- **Per-client claim mapping.** Rejected in the proposal; fixed claims by scope plus a groups mode.
- **Auditing sign-ins and token issues.** Sign-ins are not audited today (`login` decided so); OIDC
  sign-ins are sign-ins. Client *changes* are audited, as every directory write.
- **Native apps with custom URL schemes** (`com.example.app:/callback`) and RFC 8252's "any port on
  loopback" rule. Redirect URIs are `https`, or `http` on localhost, matched exactly.

## Decisions

### 1. Where the code lives

```
backend/internal/directory/
  clients.go             Client, ClientInput/ClientPatch, CreateClient, UpdateClient, DeleteClient,
                         RotateClientSecret, SetClientGroups, ClientBySlug, ClientGroups (Decision 2),
                         settings validation (Decision 3)
  service.go, folders.go KindClient in Kind/Locate/Move/DeleteFolder; the EndGrants hook (Decision 8)
  groups.go              DeleteGroup audits the admitted groups it removes (Decision 2)
backend/internal/access/
  grant.go               Grant refuses a principal that is not a user, group or folder (Decision 2)
backend/internal/oidc/
  oidc.go                Service: New(db, dir, auth, keys, cfg), the issuer, default lifetimes, errors,
                         installs dir.EndGrants and auth's SessionRotated hook
  gate.go                Admitted, Applications (Decisions 5, 16)
  authorize.go           request validation and the decision "issue / sign in / refuse" (Decision 6)
  grants.go              codes, refresh tokens, rotation, revocation, purge (Decisions 7, 8)
  token.go               POST /oauth2/token, client authentication (Decision 9)
  jwt.go                 RS256 sign and verify, stdlib only (Decision 10)
  claims.go              claims by scope, picture, groups (Decision 11)
  keys.go                signing keys: schedule, creation, cache, JWKS (Decision 12)
  endpoints.go           Mount: discovery, jwks, token, userinfo, revoke, introspect, CORS (Decisions 13, 15)
backend/internal/web/
  oidc.go                GET /oauth2/authorize, GET|POST /oauth2/logout: the browser endpoints (Decisions 6, 14)
  me.go                  GET /api/me/applications (Decision 16)
  templates/logout.html  gains the RP-logout fields
backend/internal/auth/   SessionValid(ctx, id): the check online grants need; the SessionRotated hook
                         in completeLogin (Decision 8)
backend/cmd/rp/          the dev relying party (Decision 17)
backend/migrations/*/00007_oidc.sql
frontend/projects/profile/src/app/apps.ts, me-api.ts
```

The split between `internal/oidc` and `internal/web` follows who talks to the endpoint. `/oauth2/authorize`
and `/oauth2/logout` are visited by the *browser*: they need the session cookie, the sign-in redirect, the
CSRF token and the server-rendered notice pages, all of which live in `web`. Every other endpoint is called
by a client's *server* (or a browser app's `fetch`): JSON in, JSON out, no cookies, which is `oidc`'s own
business. `web` calls `oidc.Service` for every protocol decision, so the rules live in one package and the
browser endpoints are thin.

*Rejected:* all of it in `web`. `web` would grow by the whole protocol (keys, JWTs, grants) and its tests by
the token endpoint, while none of that needs a page. *Rejected:* all of it in `oidc`. It would have to
re-implement or export the session lookup, the CSRF token, the templates and the page headers.

### 2. Clients are directory objects

A client is a row of the new table `clients`, sitting in a folder like a user or a group:

```
clients
  id            UUID          the object id: ACL target, audit target, FK target
  folder_id     UUID → folders
  slug          VARCHAR(64)   the OIDC client_id, e.g. "wiki"; UNIQUE
  name          TEXT          "Team wiki": what My apps shows
  confidential  BOOLEAN       fixed at creation
  secret_hash   CHAR(64)      hex SHA-256 of the secret; NULL for public clients
  restricted    BOOLEAN       false: open to every active user; true: only admitted groups (Decision 5)
  … protocol settings (Decision 3)
```

Why a directory object: the proposal wants folder ACLs to decide who may manage which apps ("delegated
administration": the group `wiki-admins` holds `admin` on the folder `apps/wiki` and can then manage the
client `wiki` in it, nothing else). Being an object gives that for free: `directory.Locate` learns kind
`client` (path = folder path + id, as for users), and the access check, effective permissions, applicable
entries, the move with its ACL path rewrite and the delete with its ACL cleanup all work unchanged. The
directory spec's "Folder tree", "Move" and "Delete" requirements name clients; `access-control` needs no
new rule because its target is already "a directory object".

**But a client must not become a principal.** The access-control spec already says "a principal SHALL be a
user, a group or a folder", yet `access.Grant` (`backend/internal/access/grant.go`) never checked it: it
looks the principal up with `directory.Locate` and accepts whatever kind comes back, and until now
`Locate` could only return those three. Once `Locate` finds clients, a `Grant(actor, apps, wikiClientID,
read, false)` would store an entry with `principal_kind = 'client'`, which nothing evaluates (a client
never signs in to the admin app) but which shows up in the ACL listing as nonsense. `Grant` therefore
gains an explicit check after the principal's `Locate`: a kind other than user, group or folder is a
`directory.InvalidError{Field: "principal"}`. The access-control delta adds only a scenario; the rule's
text is unchanged.

**Naming.** In OIDC the public identifier is called `client_id`. In this schema every `*_id` column is a
UUID foreign key (`folder_id`, `user_id`, `group_id`), so the client's own row keeps that convention:
`clients.id` is the UUID, `client_groups.client_id` and `grants.client_id` point to it, and the OIDC
identifier is the column **`slug`** (Go: `Client.Slug`). It is called `client_id` everywhere outside the
database: in the protocol, in JSON, in the specs. *Rejected:* `clients.client_id` for the slug and
`client_ref` for the foreign keys, which breaks the one naming rule every other table follows.

**Slug rules.** 1 to 64 characters of `a-z 0-9 . _ -`, starting with a letter or digit: it travels in URLs
and Basic-auth headers unescaped, and lowercase-only makes the case-insensitive uniqueness the directory
wants for names a plain `UNIQUE` on the column (no `*_key` column needed). Unique across the whole
directory, like group names, because the protocol has no notion of folders.

**The slug and `confidential` are fixed at creation.** `UpdateClient` refuses a patch that names them
(`InvalidError` on `client_id` or `confidential`). *Implementation note:* "has no field for either" and
"refuses a patch that names them" cannot both hold in Go, so `ClientPatch` does carry `Slug` and
`Confidential`, and `UpdateClient` refuses them when they differ from the stored value; the same value is
accepted, so an editor that sends the whole object back does not fail.

- *Why the slug cannot be renamed*: access tokens name their client only by slug (`aud` and `client_id`,
  Decision 10), and userinfo and introspection find the client by it. Renaming `wiki` to `docs` and
  creating a new `wiki` would, for up to one access-token lifetime, let tokens minted for the old `wiki`
  be judged against the new one's gate and settings; introspection would even report them as `active`
  with `client_id` `wiki`. A renamed slug also breaks the app's configuration anyway, so a rename is a
  delete and a create in practice. The same confusion is possible after *delete and re-create* with the
  same slug; Decision 13 closes that by refusing a token issued before its client's `created_at`.
  *Rejected:* the client's UUID as a private claim in every access token, looked up instead of the slug.
  It works too, but adds a non-standard claim to every token for a case the `created_at` check covers.
- *Why `confidential` cannot be switched*: public → confidential would leave a client without a secret,
  unable ever to authenticate, until someone thinks of rotating; confidential → public would leave a stale
  `secret_hash` that the token endpoint must then refuse when presented (a public client never presents a
  secret, Decision 9). Both could be handled (clear the hash, or generate and return a secret from
  `UpdateClient`), but that turns a settings save into a credential operation that needs the
  `credentials` permission instead of `write`. *Rejected* for that reason; the admin deletes and
  re-creates instead, which is what switching an app from server-side to browser-side means anyway. With
  `confidential` fixed, the grant-type rule "`client_credentials` needs a confidential client" (Decision 3)
  is checked against a value that cannot change under it.

**Secret.** 32 random bytes, base64url (43 characters), returned by `CreateClient` and
`RotateClientSecret` and nowhere else. Stored as hex SHA-256: the secret has 256 bits of entropy, so a fast
hash is enough (no dictionary to attack, unlike passwords), and verification at the token endpoint costs
nothing. The audit event records `"secret": "rotated"`, never the value. Rotation replaces the hash at once;
a grace period with two valid secrets was considered and *rejected*: it needs a second column and an expiry
for a deployment step ("update the app's config, restart it") that takes a minute.

**Admitted groups** are rows of `client_groups (id, client_id → clients, group_id → user_groups,
created_at, UNIQUE (client_id, group_id))`. `SetClientGroups(actor, clientID, groupIDs)` replaces the
whole list in one audited write (`client.groups`, detail: added and removed names): the admin editor will
show a multi-select, and one event per save reads better in the audit log than one per group.

**Open or restricted is an explicit column, not "the list is empty".** The first draft said "a client
listing no group admits every active user" and put `ON DELETE CASCADE` on `client_groups.group_id`. Review
found the hole, walked through:

```
wiki: admitted groups = [wiki-editors]           only editors may sign in
admin deletes the group wiki-editors
  → cascade deletes the client_groups row
wiki: admitted groups = []                       "lists no group" → admits every active user
```

Deleting a group, an act meant to take access *away*, opened the client to everyone, with no
`client.groups` event to show why. Hence `clients.restricted`:

| `restricted` | admitted groups | who gets in |
|---|---|---|
| `false` | ignored (normally none) | every active user |
| `true` | `[wiki-editors]` | active members of `wiki-editors`, directly or transitively |
| `true` | `[]` | nobody: the gate is closed |

`CreateClient` takes `restricted` from its input like any other setting (Go's zero value, `false`, is
open; `dev-rp` is created open, Decision 17), and the admin editor will show the choice as a radio button
above the group picker. It changes through `UpdateClient` and is audited as a field of `client.update`.

`DeleteGroup` still removes the group's `client_groups` rows (the foreign key keeps `ON DELETE CASCADE` as
the backstop), but first it reads the affected clients and records one `client.groups` event per client
in the same transaction (detail: `{"removed": ["wiki-editors"], "reason": "group deleted"}`), so the
client's audit trail explains why its list changed. It never touches `restricted`.

*Rejected:* refusing to delete a group that a client admits (a conflict, "remove it from `wiki` first").
Safe as well, but it makes deleting a group depend on clients the deleting admin may not even be allowed
to read, and it is unlike every other reference to a group (memberships and ACL entries are cleaned up,
not blocking). *Rejected:* keeping the inference and documenting it. A gate that fails open on an
ordinary cleanup is the kind of trap a security-relevant setting must not have.

*Rejected:* making a client a *member* of groups through `memberships` (as users are). That reverses the meaning: the client does not belong to the group, the group is admitted to the client, and
the cycle check, expiry and transitive expansion of memberships make no sense for it.

**Writes and audit actions**: `client.create`, `client.update` (detail: changed fields, old and new, URIs
included, secret never), `client.delete`, `client.move` (through `Move`), `client.secret.rotate`,
`client.groups`. Deleting a client deletes its grants through `grants.client_id … ON DELETE CASCADE`, which
is how "Deleting a client SHALL revoke every sign-in to it" holds; deleting a user does the same through
`grants.user_id`. A folder is empty only without clients: `DeleteFolder` checks `clients.folder_id` as it
checks users and groups.

### 3. Client settings

The protocol settings sit in the same row; one row per client, read in one query at every token request:

| Column | Example | Rule |
|---|---|---|
| `redirect_uris` | `["https://wiki.example.org/callback"]` | JSON array, 0–20 entries, each ≤ 512 bytes |
| `post_logout_uris` | `["https://wiki.example.org/"]` | same |
| `grant_types` | `authorization_code refresh_token` | space-separated, non-empty subset of the three |
| `launch_url` | `https://wiki.example.org/` | `''` for none (Decision 4) |
| `groups_claim` | `client` | `client` (only admitted groups) or `all` |
| `groups_format` | `name` | `name` or `path` |
| `access_token_ttl` | `NULL` | seconds, 60–3600, default 300; also the ID token's lifetime |
| `online_ttl` | `NULL` | seconds, 300–86400, default 28800 (8 h) |
| `offline_idle_ttl` | `NULL` | seconds, 3600–7776000, default 2592000 (30 d) |
| `offline_max_ttl` | `NULL` | seconds, up to 31536000, ≥ the idle value, default 7776000 (90 d) |

**URLs** (redirect, post-logout, launch): absolute, no fragment, no user info, `https`; `http` only when the
host is `localhost` or a loopback address, the same rule `IDP_PUBLIC_URL` follows, so a developer's
`http://localhost:3000/callback` works and a production `http://` does not (the code would travel in clear).
Query strings are allowed (some apps register `/oauth?provider=idp`), compared exactly like the rest.

**Grant types**: `refresh_token` needs `authorization_code` (a refresh token only comes from a code
exchange); `client_credentials` needs a confidential client (a public client has nothing to authenticate
with); `authorization_code` needs at least one redirect URI. A public client gets PKCE and nothing else as
its protection, which is exactly what RFC 9700 (OAuth security best current practice) asks of browser apps.

**Lifetime bounds.** Access tokens are capped at one hour because a JWT cannot be revoked: whatever its
lifetime, a disabled user keeps a working token that long, and the signing-key schedule publishes a
retired key for one day (Decision 12), which must outlast every token it signed. The offline maximum of
one year is a sanity cap, not a recommendation.

**Validation lives in `directory`** (`clients.go`, run by `CreateClient` and `UpdateClient` on the row as
it will be stored). Errors are `directory.InvalidError` naming the field (`redirect_uris`, `grant_types`,
…), so `admin-api` maps them to 422 like every other field. `oidc` keeps only what is protocol behaviour
at use: the default lifetimes applied where a column is `NULL`, and the matching of redirect URIs.

*Rejected:* the first draft's hook, `directory.Service.ClientSettings func(*Client) error`, installed by
`oidc.New` like `ACL.Moved`, with "unset: settings are stored as given". That fails open: any
`directory.Service` built without `oidc.New` (the dev relying party in `cmd/rp` already builds one, and
future tools or tests will) would store `javascript:alert(1)` as a launch URL, which My apps then renders
as a link, or `http://wiki.example.org/callback`, which authorize then honours. The rules are pure checks
on strings and numbers with no protocol state behind them (URL shape, the grant-type combinations, the
lifetime bounds, the two mode enums), so they belong to the writer of the row, and there is nothing left
to hook. *Rejected* as well: keeping the hook but refusing client writes when it is unset. Fail-closed,
but `cmd/rp` and every directory test that touches a client would then have to install a validator, for a
split that buys nothing.

*Rejected:* a separate `client_settings` table. One-to-one with `clients`, always read together, it would
only add a join. *Rejected:* JSON for all settings in one column: the lifetimes and modes are read by the
token endpoint on every request and are clearer as typed columns; only the URI lists, variable in length,
are JSON (the conventions allow JSON in `TEXT`, never queried by SQL).

### 4. Launch URL: a plain home URL, not `initiate_login_uri`

My apps needs, per client, a link that opens the app. Two candidates:

- **OIDC's `initiate_login_uri`** (Core § 4, "third-party initiated login"): the idp links to
  `https://wiki.example.org/oidc/initiate?iss=https://www.idp.acmealias.org`, and the app, recognising the
  issuer, starts its own authorization request. It exists for apps that trust *several* issuers and must be
  told which one to use.
- **A plain launch URL**: the app's home page, `https://wiki.example.org/`.

**Decision: a plain launch URL**, column `launch_url`. Walkthrough with the user alice, signed in to the
idp, clicking "Team wiki" in My apps:

```
browser → https://wiki.example.org/                    the wiki has no session for her
        → 302 https://www.idp.acmealias.org/oauth2/authorize?client_id=wiki&…
        → idp: valid session, gate admits her → 303 https://wiki.example.org/callback?code=…
        → wiki exchanges the code, sets its session → alice sees the wiki
```

She never sees a login form: the idp session does the work. `initiate_login_uri` would produce the same
experience, but only for apps that implement the initiation endpoint, and most internal apps behind a
single idp do not (Grafana, Gitea and oauth2-proxy have no such endpoint; they all have a home page). An app
that does implement it is still served: the admin enters that URL, `?iss=…` included, as the launch URL.
The field is "where to send the user", not "what the protocol calls it".

Clients without a launch URL (an API, a `client_credentials` job, an app the admin does not want listed)
do not appear in My apps. That is the opt-in: listing is a presentation choice, independent of the gate.

*Rejected:* deriving the link from the first redirect URI's origin. A callback's origin is often not the
app's home (`https://wiki.example.org/oauth2/callback` lives under an auth proxy whose root may not be the
app), and an API client has a redirect URI but nothing to open.

### 5. The client gate

```
admitted(user, client, now) =
    user.Active(now)
    and ( not client.restricted
          or GroupsOfTx(user, now) ∩ client_groups(client) ≠ ∅ )
```

A restricted client with an empty list admits nobody (Decision 2 explains why "no groups" is not "everyone").

`GroupsOfTx` is the directory's transitive expansion, which already skips expired memberships, so
"`alice` → `engineering-leads` → `wiki-editors`" admits alice to `wiki` if `wiki` lists `wiki-editors`. It is
read fresh from the database every time, not through `access`'s 5-second principal cache: the gate runs a
few times per sign-in and per refresh, and "removed from the group" should mean "next refresh fails", not
"next refresh in up to five seconds" (harmless either way, but the uncached path is one call shorter).

Where it runs:

| Moment | Refused as |
|---|---|
| authorize | 403 page "You have no access to Team wiki" with a sign-out link; `prompt=none`: redirect `error=access_denied` |
| code exchange | `invalid_grant`, grant revoked |
| refresh | `invalid_grant`, grant revoked |
| userinfo | 401 `invalid_token` |
| introspection | `{"active": false}` |
| `GET /api/me/applications` | the client is not listed |

An access token already issued stays valid for its remaining minutes at APIs that verify it offline; that
is the documented bound ("within one access-token lifetime").

The refusal page offers sign-out because the commonest reason is "signed in as the wrong user" (a shared
machine, a personal and an admin account). *Rejected:* redirecting `access_denied` to the client in the
non-silent case. Most apps show a bare "login failed" for it, and the user would never learn why.

### 6. The authorization request

`GET /oauth2/authorize` (in `web/oidc.go`, through `handler.page`, so it carries the page headers) runs
these steps in order. The order matters: until the client and redirect URI are known good, the idp must not
redirect anywhere, or it becomes an *open redirector* that sends browsers, with an `error` parameter, to any
URL an attacker names.

1. **Client and redirect URI.** `client_id` must name a client and `redirect_uri` must equal one of its
   registered URIs byte for byte (`https://wiki.example.org/callback` ≠ `https://wiki.example.org/callback/`).
   `redirect_uri` is required even when only one is registered: optional in OAuth 2.0, required by OIDC.
   Failure: a 400 notice page, "This sign-in link is invalid", no redirect.
2. **Everything else**, answered from here on by a 303 to the redirect URI with `error`, `state` (echoed)
   and `iss` (the issuer: RFC 9207's defence against *mix-up* attacks, where a client using two providers
   is tricked into sending one provider's code to the other; advertised in discovery as
   `authorization_response_iss_parameter_supported`):

   | Check | `error` |
   |---|---|
   | `response_type` ≠ `code` | `unsupported_response_type` |
   | client not allowed `authorization_code` | `unauthorized_client` |
   | `scope` lacks `openid` | `invalid_scope` |
   | `code_challenge` missing or not 43 base64url characters, or `code_challenge_method` ≠ `S256` | `invalid_request` |
   | `request` / `request_uri` present | `request_not_supported` / `request_uri_not_supported` |
   | `prompt=none` combined with another value; `max_age` not a non-negative integer | `invalid_request` |

   `prompt` values other than `none` and `login` (`consent`, `select_account`; some libraries send
   `consent` along with `offline_access`) are **ignored**: there is no consent screen to show and no
   account chooser (a browser holds one idp session), so the request proceeds as without them. Discovery
   advertises only `none` and `login`. *Rejected:* refusing them as `invalid_request`. OIDC Core lets a
   provider that cannot honour `consent` or `select_account` answer `consent_required` /
   `account_selection_required`, but that would break exactly the libraries that send `prompt=consent` by
   habit, for no protection gained.
   | `state` over 512 bytes, `nonce` over 255 bytes, or the canonical request (below) over 2048 bytes | `invalid_request` |

   `code_challenge_method` must be given explicitly: RFC 7636 makes `plain` the default when it is absent,
   and `plain` (the verifier sent as is) gives no protection against a stolen authorize URL.

   **PKCE is mandatory for every client, confidential ones included.** This is a deliberate choice, not an
   oversight. RFC 9700 (OAuth 2.0 Security Best Current Practice, § 2.1.1) requires PKCE for public
   clients and recommends it for confidential ones, because it also stops *authorization code injection*
   (an attacker pasting a code stolen from one user into their own session at the client), which a client
   secret does not; the OAuth 2.1 draft makes it a requirement for all clients. The compatibility cost is
   real: a confidential server-side app that does not send `code_challenge` gets `invalid_request` back
   on its redirect URI. The common ones can send it, but some only when told to: Grafana
   (`use_pkce = true` in `[auth.generic_oauth]`), oauth2-proxy (`--code-challenge-method=S256`), Spring
   Security (a `withPkce()` request customizer for confidential registrations). `deployment/README.md`
   lists these switches beside the client setup, and the error's `error_description` says
   "code_challenge required (PKCE, S256)" so whoever reads the app's log knows what to enable.
   *Rejected:* a per-client `require_pkce` setting, default on and forced on for public clients. It would
   be one more column and editor field to cover apps that cannot do PKCE at all; none of the apps in view
   is one. If a real app turns up that cannot, that setting is the change to make, with its reason.
   Scopes: `openid profile email groups offline_access` are known, others are dropped silently (OIDC says to
   ignore unknown scopes; failing would break clients that ask for `phone`), and `offline_access` is
   dropped unless the client may use `refresh_token`. OIDC also says `offline_access` should be ignored
   unless `prompt=consent` is present; with no consent screen at all that rule has nothing to protect, so
   it is not applied (deviation, recorded here).
3. **Sign-in needed?** With the session from the cookie (`handler.lookup`):

   | Situation | Result |
   |---|---|
   | no valid session | sign in |
   | `prompt=login` | sign in |
   | `max_age=N` and `floor(now − auth_time)` in seconds `> N`; `max_age=0` always | sign in |
   | `acr_values` contains `mfa`, `session.ACR() == "pwd"`, `HasSecondFactor(user)` | sign in |
   | `acr_values` contains `mfa`, `session.ACR() == "pwd"`, no second factor | notice page (below) |
   | otherwise | continue |

   "Sign in" is a 303 to `/login?return=<canonical request>`. With `prompt=none` it is instead a redirect
   with `error=login_required`, and the notice-page case becomes `login_required` as well (a silent check
   must never show a page). The **canonical request** is `/oauth2/authorize?` followed by the known
   parameters only, re-encoded, without `max_age` and without the `login` value of `prompt` (below):
   unknown parameters are not carried through `/login`, and the length is
   bounded so `safeReturn`'s 2048-byte limit never silently turns a long request into `/profile/`.
   A typical one (`client_id`, `redirect_uri`, `scope`, 43-character `state`, `nonce` and
   `code_challenge`, `code_challenge_method`) is about 330 bytes.

   **The return target never carries `prompt=login` or `max_age`.** Both ask "has the user signed in
   recently enough?", and the sign-in that authorize just triggered answers yes. Keeping them would loop:
   the sign-in page always signs in afresh (a `POST /login` rotates the session), but `max_age=0` is
   "older than zero seconds" a microsecond later, and `prompt=login` is unconditional, so the browser would
   go to `/login` forever (`GET /login` always shows the form). The same loop threatens a small `max_age`
   such as 1 or 2 with a slow second-factor step. Dropping both is the one rule for all those cases. The
   comparison itself uses whole seconds (`auth_time` in the ID token is whole seconds too), so
   `max_age=N` means what the client can check: at most `N` seconds between the `auth_time` it receives
   and now. `max_age=0` is OIDC's spelling of "sign in again", treated like `prompt=login`. The cost: a user who abandons the login form and opens the return
   URL by hand gets a code from the old session. The client can tell, because `auth_time` in the ID token
   is old (it is always present, as OIDC requires when `max_age` was requested); OIDC puts that check on
   the client for exactly this reason. *Rejected:* an internal
   "authenticated after T" parameter in the return URL: a non-standard parameter that clients could also
   send, for a case the standard already covers with `auth_time`.

   `acr_values=mfa` for a user without a second factor shows a notice: "Team wiki requires two-step
   sign-in. Set up an authenticator app or a passkey in your profile.", linking to `/profile/security`. The
   other choices were worse: sending them to `/login` loops (they sign in with a password, get `pwd`
   again); issuing a code with `acr=pwd` silently ignores what the app demanded; redirecting
   `access_denied` leaves the user at the app without a hint. After setting up a factor (which ends their
   other sessions but keeps the current one at `pwd`), the next attempt sends them through `/login`, where
   the second step now happens, and the code carries `acr=mfa`. Only `mfa` is understood in `acr_values`;
   `pwd` is always satisfied.
4. **Gate** (Decision 5).
5. **Issue the code**: a new grant row (Decision 7) and a 303 to
   `https://wiki.example.org/callback?code=…&state=…&iss=https%3A%2F%2Fwww.idp.acmealias.org`.

Only `GET`. OIDC asks providers to accept `POST` too (an auto-submitted cross-site form); that form would
have to be exempted from `CrossOriginProtection`, the guard every other `POST` of the base host passes,
for a variant no client in scope uses (every library builds a `GET` link). Deviation, recorded here.

The access log never sees codes: it logs paths without query strings, and the code travels in the
`Location` header and the client's request to `/oauth2/token` body.

### 7. Grants and authorization codes

```
grants
  id              UUID          also embedded in the refresh token (Decision 8)
  client_id       UUID → clients ON DELETE CASCADE
  user_id         UUID → users   ON DELETE CASCADE
  session_id      UUID          sessions.id at authorize; no FK: the session may end first
  scope           TEXT          granted scopes, space-separated: "openid email offline_access"
  nonce           TEXT          '' when none
  redirect_uri    TEXT          the one the code was issued for
  code_challenge  VARCHAR(64)
  code_hash       CHAR(64)      hex SHA-256 of the code; UNIQUE
  code_used_at    timestamp     NULL until exchanged
  refresh_hash    CHAR(64)      hex SHA-256 of the current refresh token; NULL if none
  auth_time       timestamp     copied from the session: tokens report the sign-in, not the refresh
  amr             VARCHAR(64)   copied from the session; acr is derived from it as Session.ACR does
  expires_at      timestamp     until exchanged: issue + 60 s; afterwards the refresh token's end
  max_expires_at  timestamp     the absolute end (Decision 8)
  created_at, updated_at
```

One row is one sign-in of one user to one client (proposal: "one row per sign-in to a client, i.e. per
token family"). Putting the code in the same row, instead of a separate `authorization_codes` table or a
sealed token, gives single use and replay detection with nothing extra:

- **Code**: 32 random bytes, base64url. Stored as SHA-256, like session cookies and reset tokens: a copy of
  the table yields nothing usable.
- **Exchange** (consume once, per the migration conventions):
  `UPDATE grants SET code_used_at = now, refresh_hash = ?, expires_at = ?, max_expires_at = ?, … WHERE
  code_hash = ? AND code_used_at IS NULL AND expires_at > now`, preceded by a `SELECT` of the row to check
  client, `redirect_uri`, `code_verifier` (`base64url(SHA-256(verifier)) == code_challenge`), the user's
  activity and the gate. Of two concurrent exchanges exactly one sees `RowsAffected == 1`.
- **Replay**: a code that is found but already used, expired, or presented with the wrong client, redirect
  URI or verifier, deletes the grant. RFC 6749 § 4.1.2 asks for this ("SHOULD revoke all tokens previously
  issued based on that authorization code"): a code seen twice means someone else has it, and whoever got
  tokens first may be the thief. Unknown codes are simply `invalid_grant`.

*Rejected:* the code as a sealed `kek` token (no table write at authorize). It cannot be made single-use
without storing something, and that something would be a second table.

### 8. Refresh tokens: rotation, families, lifetimes

**Format.** `base64url(grant id (16 bytes) ‖ 32 random bytes)`, 64 characters. To the client it is opaque.
The embedded grant id is what makes **reuse detection** possible without keeping every old token: the
server finds the grant by id and compares the token's SHA-256 with `refresh_hash`.

```
refresh with token T (grant G):
  UPDATE grants SET refresh_hash = H(T'), expires_at = …, updated_at = now
   WHERE id = G AND refresh_hash = H(T) AND expires_at > now
  1 row  → answer with T' (and new access and ID tokens)
  0 rows → grant G exists with another hash → T was already rotated: someone replayed it
           → DELETE grant G (the family), log a warning (client, user; no token), invalid_grant
         → grant G missing or expired → invalid_grant
```

Walkthrough: `wiki` holds T1. An attacker copies T1 from a log file. `wiki` refreshes first and gets T2.
The attacker presents T1: hash mismatch, grant deleted; `wiki`'s next refresh with T2 fails too and alice
signs in again. Had the attacker been first, `wiki`'s T1 would trigger the same. Either way the stolen
token dies at the first collision. This is RFC 9700 § 4.14.2's recommended scheme.

Before the `UPDATE`, a refresh checks what the code exchange checked: client authentication and that the
grant is the client's, the user's activity, the gate, and for an online grant its session. It also
checks, like every token request, that the client is *still* allowed the grant type it uses: an admin who
removes `refresh_token` from `wiki`'s grant types stops `wiki`'s existing refresh tokens at their next use
(`unauthorized_client`), not 90 days later. Decision 13 applies the same idea to userinfo and
introspection.

**The grant id is never exposed.** Reuse detection deletes grant G whenever a token decoding to G's id
arrives with the wrong hash. Anyone who knew G's id and the `client_id` of a public client (which
authenticates with nothing else) could therefore forge `base64url(G ‖ 32 random bytes)` and kill alice's
sign-in at will. That is harmless only as long as the id is unknowable outside the refresh token itself,
so it is an invariant of this design: a grant id appears in no token (`sid` is the *session* id, `jti` is
fresh randomness), in no log line (the reuse warning names client and user), in no audit event and in no
API, including future `/api/me` or admin listings of a user's sign-ins, which must use another handle if
they ever need one. *Rejected:* the session-cookie style split (a public lookup id plus a separate
secret, reuse detected only on a matching lookup id with a wrong secret). It needs a second id column for
a risk the invariant already removes.

**Online vs. offline** (`offline_access` in the grant's scope):

| | without `offline_access` (online) | with `offline_access` (offline) |
|---|---|---|
| ends at | `created_at + online_ttl` (8 h) | 30 d after the last refresh, at most `code_used_at + 90 d` |
| also ends when | the idp session `session_id` is no longer valid | — |
| `expires_at` | = `max_expires_at` = `created_at + online_ttl` | `min(now + offline_idle_ttl, max_expires_at)` on each refresh |

"Session no longer valid" is `auth.SessionValid(ctx, sessionID)`: the row exists, is within its idle and
absolute limits, and its user is active (the same rules as `auth.Service.Session`, without touching
`last_seen_at`: a background refresh is not the user being active). Consequence, walked through: alice signs
in to `wiki` (online) and later clicks "Sign out" on the idp's `/logout`; her session row is deleted, and
`wiki`'s next refresh fails, so `wiki` sends her to authorize, which sends her to `/login`. With
`offline_access` the same sign-out leaves `wiki` refreshing; the RP-initiated logout (Decision 14) or a
revocation ends it.

Refresh tokens are only issued to clients allowed `refresh_token`; for others the grant row stays until
`expires_at` (60 s after issue, then the access-token lifetime) for replay detection and is then purged.

**A refresh answers** a new access token, a new ID token (with the original `auth_time`, `amr`, `acr`,
`sid` and `nonce`: OIDC Core § 12.2 lets a refreshed ID token repeat them and many libraries expect one),
and the new refresh token. An optional `scope` parameter narrows the new tokens' scope (RFC 6749 § 6); a
scope beyond the grant's is `invalid_scope`; the grant's own scope never changes.

*Rejected:* a table of used refresh-token hashes for reuse detection. It grows with every refresh and
needs its own purge, for what the embedded grant id gives for free. *Rejected:* a short grace period in
which the previous token still works (to forgive two browser tabs refreshing at once). It reopens exactly
the window rotation closes; clients that refresh concurrently must serialise, which the common libraries do.

**Purge**: an hourly job deletes grants whose `expires_at` has passed (Decision 12 runs in the same loop).
Online grants whose session ended early are left to the same purge: they are refused on use anyway.

**Signing in again keeps the browser's sign-ins.** Every re-authentication that Decision 6 forces
(`prompt=login`, `max_age`, `acr_values=mfa`) goes through `POST /login`, `/login/mfa` or a passkey, all of
which end in `auth.completeLogin`, which deletes the session the browser carried and creates a new one
with a new `sessions.id`. Grants are bound to that id. Without care, walked through:

```
alice signs in to the idp                        session S1
wiki (online grant, session_id S1)               refreshes fine
grafana sends acr_values=mfa → /login → TOTP     S1 deleted, session S2 created
wiki refreshes                                   SessionValid(S1) = false → invalid_grant
```

One app's step-up would silently sign her out of every other app at its next refresh, and her offline
grants would stay bound to the dead S1, so a later RP-initiated logout (which revokes "every sign-in made
in" the current session, S2) would miss them: a sign-in she explicitly signed out of would keep refreshing.

**Decision: move the grants with the session.** `auth.Service` gains a hook, `SessionRotated func(tx,
oldID, newID, userID uuid.UUID) error`, installed by `oidc.New`. `completeLogin` already deletes the
previous session inside its transaction; it now reads that row first and, when the previous session
belongs to the *same* user, calls the hook in the same transaction, which runs

```sql
UPDATE grants SET session_id = :new, updated_at = :now WHERE session_id = :old AND user_id = :user
```

After that, `wiki`'s grant names S2 and keeps refreshing; RP logout from S2 revokes it. A rotation to a
*different* user (bob signs in on alice's browser) leaves alice's grants alone: her online grants die with
S1 as before (she is no longer at that browser), and bob's logout does not touch her offline ones. The
`sid` inside tokens already issued still says S1; a logout whose `id_token_hint` carries S1 then no longer
matches the current session and asks for confirmation (Decision 14), which is the safe direction, and the
next refresh's ID token says S2.

*Rejected:* keeping the session row's id on re-authentication and replacing only `token_hash`,
`auth_time` and `amr`. Also correct, and no hook, but it changes what `completeLogin` means for every
caller (the profile's session list, the "sign out other sessions" action) to serve a table that
`auth` does not know about. *Rejected:* binding online grants to the user instead of the session. Then
signing out of the idp would no longer end online sign-ins, which is the whole point of "online".

**Disabling a user revokes their grants for good.** The gate refuses an inactive user at every use, but
that alone is not enough: the authentication spec ends sessions for good when a user becomes inactive
("SHALL NOT become valid again when the user is re-enabled"), and grants must not be weaker. Walkthrough:
an account is compromised; the admin disables it, resets the password and re-enables it. If grants were
only *refused* while she was disabled, a stolen offline refresh token would work again the moment she is
re-enabled, for up to 90 days. So `directory.Service` gains a hook `EndGrants func(tx, userID) error`,
installed by `oidc.New` (`DELETE FROM grants WHERE user_id = ?`), and `UpdateUser` calls it right beside
`EndSessions`, under the same condition (the user is inactive before or after the update), in the same
transaction. *Rejected:* chaining both deletes behind the one `EndSessions` hook (oidc wrapping auth's
function). It works, but makes the order of `auth.New` and `oidc.New` load-bearing and hides a second
effect behind a name that says "sessions".

### 9. The token endpoint and client authentication

`POST /oauth2/token`, body `application/x-www-form-urlencoded` only (RFC 6749), at most 64 KiB.

**Client authentication**, the same for token, revocation and introspection:

| Client | Credentials |
|---|---|
| confidential | `Authorization: Basic base64(client_id:secret)` (`client_secret_basic`, the default every library uses) or `client_id` + `client_secret` in the body (`client_secret_post`), never both |
| public | `client_id` in the body, no secret (`none`) |

Basic credentials are form-URL-decoded first, as RFC 6749 § 2.3.1 requires. A missing, unknown or wrong
credential, a confidential client without a secret, or a public client with one: 401 `invalid_client`
(with `WWW-Authenticate: Basic` when Basic was tried). The secret check computes SHA-256 of the presented
secret and compares with `subtle.ConstantTimeCompare`. No throttle: the secret has 256 bits, guessing is
hopeless, and a throttle keyed by client id would only let anyone lock a client out.

**Grant types**: `authorization_code` (Decision 7), `refresh_token` (Decision 8), `client_credentials`:
confidential clients allowed it get an access token with `sub` = the client's object UUID (unique against
user UUIDs, so an API can never mistake a machine for a user), `aud` = `client_id` = the slug, and no ID token, no refresh
token, no user claims, no `sid`. Its `scope` parameter is ignored and the token's `scope` is empty: there
are no API scopes to grant yet. Any other `grant_type`: `unsupported_grant_type`; a known one the client may
not use: `unauthorized_client`.

**Response**: `{"access_token", "token_type": "Bearer", "expires_in", "scope", "id_token"?,
"refresh_token"?}` with `Cache-Control: no-store`. Errors: 400 `{"error": "invalid_grant",
"error_description": "…"}`, the description never containing a token.

### 10. JWTs with the standard library

Access and ID tokens are JWTs signed RS256 (RSA-2048, PKCS #1 v1.5, SHA-256): the one algorithm OIDC makes
mandatory, so every client library verifies it.

```
ID token                                  Access token (RFC 9068 profile)
header {"alg":"RS256","kid":K,"typ":"JWT"}     {"alg":"RS256","kid":K,"typ":"at+jwt"}
iss    https://www.idp.acmealias.org           same
sub    0193a5c2-…  (alice's user id)           same; for client_credentials the client's id
aud    wiki                                    wiki
iat, exp                                       same
auth_time, amr ["pwd","otp","mfa"], acr "mfa", sid   same (user tokens only)
nonce  (when the request had one)              client_id wiki, scope "openid email", jti (random)
+ claims of the scopes (Decision 11)
```

`typ: at+jwt` on access tokens (RFC 9068) is what stops an ID token from being accepted as an access token:
the userinfo and introspection endpoints require it, and the logout endpoint's `id_token_hint` requires
`JWT`. Access tokens carry no profile, email or group claims: an API that needs them calls userinfo or
introspection, which re-check the user and the gate; tokens stay small; and what is baked into a token is
stale until it expires (the proposal's reason for rejecting principals in tokens).

**Implementation**: about 80 lines in `oidc/jwt.go` over `crypto/rsa` (`SignPKCS1v15`,
`VerifyPKCS1v15`), `crypto/sha256` and `encoding/json`. Verification only ever checks the idp's own tokens:
split on `.`, decode the header strictly, require `alg == "RS256"`, the expected `typ` and a `kid` among the
published keys, verify the signature, then decode the claims and check `iss` and `exp` (with no leeway: the
idp's own clock signed them). There is no algorithm negotiation, so the classic JWT pitfalls (`alg: none`,
HMAC-with-the-public-key) have no code path to exploit.

*Rejected:* `golang-jwt/jwt/v5` as a direct dependency (it is in `go.sum` already). Its value is parsing
tokens from *other* issuers with configurable algorithms; here the idp signs and verifies only its own, and
the library's flexibility is the risk surface. *Rejected:* `go-jose`, `zitadel/oidc`, `ory/fosite`: full
frameworks whose model (storage interfaces, their own client types, every grant type) would dwarf the code
they replace and fight the directory's model of clients.

### 11. Claims by scope

| Scope | Claims (ID token and userinfo) | Source |
|---|---|---|
| `openid` | `sub` | `users.id` |
| `profile` | `name`, `preferred_username`, `given_name`*, `family_name`*, `picture`* | `display_name`, `username`, `given_name`, `family_name`, the avatar |
| `email` | `email`, `email_verified` | `email`; always `true` |
| `groups` | `groups` | Decision 5's expansion, filtered and formatted per client |

`*` only when non-empty or present. **`picture`** is `IDP_PUBLIC_URL + "/avatars/<user-id>?v=<first 8 hex
of the digest>"`, the same URL `GET /api/me` returns, made absolute because claims leave the idp. The `?v=`
part changes when the image changes, so an app that caches by URL picks up a new avatar; the avatar
endpoint ignores the query (profile spec). It costs one indexed query (`AvatarDigest`) per token issue.

**`email_verified` is `true`.** The idp never sends a verification email, but emails are not self-asserted
either: an administrator sets them, and a user can change their own only with `write` on themselves
(access-control's self-service rule), which is an administrator's grant. Several apps (Grafana, Gitea,
Nextcloud) refuse sign-in or account linking when it is `false`, which would make the idp useless with
them. Risk recorded below.

**`groups`** (walkthrough): alice is in `wiki-editors` (folder `apps/wiki`) and `staff` (root); `wiki` lists
`wiki-editors`.

| `groups_claim` / `groups_format` | `groups` |
|---|---|
| `client` / `name` (default) | `["wiki-editors"]` |
| `client` / `path` | `["/apps/wiki/wiki-editors"]` |
| `all` / `name` | `["staff", "wiki-editors"]` |
| `all` / `path` | `["/staff", "/apps/wiki/wiki-editors"]` |

A path is the folder names from below the root down, then the group name, joined by `/`; sorted. A client
that lists no group and uses `client` mode gets `[]`: it asked for "the groups that matter to me" and none
are configured. Group names are unique directory-wide, so names suffice for matching; paths are for apps
that map a folder hierarchy to roles.

ID tokens carry the scope claims (many apps read `email` and `name` from the ID token and never call
userinfo); userinfo returns the same set, read fresh.

### 12. Signing keys and their schedule

```
signing_keys
  id            UUID          also the kid in JWT headers and the JWKS
  window_start  timestamp     UNIQUE; the key signs during [window_start, window_start + 30 d)
  private_key   TEXT          kek.Encrypt("idp/signing-key", PKCS #8 DER, aad = kid)
  public_jwk    TEXT          {"kty":"RSA","kid":…,"use":"sig","alg":"RS256","n":…,"e":"AQAB"}
  created_at    timestamp
```

**The schedule is a grid fixed to the Unix epoch**: windows are `[k·30 d, (k+1)·30 d)` for integer `k`.
A key is

- *signing* during its window,
- *published* (in the JWKS) from `window_start − 7 d` to `window_start + 30 d + 1 d`,
- deleted after that.

The signer for an instant is the key whose window contains it, a pure function of the clock. That is how
"replicas need no coordination" (proposal) is achieved: two replicas never disagree on the signer, and two
replicas creating "the key for window `k`" at the same moment collide on `UNIQUE (window_start)`; the loser
ignores the conflict and reads the winner's key. Publishing 7 days early lets clients that cache the JWKS
(typically for an hour to a day) know the next key before the first token signed with it; publishing 1 day
after retirement outlives every token the key signed (access tokens live at most an hour, Decision 3).

*Why the grid and not "30 days from whenever the first key was made"*: with a relative start, two replicas
starting together against an empty table would each compute a different `window_start` (their own `now`),
both inserts would succeed, and two keys would claim the same instant. *Rejected:* a lock row or leader
election, which this removes the need for. The price: the very first key's window started in the past
(up to 30 days ago) and was never pre-published, which matters to nobody because nothing was signed before.

**Maintenance** (`oidc.Service.Maintain`): ensure a key for the current window; if the next window starts
within 7 days, ensure its key; delete keys whose publication ended; purge expired grants (Decision 8). Run
once before the listener opens (a failure refuses start, as a failed migration does: an idp that cannot
sign is useless) and hourly after, as a goroutine stopped with the purges in `cmd/idp/main.go`.

**Cache**: decrypted private keys and the published set are kept in memory and reloaded when older than
one minute or when signing finds no key for the current window (then `Maintain`'s ensure step runs inline),
so a replica whose hourly job has not yet seen a new key still signs correctly.

`GET /oauth2/jwks` returns `{"keys": [ …public_jwk of every published key… ]}` with
`Cache-Control: public, max-age=3600`.

*Rejected:* ECDSA (ES256) keys. Smaller and faster, but not mandatory in OIDC; some libraries still
default to RS256 only. *Rejected:* one key forever. A key that never rotates is a key whose compromise is
forever, and rotation exercised from day one is rotation that works.

### 13. UserInfo, revocation, introspection

**`GET|POST /oauth2/userinfo`** (OIDC requires both): `Authorization: Bearer <access token>` only (no
`access_token` form or query parameter: query strings end up in logs elsewhere, and a form body would need
the CORS exemption reasoning twice). Verify the JWT (`typ at+jwt`), require a user subject (not
`client_credentials`), load the client by `aud` and the user by `sub`, check activity, the gate and the
client checks below, answer `{"sub", …claims of the token's scope}` read now.

**The token's client, as it is now.** Userinfo and introspection judge a token by its client's *current*
row, found by slug, and refuse (401, or `active: false`) when

- the client no longer exists;
- the token's `iat` is earlier than the client's `created_at` truncated to whole seconds: the token was
  minted for a deleted client whose slug has since been reused (Decision 2), and must not be judged
  against the newcomer's gate and settings;
- the client no longer allows the grant type the token came from: `authorization_code` for a user token,
  `client_credentials` for a machine token (`sub` = the client's id). An admin who removes
  `client_credentials` from `backup-job` expects its tokens to stop being reported active, not to keep
  passing introspection until they expire.

At refresh the same holds through the token endpoint's own grant-type check (Decision 8). *Rejected:*
having `UpdateClient` delete the client's grants when its grant types change. It covers refresh tokens but
not access tokens at introspection, and it reaches from `directory` into a table `oidc` owns. Failure: 401 with
`WWW-Authenticate: Bearer error="invalid_token"` and an empty JSON error body.

**`POST /oauth2/revoke`** (RFC 7009): client authentication (public clients by `client_id`, which RFC 7009
§ 2.1 allows: a browser app must be able to revoke its own token on sign-out). A refresh token of the
calling client deletes its grant only when the token's hash equals the grant's `refresh_hash`
(`DELETE … WHERE id = G AND client_id = C AND refresh_hash = H(T)`); a token that decodes to a grant id but
does not match (replaced, or forged from a known id) answers 200 and changes nothing. Unlike a refresh,
revocation does not treat a mismatch as reuse: it would add a second way to kill a family with a forged
token, for no detection the refresh path does not already give. Everything else, including a valid access token, answers 200 with an
empty body: the RFC wants success for unknown tokens, so the endpoint cannot be used to probe; access tokens
cannot be revoked and expire within minutes. `token_type_hint` is accepted and ignored (the format tells
the two apart: a JWT has two dots).

**`POST /oauth2/introspect`** (RFC 7662): confidential clients only (a public client authenticates with
nothing, and introspection reveals who a token belongs to). An access token of the idp, unexpired, whose
user is active and admitted (or a `client_credentials` token whose client exists): `{"active": true, "sub",
"client_id", "scope", "exp", "iat", "token_type": "Bearer"}`. A refresh
token *of the calling client*, valid as at a refresh: the same, with `"token_type": "refresh_token"`.
Anything else: exactly `{"active": false}`. Any confidential client may introspect any access token: the
typical caller is an API (registered as a confidential client) checking tokens issued to a front-end
client; refresh tokens, which only their own client should hold, are limited to it.

### 14. RP-initiated logout

`GET /oauth2/logout` (in `web/oidc.go`), parameters per OIDC RP-Initiated Logout 1.0:

1. **Which client?** From `id_token_hint` (an ID token the idp signed with a published key: `typ JWT`,
   signature, `iss`; expiry *not* checked, since the hint is usually an old token) and/or `client_id`; if
   both, they must agree. A hint that fails these checks (bad signature, unknown `kid`, wrong `iss` or
   `typ`, not a JWT) gives the 400 notice page and nothing ends, the same answer as a mismatch with
   `client_id`. *Rejected:* ignoring a bad hint and falling back to the confirmation page. That is
   friendlier to an app with a stale key cache, but a hint that does not verify is either a bug the app's
   developer should see or a forgery, and silently treating it as absent hides both. The key schedule
   (Decision 12) keeps keys published long enough that a genuine hint from a recent session verifies.
2. **Where to go after?** `post_logout_redirect_uri` must be one of that client's registered post-logout
   URIs, exactly. Given without an identifiable client, or unregistered: a 400 notice page, and nothing
   ends. Same open-redirect reasoning as authorize step 1.
3. **Confirm or not?** If the hint's `sid` is the current session's id, the request comes from an app the
   user just used in this very session: end it without asking. A hint from before a re-authentication
   carries the previous session's id (Decision 8 moves the grants but not the `sid` of tokens already
   issued) and therefore gets the confirmation; the app's next refresh would have given it a current one. Otherwise, with a session present, render
   `logout.html` with the form action `/oauth2/logout` and the three parameters as hidden fields; its
   `POST` passes `CrossOriginProtection` and the per-session CSRF token like the existing sign-out form,
   and re-checks step 2. Without a session there is nothing to end: go straight to step 5.
   Why the confirmation: a bare `GET` that ends sessions can be triggered by any page (an `<img>` tag),
   logging users out at will. The hint proves the app holds a token of this session, which an arbitrary
   page does not.
4. **End**: delete the session; delete every grant with that `session_id` (online and offline: the user
   asked to sign out of the sign-in they made there); clear the cookie.
5. **Redirect** to the post-logout URI with `state` appended, or to `/login`.

The plain `/logout` page is unchanged: it ends the idp session, which ends *online* grants through
Decision 8's session check, and leaves offline grants alone, as a user who signs out of the idp's own
profile page would expect from apps they marked as "keep me connected".

*Rejected:* front- and back-channel logout (the idp calling every app's logout URL). They need per-client
logout URLs, iframes or server-to-server calls and their failure handling; the proposal defers them.

### 15. Discovery and protocol responses

`GET /.well-known/openid-configuration`, `Cache-Control: public, max-age=3600`:

```json
{
  "issuer": "https://www.idp.acmealias.org",
  "authorization_endpoint": "https://www.idp.acmealias.org/oauth2/authorize",
  "token_endpoint": "https://www.idp.acmealias.org/oauth2/token",
  "userinfo_endpoint": "https://www.idp.acmealias.org/oauth2/userinfo",
  "jwks_uri": "https://www.idp.acmealias.org/oauth2/jwks",
  "revocation_endpoint": "https://www.idp.acmealias.org/oauth2/revoke",
  "introspection_endpoint": "https://www.idp.acmealias.org/oauth2/introspect",
  "end_session_endpoint": "https://www.idp.acmealias.org/oauth2/logout",
  "response_types_supported": ["code"],
  "response_modes_supported": ["query"],
  "grant_types_supported": ["authorization_code", "refresh_token", "client_credentials"],
  "subject_types_supported": ["public"],
  "id_token_signing_alg_values_supported": ["RS256"],
  "token_endpoint_auth_methods_supported": ["client_secret_basic", "client_secret_post", "none"],
  "revocation_endpoint_auth_methods_supported": ["client_secret_basic", "client_secret_post", "none"],
  "introspection_endpoint_auth_methods_supported": ["client_secret_basic", "client_secret_post"],
  "code_challenge_methods_supported": ["S256"],
  "scopes_supported": ["openid", "profile", "email", "groups", "offline_access"],
  "claims_supported": ["sub", "iss", "aud", "exp", "iat", "auth_time", "nonce", "amr", "acr", "sid",
    "name", "preferred_username", "given_name", "family_name", "picture", "email", "email_verified", "groups"],
  "acr_values_supported": ["pwd", "mfa"],
  "prompt_values_supported": ["none", "login"],
  "authorization_response_iss_parameter_supported": true,
  "claims_parameter_supported": false,
  "request_parameter_supported": false,
  "request_uri_parameter_supported": false
}
```

`request_uri_parameter_supported` must be stated as `false`: its default in the discovery spec is `true`.
Built once at start from `IDP_PUBLIC_URL` (the platform rule: never from the `Host` header).

**CORS and cookies.** Discovery, JWKS, token, userinfo, revocation and introspection answer every request
with `Access-Control-Allow-Origin: *` and answer `OPTIONS` preflights with 204, `Access-Control-Allow-
Methods: GET, POST`, `Access-Control-Allow-Headers: Authorization, Content-Type`, `Access-Control-Max-Age:
600`; never `Access-Control-Allow-Credentials`. They do not read the session cookie, and they are mounted
*without* `CrossOriginProtection` (a browser app's `POST /oauth2/token` is cross-origin by nature). This is
safe because none of them acts on ambient authority: each is authenticated by what the request itself
carries (a code plus verifier, a secret, a bearer token), which a malicious page does not have; and `*`
without credentials makes browsers send no cookies. *Rejected:* allowing only origins derived from
registered redirect URIs. It protects nothing the above does not, and needs a lookup of every client's
origins at every preflight, before the client is even known.

`/oauth2/authorize` and `/oauth2/logout` are pages: `handler.page`'s headers, no CORS.

### 16. My applications

`GET /api/me/applications` (in `mountAPI`, behind `handler.api` like every `/api/me` endpoint):

```json
[
  {"client_id": "grafana", "name": "Grafana", "launch_url": "https://grafana.example.org/"},
  {"client_id": "wiki", "name": "Team wiki", "launch_url": "https://wiki.example.org/"}
]
```

`oidc.Service.Applications(ctx, userID)` loads the clients with a non-empty `launch_url` and their
`client_groups` rows in two queries, expands the user's groups once, applies Decision 5's rule in Go, and
sorts by name, then client id. A directory has tens of clients, not thousands; no pagination.

**My apps tab** (`apps.ts`): on load, `MeApi.applications()`; each entry a row with the app's name and the
launch URL's host in muted text, the whole row a link (`target="_blank" rel="noopener noreferrer"`: the
profile stays open, and the app gets no `window.opener` and no referrer). Empty list: "No applications
available." The kit's existing list styles are enough; no icons (clients have none, and an icon field
would be a new upload path).

### 17. The dev relying party: `development/dev rp`

`backend/cmd/rp/main.go`, about 250 lines, standard library plus the backend's own `db` and `directory`
packages. Not built into the release image (the Dockerfile builds `./cmd/idp`), but compiled by
`go vet ./...` in `check.sh`, so it cannot rot.

- **Registration**: at start it opens `IDP_DATABASE_URL` (the dev database), and through
  `directory.Service` as the system actor ensures a confidential client `dev-rp` in the root folder with
  redirect URI `https://rp.$BASE_DOMAIN/callback`, post-logout URI `https://rp.$BASE_DOMAIN/`, all three
  grant types and launch URL `https://rp.$BASE_DOMAIN/`, then rotates its secret and keeps the new one in
  memory. No admin API is needed for that, and the secret is never written anywhere. It does not migrate;
  it requires the idp to have started (compose `depends_on: idp: service_healthy`).
- **Pages** (plain HTML): `/` shows the signed-in state, the ID token's claims, the access token's claims
  and the userinfo answer, with buttons "Sign in", "Sign in (prompt=login)", "Sign in (acr_values=mfa)",
  "Sign in (offline_access)", "Refresh", "Revoke", "Sign out (RP-initiated)". `/callback` checks `state`,
  exchanges the code with the PKCE verifier, verifies the ID token (signature against the JWKS, `iss`,
  `aud`, `exp`, `nonce`) with its own few lines, independent of `internal/oidc`'s verifier, so a bug in one
  is caught by the other.
- **Network**: browser-facing URLs use the issuer `https://www.$BASE_DOMAIN`; server-to-server calls
  (token, JWKS, userinfo, revoke) go to `http://idp:8080` on the compose network, because inside a
  container `www.$BASE_DOMAIN` resolves to 127.0.0.1, the container itself. The issuer check still compares
  against the public issuer, which is what the tokens say.
- **Compose**: service `rp` (the Go dev image, `go run ./cmd/rp`), profile `rp`, Traefik route
  `Host(\`rp.${BASE_DOMAIN}\`)` (the wildcard DNS and certificate already cover it). `development/dev rp`
  runs `compose --profile rp up -d rp` and prints the URL; `dev down` and `dev reset` include the profile.

It also lists itself in My apps (it has a launch URL and is open), which demonstrates that feature
without any setup.

*Rejected:* an off-the-shelf RP (oauth2-proxy, a Keycloak test app). They need configuration files, show
little of what they received, and still need a registered client. *Rejected:* registering the client by
SQL through `dev db`: three dialects, and the secret hash by hand.

### 18. Fitting the next changes

- **`admin-api`** puts endpoints on Decision 2's functions: settings with `write` on the client, the secret
  rotation with `credentials`, the admitted groups with `write` on the client and `read` on each group.
  It renames `IDP_PUBLIC_URL` to `IDP_BASE_URL`; the issuer follows the variable, nothing else here changes.
- **The built-in admin client** (owner decision: a separate admin host signs in through this flow with a
  first-party client that is "not a directory object"). `grants.client_id` references `clients`, so that
  client needs *something* there. The simplest path for `admin-api`: `oidc.Service`'s client lookup
  (`clientBySlug`) consults a built-in entry first, and its grants are kept in `grants` under a reserved
  row created by its migration, outside the editable directory. That is `admin-api`'s decision; nothing in
  this change prevents either it or a separate grant store.
- **`admin-ui`** shows the client editor over those endpoints; the settings table of Decision 3 is its
  form.

### 19. Storage

Migration `00007_oidc` in `backend/migrations/{sqlite,postgres,mysql}`, written to the conventions
(PostgreSQL shown; MariaDB uses `CHAR(36)`, `DATETIME(6)`, `VARCHAR(n)` for indexed text and the
`utf8mb4_nopad_bin` table options; SQLite `TEXT`, `DATETIME`, `INTEGER`):

```sql
CREATE TABLE clients (
  id                UUID PRIMARY KEY,
  folder_id         UUID        NOT NULL REFERENCES folders (id),
  slug              TEXT        NOT NULL UNIQUE,      -- the OIDC client_id
  name              TEXT        NOT NULL,
  confidential      BOOLEAN     NOT NULL,             -- fixed at creation
  secret_hash       TEXT,                             -- hex SHA-256; NULL for public clients
  restricted        BOOLEAN     NOT NULL,             -- false: open; true: admitted groups only
  redirect_uris     TEXT        NOT NULL,             -- JSON array
  post_logout_uris  TEXT        NOT NULL,             -- JSON array
  grant_types       TEXT        NOT NULL,             -- space-separated
  launch_url        TEXT        NOT NULL,             -- '' for none
  groups_claim      TEXT        NOT NULL,             -- 'client' | 'all'
  groups_format     TEXT        NOT NULL,             -- 'name' | 'path'
  access_token_ttl  INTEGER,                          -- seconds; NULL: default
  online_ttl        INTEGER,
  offline_idle_ttl  INTEGER,
  offline_max_ttl   INTEGER,
  created_at        TIMESTAMPTZ NOT NULL,
  updated_at        TIMESTAMPTZ NOT NULL
);
CREATE INDEX clients_folder ON clients (folder_id);

CREATE TABLE client_groups (
  id          UUID PRIMARY KEY,
  client_id   UUID        NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  group_id    UUID        NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  created_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (client_id, group_id)
);
CREATE INDEX client_groups_group ON client_groups (group_id);

CREATE TABLE grants (
  id              UUID PRIMARY KEY,
  client_id       UUID        NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  user_id         UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  session_id      UUID        NOT NULL,               -- no FK: the session may end first
  scope           TEXT        NOT NULL,
  nonce           TEXT        NOT NULL,
  redirect_uri    TEXT        NOT NULL,
  code_challenge  TEXT        NOT NULL,
  code_hash       TEXT        NOT NULL UNIQUE,
  code_used_at    TIMESTAMPTZ,
  refresh_hash    TEXT,
  auth_time       TIMESTAMPTZ NOT NULL,
  amr             TEXT        NOT NULL,
  expires_at      TIMESTAMPTZ NOT NULL,
  max_expires_at  TIMESTAMPTZ NOT NULL,
  created_at      TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL
);
CREATE INDEX grants_client  ON grants (client_id);
CREATE INDEX grants_user    ON grants (user_id);
CREATE INDEX grants_session ON grants (session_id);
CREATE INDEX grants_expiry  ON grants (expires_at);

CREATE TABLE signing_keys (
  id            UUID PRIMARY KEY,                     -- the kid
  window_start  TIMESTAMPTZ NOT NULL UNIQUE,
  private_key   TEXT        NOT NULL,                 -- kek format, purpose idp/signing-key, AAD the kid
  public_jwk    TEXT        NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL
);
```

Lengths for MariaDB's indexed columns: `slug VARCHAR(64)`, `code_hash CHAR(64)`; `refresh_hash` is not
indexed (lookups go by grant id). `redirect_uri` and the URI lists are unindexed `TEXT`. The `ON DELETE
CASCADE` on `grants.user_id` and `grants.client_id` is the "deleting a user or a client revokes every
sign-in" rule; on `client_groups` it is the backstop for "deleting a group removes it from every gate",
which `DeleteGroup` does itself first so that it can audit the removal (Decision 2); since the gate reads
`restricted`, the cascade can never open a client. `clients.folder_id`
has no cascade, so a folder holding a client cannot be deleted even by accident below `DeleteFolder`'s
check, the same as users and groups.

## Risks / Trade-offs

- [`email_verified` is always `true`, though nobody verified the address.] → Emails are set by
  administrators or by users holding `write` on themselves. An administrator who grants self-`write` lets
  that user claim any address towards apps that link accounts by email. Documented in
  `deployment/README.md`; a verification flow can come later if self-service email changes become common.
- [A JWT access token stays valid until it expires, at most the client's `access_token_ttl`, after the user
  is disabled.] → 5 minutes by default, 1 hour at most; userinfo and introspection re-check at once.
- [Two tabs of a browser app refreshing at the same moment trigger reuse detection and sign the user out of
  that app.] → Accepted: the alternative (a grace period) weakens rotation for every client. Libraries
  serialise refreshes; the effect is one extra sign-in, silent while the idp session lives.
- [Losing `IDP_KEY_ENCRYPTION_KEY` now also loses the signing keys.] → The binary refuses to start when the
  current window's key does not decrypt, naming the key's kid and the kek id it was encrypted under (the
  `kek` error). It does *not* delete such rows by itself: a replica started with a wrong key by mistake
  would otherwise destroy the good keys of the others. The recovery, written down in
  `deployment/README.md`: `DELETE FROM signing_keys`, start, and clients pick up the new JWKS on the unknown
  `kid`; refresh tokens survive (they are hashes, not encrypted). The backup advice extends to this.
- [The first signing key's window began in the past and was not pre-published.] → Nothing was signed
  before it; clients fetch the JWKS on first use.
- [Clients can only be created through Go code until `admin-api`.] → The dev relying party registers
  itself; real deployments wait for `admin-api`, the next change.
- [A user who abandons a `prompt=login` sign-in and reopens the return URL gets a code from the old
  session.] → The ID token's `auth_time` shows it; OIDC assigns that check to the client (Decision 6).
- [`acr_values=mfa` and the "second factor needed" page: a user without a factor cannot reach that app
  until they set one up.] → Intended: the app asked for it. The page says how.
- [PKCE is required of confidential clients too; an app that does not send it fails to sign in.] → The
  common apps have a switch (Decision 6); `deployment/README.md` lists them and the error description
  names PKCE. A per-client opt-out is the documented next step if an app without PKCE support appears.
- [A logout hint from before a re-authentication asks for confirmation instead of ending at once.] →
  One extra click, in the safe direction (Decision 14).

## Migration Plan

- `00007_oidc` adds four empty tables; nothing existing changes. On first start after the upgrade,
  `Maintain` creates the current signing key before the listener opens.
- No new setting. `IDP_KEY_ENCRYPTION_KEY` (required since `mfa`) now also protects signing keys.
- Rollback: the previous image refuses a database at a newer schema version, by design; rollback is
  "restore the backup", as for every migration.

## Open Questions

None.
