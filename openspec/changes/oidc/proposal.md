## Why

After `directory`, `login`, `access-control`, `profile` and `mfa`, the idp knows its users, lets them sign
in with a password, a second factor or a passkey, and shows them their own profile. No application can use
any of that yet: there is no protocol through which an app such as a wiki, Grafana or an internal tool
asks "who is this browser?" and gets a trustworthy answer. That protocol is **OpenID Connect** (OIDC), and
it is the whole purpose of the project (proposal `docs/proposals/idp-core`, § 6). This change makes the idp
an OIDC provider.

The words used throughout this change, each with what it means here:

- **Relying party (RP)** or **client**: an application that lets the idp sign its users in. Each client is
  registered in the idp with a **client id** (a short slug such as `wiki`) and, if it can keep a secret
  (it runs on a server), a **client secret**. A client that can keep a secret is **confidential**; one
  that cannot (a single-page app in the browser, a desktop tool) is **public**.
- **Authorization code flow**: the browser dance by which a user signs in to a client. The client sends
  the browser to the idp's **authorize** endpoint (`/oauth2/authorize?client_id=wiki&…`); the idp makes
  sure the user is signed in (its own `/login`), then sends the browser back to the client's registered
  **redirect URI** (`https://wiki.example.org/callback?code=…`) with a one-time **authorization code**.
  The client's server then trades that code at the **token** endpoint (`/oauth2/token`) for tokens.
- **PKCE** (Proof Key for Code Exchange, RFC 7636, said "pixie"): the client invents a random
  **code verifier**, sends only its SHA-256 hash (the **code challenge**) with the authorize request, and
  must present the verifier itself when trading the code. A code stolen on the way back is worthless
  without the verifier.
- **Tokens**: an **ID token** tells the client who the user is (a signed JSON Web Token, JWT, carrying
  **claims** such as `sub`, the user's id, and `email`); an **access token** lets the client call APIs
  (here: the idp's **userinfo** endpoint) on the user's behalf for a few minutes; a **refresh token** lets
  the client get new tokens later without sending the user through the browser again.
- **Scope**: what the client asks for, as a space-separated list in the authorize request: `openid`
  (required), `profile`, `email`, `groups`, `offline_access`. Each scope unlocks a fixed set of claims.
- **The client gate**: which users may sign in to a client at all. A client is either **open** (every
  active user gets in) or **restricted** (only members of one of its admitted groups get in). Open or
  restricted is its own setting, not inferred from an empty group list: a restricted `wiki` whose only
  admitted group `wiki-editors` is deleted admits nobody, rather than silently admitting everyone.

It comes now, after `mfa`, because tokens must say how the user signed in (`amr`, `acr`, recorded on the
session since `mfa`) and an application may demand a second factor (`acr_values=mfa`); and before
`admin-api`, because an admin app on a separate admin host signs in through exactly this flow.

## What Changes

- **OIDC endpoints**, on the base host (`IDP_PUBLIC_URL`, which is the **issuer**: the identifier every
  token names as its maker):
  - `GET /.well-known/openid-configuration` (**discovery**: a JSON document listing the endpoints and
    exactly the features below, so client libraries configure themselves);
  - `GET /oauth2/authorize` (sign-in for a client, authorization code with PKCE, `prompt`, `max_age`,
    `acr_values`);
  - `POST /oauth2/token` (grant types `authorization_code`, `refresh_token`, `client_credentials`);
  - `GET /oauth2/jwks` (the public keys tokens are signed with);
  - `GET|POST /oauth2/userinfo` (the signed-in user's claims, for an access token);
  - `POST /oauth2/revoke` (RFC 7009) and `POST /oauth2/introspect` (RFC 7662);
  - `GET|POST /oauth2/logout` (**RP-initiated logout**: a client sends the browser here to sign the user
    out of the idp as well, then gets it back).
- **Clients are directory objects.** A client sits in a folder like a user or a group, so the existing
  folder ACLs decide who may manage it, moves and deletes work as for any object, and every change is
  audited. Its settings: client id (slug), name, confidential or public (both fixed at creation), redirect
  URIs, post-logout redirect URIs, allowed grant types, a **launch URL**, token lifetimes, the groups-claim
  mode, open or restricted, and the groups admitted by the gate. The directory validates the settings
  itself on every write. A confidential client's secret is 256 random bits, shown once, stored as a
  SHA-256 hash, and can be rotated. There is **no HTTP API to manage clients in this change**: the
  directory service gains the Go functions, and `admin-api` puts endpoints on them.
- **Tokens**: access and ID tokens are RS256-signed JWTs valid 5 minutes by default; refresh tokens are
  opaque random strings, rotated on every use, and presenting an old one revokes the whole sign-in's
  tokens. A sign-in without `offline_access` keeps its refresh token only while the idp session lives
  (at most 8 hours); with `offline_access` it slides 30 days at a time up to 90. Every lifetime can be
  overridden per client.
- **Claims are fixed by scope**: `sub` (the user's UUID); `profile`: `name`, `preferred_username`,
  `given_name`, `family_name` and **`picture`** (the absolute URL of the user's avatar, when they have
  one); `email`: `email`, `email_verified`; `groups`: the user's groups, by default only those the client
  lists, by name or by path per client. Every user token carries `auth_time`, `amr`, `acr` and `sid`.
- **Signing keys** are RSA-2048, stored encrypted under `IDP_KEY_ENCRYPTION_KEY` (from `mfa`), and rotate
  on a fixed 30-day schedule that every replica computes from the clock alone, so several replicas need no
  coordination.
- **My applications.** Clients get an optional **launch URL** (decided in design.md: a plain home URL of
  the app, not OIDC's `initiate_login_uri`). The new `GET /api/me/applications` lists the clients with a
  launch URL that the gate admits the caller to, and the profile app's **My apps** tab, an empty state
  until now, shows them as links.
- **Storage**: tables `clients`, `client_groups`, `grants` (one row per sign-in to a client, holding its
  code and current refresh token), `signing_keys`; migration `00007_oidc` in all three dialects.
- **Dev stack**: `development/dev rp` starts a tiny test relying party at `https://rp.$BASE_DOMAIN`
  (`backend/cmd/rp`, not part of the release image) that registers itself as client `dev-rp` and walks
  through sign-in, refresh, userinfo and logout, so the whole flow can be tried by hand. It also appears
  in My apps.
- No new setting, no new dependency: JWTs are signed and verified with Go's standard library.

## Capabilities

### New Capabilities

- `oidc`: the OpenID Connect provider: discovery, authorization with PKCE and the client gate, the token
  endpoint and its three grant types, refresh-token rotation, token format and claims, signing keys and
  their rotation, userinfo, revocation, introspection, RP-initiated logout, and client settings.

### Modified Capabilities

- `directory`: clients become directory objects ("Folder tree", "Move", "Delete" now name clients; a new
  "Clients" requirement for the client id, name, secret and admitted groups).
- `access-control`: "ACL entries" gains the scenario "Client as principal". The requirement text already
  says a principal is a user, a group or a folder, but `access.Grant` never had to check it: until now
  `directory.Locate` found nothing else. Once `Locate` finds clients, `Grant` would store an entry with a
  client as principal, so it gains an explicit kind check (refused as invalid, naming `principal`).
- `profile`: the My apps section lists the user's applications ("Profile app"); a new "My applications"
  requirement for `GET /api/me/applications`.

Otherwise `access-control` is unchanged: an ACL entry already targets "a directory object", which now
includes clients, and the permission names cover client management (`write` for settings, `credentials`
for the secret) once `admin-api` adds the endpoints. `authentication` is unchanged in its spec; in code,
`completeLogin` gains a hook through which a re-authentication of the same user moves that user's
sign-ins to the new session (design.md Decision 8). Its spec needs nothing new: `/login`'s return target
already accepts `/oauth2/authorize?…` (its scenario "Own path with a query" names it), and sessions already
record `auth_time`, `amr` and `acr`. `platform` is unchanged: the issuer is `IDP_PUBLIC_URL` under the
existing "Absolute URLs from configuration", and signing keys fall under the existing "Key encryption key".

## Impact

- New: `backend/internal/oidc/` (the provider: clients' protocol settings, the gate, grants, codes and
  refresh tokens, JWT signing and verification, signing keys and their rotation, claims, the machine
  endpoints), `backend/internal/directory/clients.go`, `backend/internal/web/oidc.go` (the browser
  endpoints `/oauth2/authorize` and `/oauth2/logout`), `backend/cmd/rp/` (the dev relying party),
  migration `00007_oidc` in `backend/migrations/{sqlite,postgres,mysql}`.
- Changed: `internal/directory` (kind `client` in `Locate`, `Kind`, `Move`, `DeleteFolder`; `DeleteGroup`
  audits the admitted-group removal per client; a hook `EndGrants` beside `EndSessions`), `internal/access`
  (`Grant` refuses a principal that is not a user, group or folder), `internal/auth` (a session validity
  check by id for online grants; the hook `SessionRotated` in `completeLogin`), `internal/web` (`/api/me/applications`, the
  logout template gains the RP-logout fields, notice pages for "no access" and "second factor needed"),
  `cmd/idp/main.go` (wiring, key maintenance before serving), the profile app (`apps.ts`, `me-api.ts`),
  `development/dev` (`rp`), `development/docker-compose.yml` (service `rp`, profile `rp`, route
  `rp.$BASE_DOMAIN`), `docs/development.md`, `deployment/README.md` (OIDC endpoints, back up the
  key encryption key: it now also protects the signing keys).
- Not in this change: HTTP endpoints to create and edit clients, and the built-in admin client for a
  separate admin host (both `admin-api`); consent screens, the implicit and hybrid flows, the device code
  grant, front- and back-channel logout, `private_key_jwt`, request objects (see design.md, Non-Goals).
