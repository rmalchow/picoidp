## Context

What exists on `main` after `foundation`, `directory`, `login` and `access-control`:

- One binary, `backend/cmd/idp`. `internal/server.New(sqlDB, log, mount...)` builds a plain
  `http.ServeMux`; `internal/web.Mount(web.Deps{Auth, TrustedProxies, Log})` adds the server-rendered pages
  to it: `/`, `/login`, `/logout`, `/password/forgot`, `/password/reset`, and `/account` with its two forms
  `POST /account/password` and `POST /account/sessions/end` (`internal/web/pages.go`,
  `templates/account.html`). Every page goes through `handler.page`, which sets `Cache-Control: no-store`,
  `Referrer-Policy: no-referrer`, `nosniff` and a strict CSP, and looks up the session cookie
  `__Host-idp_session` through `auth.Service.Session`. `http.CrossOriginProtection` (Go 1.25+, refuses a
  non-GET request whose `Sec-Fetch-Site` or `Origin` says "another site") wraps every page; the sign-out and
  account forms also carry a session-bound token (`csrf.go`).
- `auth.Service` already has everything the account page used: `Sessions(userID)`,
  `EndSession(userID, sessionID)` (scoped to the user, so a foreign id ends nothing),
  `ChangePassword(cur, current, new, client)` (current password through the throttle, other sessions and
  the pending reset row deleted, audited `user.password.set` with `{"via":"change"}`).
- `directory.Service.UpdateUser(ctx, actor, id, UserPatch)` changes `username`, `email`, `display_name`,
  `given_name`, `family_name` (and admin-only `enabled`, `expires_at`), validates, checks uniqueness and
  records `user.update` with old and new values, all in one transaction.
- `access.Service.CanUpdateUser(ctx, actor, userID, patch)` implements the self-service rule of the
  `access-control` spec: true when the actor is the user and the patch touches only the three name fields,
  otherwise exactly when the actor holds `write` on the user. Nothing calls it yet; `cmd/idp` creates the
  access service and discards it (`_ = access.New(gdb, dir)`).
- Migrations go up to `00004_access_control`. There is no `frontend/` directory yet; `.gitignore` already
  reserves `frontend/node_modules/`, `frontend/.angular/` and an `adminui/dist` placeholder from the
  foundation's guess at the layout.

The owner's decisions this change implements (2026-12-02): the sign-in flow stays server-rendered; "My
profile" is an Angular app at `/profile` on the base host; it contains only the user's own profile with
security settings and "My applications"; self-edit of names and avatar needs no grant, username and email
need `write`; the avatar is one small image per user, validated server-side, stored portably in the
database, served from a stable URL; `/api/me/…` is always on the base host with the session cookie, the
rest of `/api` is the admin API; `/account` redirects to `/profile`, `/` sends a signed-in user to
`/profile`; `frontend/` is one workspace with two apps sharing a kit trimmed from `../katalog`.

Vocabulary used below, each with what it stands for here:

- **Base host / admin host.** Today there is one host, `https://www.idp.acmealias.org` (`IDP_PUBLIC_URL`).
  `admin-api` will rename that setting to `IDP_BASE_URL` and add an optional `IDP_ADMIN_URL` (e.g.
  `https://admin.idp.acmealias.org`) on which the admin app and the admin API are served instead. Whatever
  this change serves (`/profile/`, `/api/me/…`, `/avatars/…`) belongs on the base host in both layouts.
- **Entry page.** The one HTML file of an Angular app, `index.html`. It loads hashed bundles such as
  `main-7Q2ZK4LD.js`; the router inside the app then shows the view for the address bar's path.
- **SPA fallback.** Because the app's paths (`/profile/security`) are not files, the server answers every
  unknown path under `/profile/` that does not look like a file name with the entry page; otherwise a
  reload or a bookmark gives 404 (Decision 3 has the exact rule).
- **Content hash.** Angular's production build names bundles after a hash of their content
  (`outputHashing: "all"`), so a changed file gets a new name and the old one can be cached forever.
- **Entity tag (ETag).** An opaque version string a server sends with a response; the browser sends it back
  in `If-None-Match` and gets `304 Not Modified` without a body when nothing changed.

## Goals / Non-Goals

**Goals:**

- A signed-in user lands on `/profile/` and can see and edit their names, set and remove an avatar, change
  their password and end sessions, in an Angular app that `mfa` and `oidc` extend.
- One binary still: the app is embedded, a checkout without Node still builds the Go side, and the release
  image always carries the app.
- `/api/me/…` is small, JSON, acts on the caller only, and is safe against cross-site requests without
  extra tokens.
- Avatars are safe to serve publicly and work as an OIDC `picture` URL later.
- The dev loop has hot reload for the app on the real origin, so the session cookie works.

**Non-Goals:**

- **My applications content** (`GET /api/me/applications`, launch URLs): `oidc`. The My apps section is an
  empty state here.
- **TOTP, passkeys, recovery codes** in the Security section: `mfa`.
- **`IDP_BASE_URL`/`IDP_ADMIN_URL` and host routing**: `admin-api`. This change only puts nothing on paths
  that would have to move (Decision 11).
- **`DELETE /api/users/{id}/avatar`** (an administrator removing someone's avatar): `admin-api`. This change
  provides the rule (`access.CanChangeAvatar`) and the directory write.
- **The admin app**: `admin-ui`, on this change's workspace and kit.
- **Email verification** when a user with `write` on themselves changes their email: `oidc` decides about
  `email_verified`.
- **Image cropping UI.** The app scales a picked image to a 256×256 square centre crop before upload; there
  is no crop editor.

## Decisions

### 1. The workspace and the kit

```
frontend/
  angular.json            projects: profile (application); admin comes with admin-ui
  package.json            Angular ~22.3, lucide 1.70.0, @fontsource-variable/roboto-condensed 5.3.0,
  package-lock.json       vitest, typescript ~6.0 — the versions katalog pins
  tsconfig.json           paths: { "@idp/kit": ["projects/kit/src/index.ts"] }
  projects/
    kit/src/              styles/_tokens.scss, _base.scss, _forms.scss, theme.ts, theme-button.ts,
                          icon.ts, icons.ts, tabs.scss, index.ts
    profile/src/          main.ts, index.html, styles.scss, app/…
  scripts/check.sh        npm ci when needed; ng build profile; ng test profile --watch=false
```

**The kit is source, not a library.** It is a folder imported through a TypeScript path alias
(`import { Theme } from '@idp/kit'`) and an SCSS include path, compiled as part of each app. katalog's
`projects/shared` works the same way.
*Rejected:* an Angular library project built with `ng-packagr`: a second build step and a `dist` to keep in
sync, for code that only two apps in the same workspace ever consume.

**What is trimmed in, from `../katalog/frontend/projects/shared/src`:** `styles/_tokens.scss` (colour,
spacing, radius and type tokens for light and dark), `_base.scss`, `_forms.scss`, `theme.ts` (the
System → Light → Dark cycle, stored in `localStorage` under `idp.theme`), the theme button, `icon.ts` and an
`icons.ts` that imports only the icons the profile app uses (`user`, `shield`, `app`, `logout`, `upload`,
`delete`, `check`, `x`, `sun`, `moon`, `monitor`, `key`), and the tab navigation styles. Roboto Condensed
comes from `@fontsource-variable/roboto-condensed` in `angular.json`'s `styles`, so the font is bundled and
self-hosted. **Left out:** the CDK overlay, tooltips, toasts, menus, side navigation, code highlighting,
markdown, paging, katalog's API and session services and all katalog branding. The profile app has one top
bar and three tabs; none of that is needed. `admin-ui` may pull more in when it needs it.
*Rejected:* depending on katalog's kit as a package: it is not published, and the two projects version
independently.

**Two apps, not one.** The admin app must be servable from a separate host (owner decision) and must not
ship to every user; the profile app must stay small. Two Angular projects in one workspace share
`node_modules`, the kit and the toolchain, and build to two independent outputs.
*Rejected:* one app with an `/admin` route: admin code in every user's bundle, and one build that would
have to know at runtime which host it is on.

**Tests**: vitest through Angular's `@angular/build:unit-test` builder, as in katalog. Basic only (testing
policy): the user-agent summary (Decision 8) and the 401 handling (Decision 4).

### 2. Embedding, and builds without Node

```
backend/internal/spa/
  spa.go                 //go:embed all:dist   → var dist embed.FS
                         func App(name string) (fs.FS, bool)   // dist/<name>, ok when index.html exists
                         func Handler(app fs.FS, gate func(w, r) bool) http.Handler
  dist/.gitkeep          committed; everything else in dist/ is git-ignored
  dist/profile/          written by `ng build profile` (angular.json outputPath, browser: "")
```

`angular.json` sets the profile project's `outputPath` to
`{ "base": "../backend/internal/spa/dist/profile", "browser": "" }` (the second key stops Angular from adding
its own `browser/` subfolder) and `baseHref` to `/profile/`.

**Why `all:dist` and a `.gitkeep`.** `go:embed dist` fails to compile when the directory holds no
embeddable file, and it skips names starting with `.`. `all:` includes dot files, so the committed
`.gitkeep` alone makes the pattern valid. `go vet`, `check.sh` and `dev test` therefore never need Node.
`spa.App("profile")` reports `ok == false` when `dist/profile/index.html` is absent, and `web` then
answers every `/profile/…` request with `503` and the text `the profile app is not built into this
binary (run ng build profile)`. That is the `platform` requirement "Embedded web apps".
*Rejected:* a build tag (`-tags ui`) choosing between a real and a stub embed: two code paths, and an
untagged release build would silently ship the stub. *Rejected:* serving from a directory on disk
(`IDP_UI_DIR`): a new setting, and an image whose binary and files can drift apart.

**`.gitignore`**: the foundation's `backend/internal/adminui/dist/*` lines become
`backend/internal/spa/dist/*` and `!backend/internal/spa/dist/.gitkeep`. **Air** (dev hot reload) gets
`exclude_dir = ["internal/spa/dist"]`, so a local `ng build` does not restart the dev binary in a loop.

**The release image** (`deployment/Dockerfile`) gains a first stage:

```dockerfile
FROM node:24-alpine AS uibuild
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY frontend/ ./
RUN node_modules/.bin/ng build profile      # writes ../backend/internal/spa/dist/profile
```

and the Go stage (`WORKDIR /src`) copies the build in **after** `COPY backend/ ./` and before `go build`:

```dockerfile
COPY backend/ ./
COPY --from=uibuild /src/backend/internal/spa/dist ./internal/spa/dist
```

A frontend that does not build fails the image build, which is the "release image always carries every
app" rule. `Dockerfile.dockerignore` lets `frontend/` in, minus `frontend/node_modules` and
`frontend/.angular`, and keeps a developer's local build out of the context: `backend/internal/spa/dist/*`
is excluded (the `.gitkeep` may stay). Otherwise `COPY backend/` would bring a stale local
`dist/profile` into the Go stage, and an app the image does not rebuild (or a file the fresh build no
longer produces) would ship mixed with the fresh one. The uibuild stage's `dist` holds only what
`ng build` wrote, so the order above makes the fresh build the only one. `deployment/build.sh` (without
`PUSH`) is the check that the image builds (tasks 8.1).
*Rejected:* committing the built files: generated artefacts in review diffs, and a build that can be stale
relative to its sources.

**CI** (`.gitlab-ci.yml`): a `frontend:check` job on `node:24-bookworm-slim` runs
`frontend/scripts/check.sh` (build and tests), with an npm cache; `images` needs it. Locally
`development/dev ui-check` runs the same script in the same image.

### 3. Serving `/profile/`

`web.Mount` registers `GET /profile/` (Go's mux then redirects `GET /profile` to `/profile/` by itself) with
`spa.Handler(app, gate)`:

| Request | Answer |
|---|---|
| `/profile/main-7Q2ZK4LD.js` (a regular file of the build, name with a content hash) | the file; `Cache-Control: public, max-age=31536000, immutable` |
| `/profile/favicon.svg` (a regular file without hash) | the file; `Cache-Control: no-cache` |
| `/profile/chunk-OLD12345.js`, `/profile/media/x.woff2` (last segment has an extension, no such file) | `404`, text |
| `/profile/`, `/profile/security`, `/profile/index.html`, `/profile/media/` (a directory), with a session | `index.html`; `Cache-Control: no-store` |
| same, without a session | `303` to `/login?return=/profile/security` (the path, encoded as below) |
| any of the above when the build is missing | `503`, text |

**Implementation note (deviation).** The handler is `spa.Handler(name, app, gate)`, mounted as
`GET /profile/{path...}`: it reads the path below the app from the `{path...}` wildcard, so the gate still
sees the full request path for the return target (an `http.StripPrefix` in front would have rewritten
it), and `name` goes into the 503 text. Go's mux still redirects `GET /profile` to `/profile/`.
`web.Deps` has an optional `Profile fs.FS` (nil: the embedded build), so the handler tests use an
in-memory `fstest.MapFS` instead of a real build.

**How a path is classified.** `spa.Handler` does not use `http.FileServerFS`, which would list directories
and redirect `/index.html` to `./` on its own. It cleans the path below `/profile/`, then `fs.Stat`s it in
the embedded app:

1. A regular file other than `index.html` is served with `http.ServeContent` (type from the extension,
   `Range` and `If-Modified-Since` for free).
2. `index.html` itself and directories are never served as files: they are the entry page, behind the
   gate, `no-store`. Otherwise `GET /profile/index.html` would skip both the gate and `no-store`.
3. No such file, and the last segment contains a `.`: `404`. This is a stale asset, typically a lazy
   `chunk-XXXXXXXX.js` requested by a tab that stayed open across a deploy; answering it with the entry page
   (as `text/html`) or a redirect to `/login` would make the browser fail with a confusing MIME error
   instead of a plain 404, which Angular's router reports as a chunk load failure. The app's own routes
   (`apps`, `profile`, `security`) contain no dot, so they never hit this rule.
4. Anything else: the entry page (the SPA fallback), behind the gate.

**The return target in the redirect** is the request's path, escaped as a query value except for `/`:
`"/login?return=" + strings.ReplaceAll(url.QueryEscape(p), "%2F", "/")`. `/profile/security` therefore
reads literally as in the spec scenario, while a `&`, `#`, `?` or `%` that the path decodes to stays escaped
and cannot cut off or add query parameters. `/login` applies `safeReturn` to whatever it receives anyway.
*Rejected:* inserting the path unescaped: harmless only because of `safeReturn`, and a decoded `&` would
truncate the target. *Rejected:* plain `url.QueryEscape`: correct, but `%2Fprofile%2Fsecurity` makes every
log line and test harder to read for no gain.

"Has a content hash" is decided by the name pattern Angular produces (`-[A-Za-z0-9_-]{8}\.(js|css)$`, which also covers lazy chunks such as `chunk-BWe1W-nE.js`, and the font
files under `media/`); a misjudged file only gets `no-cache` instead of a year, which is harmless.

**Why the gate on the entry page.** Without it a signed-out visitor would load the app, which would call
`/api/me`, get 401 and only then go to `/login`: a visible flash and a wasted round trip. The server already
knows. The app still handles 401 itself (Decision 4), because a session can end while the app is open, and
because in dev the entry page comes from `ng serve`, which knows nothing about sessions.
*Rejected:* gating the bundles too: they contain no user data, and a gate on them would break the login
redirect's own asset loads for nothing.

**Headers on every `/profile/` response**: `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`
and

```
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline';
  img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; object-src 'none';
  base-uri 'self'; form-action 'self'; frame-ancestors 'none'
```

- `script-src 'self'`: Angular's production bundles are external files; no inline script is needed if the
  build's critical-CSS inlining is off (`"optimization": {"styles": {"inlineCritical": false}}`), because
  that feature loads the stylesheet with an inline `onload=` handler.
- `style-src 'unsafe-inline'`: Angular inserts each component's styles as `<style>` elements at runtime.
  Inline *styles* cannot run code; the remaining risk is CSS-based data exfiltration after an HTML
  injection, which Angular's template escaping already prevents.
  *Rejected:* a per-request nonce (`ngCspNonce` on the root element): the server would have to rewrite
  `index.html` on every request, for a marginal gain.
- `img-src data: blob:`: the avatar preview before upload is a `blob:` URL; lucide icons are inline SVG.

### 4. The self-service API: where it lives, how it authenticates, how it fails

**Package.** The handlers live in `internal/web` (`me.go`), next to the pages, not in a new `internal/api`.
They share the session lookup, the cookie helpers (`clearCookie` when the current session is ended), the
client address (`clientIP`, which the throttle needs) and `CrossOriginProtection`. `web.Deps` gains
`Dir *directory.Service` and `Access *access.Service`; `cmd/idp` stops discarding the access service.
*Rejected:* a separate `internal/api` package now: it would need the session middleware and cookie helpers
exported from `web`, for four endpoints. `admin-api` decides where the admin API lives; `/api/me/…` stays
with the user side because it follows the base host in both layouts.

**Routes**:

```
GET    /api/me                     own profile                       200
PATCH  /api/me                     self-edit (application/json)      200 profile | 403 | 409 | 422
PUT    /api/me/avatar              image body (image/png|jpeg|webp)  204 | 413 | 415 | 422
DELETE /api/me/avatar                                                204
POST   /api/me/password            {"current","new"} (json)          204 | 400 | 422 | 429
GET    /api/me/sessions                                              200 [session…]
DELETE /api/me/sessions/{id}                                         204
```

**Authentication.** A wrapper like `handler.page`, minus the HTML: it reads `__Host-idp_session`, calls
`auth.Service.Session`, and answers `401 {"error":"unauthenticated"}` without a valid session (also clearing
a cookie that names an ended session, as the pages do). No redirects from the API: the app decides. The
app's HTTP interceptor turns any 401 into `location.assign('/login?return=' + encodeURIComponent(path))`,
where `path` is the current `/profile/…` path.

**Cross-site requests.** Three layers, none of them a token:

1. `http.CrossOriginProtection` wraps the API as it wraps the pages: a `PATCH` with
   `Sec-Fetch-Site: cross-site` (or an `Origin` that does not match the host, for older browsers) is 403.
2. Bodies must carry the declared content type: `application/json` for `PATCH /api/me` and
   `POST /api/me/password`, an `image/*` type for the avatar, else 415. A cross-site HTML form can only send
   `application/x-www-form-urlencoded`, `multipart/form-data` or `text/plain`, so it can never produce an
   acceptable request, even in a browser too old for layer 1.
3. `PATCH`, `PUT` and `DELETE` can only come from script, and a cross-origin script needs a CORS
   preflight, which the idp never answers positively (there is no CORS anywhere, owner decision).

*Rejected:* the session-bound form token the pages use, sent as a header (double submit): it would have to
reach the app somehow (a cookie readable by script, or an endpoint), and protects against nothing the three
layers above leave open.

**Errors** of the defined endpoints are one JSON shape, `{"error": code, "message": text, "field": name?}`:

| Status | `error` | When |
|---|---|---|
| 401 | `unauthenticated` | no valid session |
| 403 | `forbidden` | cross-origin (the API's `CrossOriginProtection` gets a JSON deny handler through `SetDenyHandler`), or a field the caller may not change |
| 400 | `wrong_password` | `POST /api/me/password` with a wrong current password |
| 400 | `bad_request` | malformed JSON, unknown field, wrong type |
| 409 | `conflict` | `directory.ConflictError` (`field`: `username` or `email`) |
| 413 | `too_large` | avatar body over 256 KiB |
| 415 | `unsupported_media_type` | wrong `Content-Type` |
| 422 | `invalid` | `directory.InvalidError` or `auth.PasswordError` (`field`, `message` from the rule) |
| 429 | `throttled` | `auth.ThrottledError`, with `Retry-After` |

Every response of the defined endpoints carries `Cache-Control: no-store` and `nosniff`. A path under
`/api/me/` that names no endpoint, or a method an endpoint does not have (`POST /api/me`), is answered by
Go's mux with its plain-text 404 or 405; the spec's JSON error rule covers the defined endpoints only.
*Rejected:* a JSON catch-all for `/api/me/`: one more handler and a second method table to keep in step
with the routes, for answers the app never provokes (it only calls the routes above), and the plain-text
answer carries no user data, so `no-store` does not matter there. The JSON decoder uses
`DisallowUnknownFields`, so a typo such as `{"displayname": "…"}` is an error rather than a silent no-op.
Body size is capped with `http.MaxBytesReader` (64 KiB for JSON, 256 KiB + 1 byte for the avatar so that
"over the limit" is detectable).

### 5. Own profile and self-edit

`GET /api/me` for alice:

```json
{
  "id": "0193b2c4-5e6f-7a8b-9c0d-1e2f3a4b5c6d",
  "username": "alice",
  "email": "alice@example.org",
  "display_name": "Alice",
  "given_name": "Alice",
  "family_name": "Smith",
  "avatar_url": "/avatars/0193b2c4-5e6f-7a8b-9c0d-1e2f3a4b5c6d?v=3f9a1c2b",
  "editable": ["display_name", "given_name", "family_name"]
}
```

- `editable` is the three name fields always, plus `username` and `email` when
  `access.Can(ctx, alice, Write, alice)`. The app renders username and email read-only when they are not
  listed. This mirrors the "effective permissions" idea of `access-control` (the server tells the UI what is
  allowed, so there is no second permission mapping in the client).
- `avatar_url` is `null` without avatar. The `?v=` is the first eight hex digits of the stored image's
  digest; the server ignores it. It exists because a browser may keep showing an `<img>` from its in-memory
  image cache for the same URL within one page, even after an upload; a new `v` forces the new image. The
  stable URL that `oidc` will emit is the same path without the query (Decision 7).
- `enabled`, `expires_at` and the folder are not returned: the profile app has no use for them, and
  `admin-api` owns the full user representation.

`PATCH /api/me` takes any subset of `username`, `email`, `display_name`, `given_name`, `family_name`, maps
it to a `directory.UserPatch`, asks `access.CanUpdateUser(ctx, actor, alice.ID, patch)` and, when allowed,
calls `dir.UpdateUser(ctx, actor, alice.ID, patch)` with `actor = {ID: alice.ID, Name: "alice"}`. A refusal
is one 403 for the whole patch: `{"display_name":"Alice Smith","email":"a@x.org"}` without `write` changes
nothing, exactly as the `access-control` scenario "Own email" says. The response is the profile as `GET`
returns it, so the app needs no second request.

**Unchanged fields are dropped before the check.** `access.CanUpdateUser` counts any `username` or `email`
present in the patch as a change, whatever its value. A client that sends the whole form back
(`{"username":"alice","email":"alice@example.org","display_name":"Alice Smith"}`) would therefore get 403
for a pure name edit. The handler already holds the caller's `directory.User` (from the session lookup,
`auth.Current.User`), so before calling `CanUpdateUser` it removes every field whose value equals the
current one; an empty patch then answers the current profile without a write. The app on its side sends
only the fields it lists in `editable` that the user actually changed (tasks 6.4), but the server does not
rely on that.
*Rejected:* only requiring the app to send changed fields: any other client (a script with `curl`, the
next version of the app) would trip over the same 403, and the comparison costs one line per field.
*Rejected:* changing `CanUpdateUser` to compare values: it would need the current user, and `access` would
then read the user row that the caller has already read.

**Email change and pending reset links.** A user who holds `write` on themselves can change their email
through the session alone. A reset link already mailed to the old address must not stay usable after
that: whoever controls the old mailbox is no longer meant to control the account. `directory.Service` gets
a second hook next to `EndSessions`, `EmailChanged func(tx *gorm.DB, userID uuid.UUID) error`, set by
`auth.New` to delete the user's `password_resets` row; `UpdateUser` calls it in its transaction whenever
`email` is among the changes. This covers `PATCH /api/me` and, later, `admin-api`'s user update alike. It
is the authentication delta's "Password reset" addition.
*Rejected:* re-entering the current password (`current_password` in the body) for a username or email
change. A stolen session cookie of someone who holds `write` on themselves (in practice an administrator,
since a plain user has no grant on their own account) already reaches the whole admin API, where it can do
far more than change an email; a password prompt on this one form would protect nothing the cookie does not
already open. Step-up re-authentication for sensitive actions, if wanted, belongs to `mfa`, which owns the
second factor such a prompt would ask for. *Rejected:* ending the user's other sessions on an email
change: it does not change how anyone signs in (the password stays), so it would only annoy.

The permission check and the write are two steps, not one transaction: a `write` grant revoked in the
millisecond between them would still let one email change through. That is the same window every
check-then-act API has, it needs a concurrent administrator, and the audit event records who did it.
*Rejected:* moving the check into `directory.UpdateUser`'s transaction: `directory` is deliberately
permission-free ("the service trusts its caller") and `access` depends on `directory`, not the other way.

### 6. Avatar storage

**Table** `avatars`, migration `00005_avatars`:

```sql
-- postgres                                   -- mysql: CHAR(36), VARCHAR(16), MEDIUMBLOB, CHAR(64),
CREATE TABLE avatars (                        --        DATETIME(6), InnoDB utf8mb4_nopad_bin
  user_id       UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  content_type  TEXT        NOT NULL,         -- image/png or image/jpeg
  data          BYTEA       NOT NULL,         -- sqlite: BLOB
  digest        TEXT        NOT NULL,         -- hex SHA-256 of data: the ETag
  updated_at    TIMESTAMPTZ NOT NULL
);
```

GORM maps `[]byte` to all three blob types without dialect code. MariaDB's `BLOB` holds only 64 KiB, so
`MEDIUMBLOB` (16 MiB); a re-encoded 512×512 PNG stays well under 1 MiB, far below the default 16 MiB
`max_allowed_packet`.
*Rejected:* a column on `users`: every user read (`take`, every session lookup through `dir.User`) would
drag the bytes along unless every query listed columns, and `directory.User` is the struct `admin-api`
turns into JSON. *Rejected:* files on disk or object storage: not portable between replicas, a second thing
to back up, and a new setting. The proposal's "stored in the database, portably" settles it.

**Rules and pipeline** (`directory/avatar.go`, `NormalizeAvatar(data []byte) (Avatar, error)`):

1. Size: at most 256 KiB (the HTTP layer refuses larger bodies with 413 before reading them whole).
2. `image.DecodeConfig` with the PNG, JPEG (standard library) and WebP (`golang.org/x/image/webp`) decoders
   registered: format must be `png`, `jpeg` or `webp`, width and height between 1 and 512. This reads only
   the header, so a 256 KiB file that claims 30000×30000 pixels (a *decompression bomb*, which would need
   3.6 GB of memory to decode) is refused before any pixel is allocated.
3. `image.Decode` in full: a truncated or corrupt file fails here.
4. Re-encode: JPEG input → `jpeg.Encode` at quality 90; PNG and WebP input → `png.Encode`. The declared
   `Content-Type` of the upload plays no part (profile spec scenario "Declared type ignored"; the
   directory function has no declared type at all, only bytes).
5. `digest = sha256(output)`.

Why re-encode rather than store what was uploaded: a phone JPEG carries EXIF metadata, often with the GPS
position where it was taken, and the avatar is served publicly; and a *polyglot* (a file that is a valid
PNG and also contains HTML or script after the image data) is reduced to pixels. Output is PNG or JPEG
only, because the Go ecosystem has a WebP decoder but no encoder; WebP input therefore becomes PNG.
*Rejected:* stripping metadata chunk by chunk per format: three parsers to get right instead of one decoder
and one encoder. *Rejected:* `golang.org/x/image/draw` to scale down large images on the server: the app
already scales (below), and other clients can be told "at most 512 pixels".

**The app scales before upload**: it draws the picked file into a 256×256 canvas (centre crop) and uploads
`canvas.toBlob(cb, 'image/jpeg', 0.9)`. A 4000×3000 phone photo of 3 MB thus arrives as a JPEG of a few
tens of KiB instead of being refused, and is stored as JPEG. Browsers apply EXIF orientation when drawing,
so the photo is upright; the canvas export carries no EXIF.
*Rejected:* `toBlob('image/png')`: a 256×256 canvas is RGBA, 256 KiB raw, and a noisy photo compresses
poorly as PNG, so the app's own upload could come close to the 256 KiB limit or exceed it and get 413.
JPEG loses transparency, which a profile photo does not need; a user who wants a transparent PNG logo
can still upload it through the API unscaled, within the limits.

**Writes**: `dir.SetAvatar(ctx, actor, userID, Avatar)` runs one transaction (through `write`, with
`ErrNotFound` as the foreign-key meaning):

1. Lock the user row: `SELECT id FROM users WHERE id = ? FOR UPDATE` (`take` with
   `clause.Locking{Strength: "UPDATE"}`, as `LockTree` does for the root folder; SQLite drops `FOR UPDATE`
   and is serialised by `BEGIN IMMEDIATE`). A missing user is `ErrNotFound` here.
2. Delete any old `avatars` row, insert the new one (no upsert, per the migration conventions).
3. Set `users.updated_at` to now.
4. Record `user.avatar.set` with detail `{"content_type":"image/jpeg","bytes":10342,"width":256,"height":256}`.

Why the lock: without it, two uploads for the same user at once (a double click, two tabs) behave
differently per dialect. On PostgreSQL (READ COMMITTED) both `DELETE`s find no row, the second `INSERT`
violates the primary key, and `mapErr` turns that into a field-less `ConflictError`: a 409 for a plain
upload. On MariaDB (REPEATABLE READ) both `DELETE`s of a missing key take gap locks, the two `INSERT`s
then deadlock (error 1213) and the API answers 500. Locking the user row first makes the second
transaction wait for the first on all three dialects, so the last upload wins; it also turns a race with
`DeleteUser` (which locks the tree, then deletes the user) into a clean `ErrNotFound`.
*Rejected:* retrying on a duplicate key or deadlock: two error shapes to recognise per dialect, for what one
row lock prevents.

`dir.RemoveAvatar(ctx, actor, userID)` takes the same lock, deletes the row and, only when a row existed,
sets `users.updated_at` and records `user.avatar.remove` (removing nothing is a successful no-op without an
event).

**`users.updated_at` moves with the avatar** because `oidc` will emit the avatar as the `picture` claim and
`users.updated_at` as the `updated_at` claim ("time the End-User's information was last updated"); a new
picture is such an update, and relying parties that refresh profile data on a newer `updated_at` would
otherwise keep the old picture's metadata. *Rejected:* having `oidc` take the later of `users.updated_at`
and `avatars.updated_at`: every reader of the claim would have to know about the second table. Deleting
the user cascades. `dir.Avatar(ctx, userID)` reads it for
serving; `dir.AvatarDigest(ctx, userID)` reads only the digest for `GET /api/me`.

**Permission**: `access.CanChangeAvatar(ctx, actor, userID)`: true when `actor.ID == userID`, otherwise
`Can(actor, Write, userID)`. `/api/me/avatar` always passes the first branch; `admin-api`'s
`DELETE /api/users/{id}/avatar` will use the second. This is the existing `access-control` "Self-service
profile" rule, which already lists the avatar; no spec change there.

### 7. The avatar URL

`GET /avatars/{user-id}`, public:

```
HTTP/1.1 200 OK
Content-Type: image/png
ETag: "3f9a1c2b…(64 hex)"
Cache-Control: no-cache
X-Content-Type-Options: nosniff
Content-Security-Policy: default-src 'none'; sandbox
Cross-Origin-Resource-Policy: cross-origin
```

- **Only for active users.** `dir.Avatar` reads the avatar together with the user's `enabled` and
  `expires_at` (one query joining `users`), and the handler answers the avatar of a user who is not active
  (disabled or expired, `User.Active`) with the same 404 as no avatar. An off-boarded user's picture thus
  goes offline with the account, without an administrator having to remove it, and comes back if the user
  is re-enabled. Relying parties only meet the URL through tokens of active users anyway.
  *Rejected:* serving regardless of state: the picture of someone who left would stay public until the user
  row is deleted, which many operators postpone for the audit trail.
- **Public**, because its consumers cannot authenticate: `oidc` will put
  `https://www.idp.acmealias.org/avatars/<id>` into the `picture` claim, and a relying party such as a wiki at
  `wiki.example.org` shows it in an `<img>`. The session cookie is `SameSite=Lax`, so the browser would not
  send it on that cross-site image request anyway. The ids are UUIDv7 (74 random bits), so avatars cannot be
  enumerated; someone who already knows a user's id learns what the picture looks like, which is what a
  profile picture is for.
  *Rejected:* signed, expiring URLs: the claim is cached in tokens and by relying parties for longer than
  any sensible expiry.
- **Stable URL, fresh content**: `no-cache` means "store, but revalidate before use"; the revalidation is a
  `304` against the ETag. So a changed avatar shows on the next load everywhere, at the cost of one small
  conditional request.
  *Rejected:* `max-age` caching with a version in the URL as the only cache key: the `picture` claim has to
  be stable.
- `Content-Security-Policy: default-src 'none'; sandbox` and `nosniff`: if someone opens the URL directly
  and a browser ever disagreed about the type, nothing in it can run. `Cross-Origin-Resource-Policy:
  cross-origin` explicitly allows embedding by other sites, which a future `same-origin` default would
  otherwise break.
- No avatar, inactive user and unknown user are the same `404`, so the endpoint does not reveal which ids exist beyond
  what the avatar itself shows.

### 8. Password change and sessions over the API

Both reuse `auth.Service` unchanged.

- `POST /api/me/password` with `{"current":"…","new":"…"}` calls
  `auth.ChangePassword(cur, current, new, client)`. The "repeat the new password" check is the app's (it is
  a typing check, not a rule). `auth.ErrBadCredentials` → `400 wrong_password`; `*auth.PasswordError` →
  `422 invalid` with `field: "new"`; `*auth.ThrottledError` → `429 throttled` with `Retry-After`. The
  throttle keys are `user:<id>` and the client address, as on `/account` today; the authentication delta
  rewords "Sign-in throttle" to say so (it used to claim "per account name as entered" for these checks
  too).
- `GET /api/me/sessions`:

  ```json
  [{"id":"0193…","auth_time":"2026-12-02T09:12:00Z","last_seen_at":"2026-12-02T10:40:00Z",
    "ip":"198.51.100.9","user_agent":"Mozilla/5.0 (X11; Linux x86_64; rv:161.0) Gecko/20100101 Firefox/161.0",
    "current":true}]
  ```
- `DELETE /api/me/sessions/{id}` calls `auth.EndSession(userID, id)`; an unparsable or foreign id answers
  `204` and ends nothing (no existence oracle for other users' session ids). Ending the current session
  also clears the cookie; the app then goes to `/login`.

**"Firefox 161 on Linux"** is computed in the app (`projects/profile/src/app/user-agent.ts`), a dozen lines
of ordered regular expressions: browser from `Edg/`, `OPR/`, `Firefox/`, `Chrome/`, `Version/…Safari`
(in that order, because Chrome's string also says Safari and Edge's also says Chrome); system from
`Windows`, `Android`, `iPhone|iPad`, `Mac OS X`, `CrOS`, `Linux`; anything unmatched shows the raw string.
*Rejected:* a user-agent parsing library: a dependency for a label. *Rejected:* parsing in Go: it is
presentation, and the raw string stays in the API for anyone who needs it.

The sign-out button in the app is a plain link to `/logout`, the existing server-rendered confirmation
page; no `/api/me/logout` endpoint is needed.

### 9. Removing `/account`

- Gone: the routes `GET /account`, `POST /account/password`, `POST /account/sessions/end`, the handlers
  `account`, `renderAccount`, `changePassword`, `endSession`, `sessionRow` and `view.Sessions`,
  `templates/account.html` and the account styles in `static/idp.css`. (`msgMismatch` stays: the reset page
  uses it.)
- New: `GET /account` → `303 /profile/`, kept so bookmarks and the links in older emails still land
  somewhere sensible. It is a plain redirect, cheaper than a 404 page and without any state.
- `GET /` signed in → `/profile/`; `returnto.go`'s `defaultReturn` becomes `/profile/`.
- The layout's header link (the display name) points to `/profile/`.
- The CSRF form token now protects only `POST /logout`; `csrf.go` stays.

### 10. Dev stack

```yaml
profile-ui:
  image: node:24-bookworm-slim
  user: "${DEV_UID}:${DEV_GID}"
  working_dir: /app
  volumes:
    - ../frontend:/app
    - ./data/ui/node_modules:/app/node_modules
    - ./data/ui/angular-cache:/app/.angular
    - ./data/ui/npm-cache:/cache/npm
  command: ["sh", "-c", "[ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund;
            exec node_modules/.bin/ng serve profile --host 0.0.0.0 --port 4420
            --allowed-hosts www.${BASE_DOMAIN} --allowed-hosts www.idp.localhost"]
  ports: ["127.0.0.1:${DEV_PROFILE_UI_PORT:-4420}:4420"]
  labels:
    - traefik.http.routers.profile-ui.rule=(Host(`www.${BASE_DOMAIN}`) || Host(`www.idp.localhost`)) && PathPrefix(`/profile`)
    - traefik.http.routers.profile-ui.priority=100
```

- **Implementation note (deviation).** The service mounts the whole repository (`..:/src`, working
  directory `/src/frontend`, `node_modules` and `.angular` mounted below it) instead of only
  `../frontend:/app`: `dev ui-check` runs `ng build profile` in this service, and the build writes to
  `../backend/internal/spa/dist/profile`, which lies outside a `frontend/`-only mount.
- Traefik sends `https://www.idp.acmealias.org/profile…` to `ng serve` and everything else, including
  `/api/me`, `/login` and `/avatars`, to the idp. Both are on one origin, so the session cookie set by
  `/login` reaches `/api/me` exactly as in production. The `baseHref` `/profile/` is also `ng serve`'s serve
  path, so Traefik passes the path through unchanged and hot reload works over it (as katalog's admin app).
- Port 4420 is clear of katalog's 4400/4401 and of the 4410 the proposal reserves for `admin-ui`.
- `node_modules` and caches live in `development/data/ui/` (already git-ignored as `development/data/`),
  pre-created by `dev` as the user so dockerd does not create them root-owned. `admin-ui` later shares
  them.
- `development/dev ui-check` runs `frontend/scripts/check.sh` in the same Node image; `dev status` prints the
  profile URL.
- The idp service itself still serves whatever is in `spa/dist/profile` (usually nothing in dev, so 503 on
  `http://127.0.0.1:8380/profile/`); through Traefik `ng serve` answers instead.
- `ng serve` serves `index.html` without the session gate of Decision 3, so in dev the signed-out path is
  the app's own 401 handling: the same code path a session expiring mid-use takes in production.

### 11. Fitting the coming host split

When `admin-api` adds `IDP_ADMIN_URL`, `/admin` and `/api/…` move to the admin host, **except** `/api/me/…`,
which stays on the base host. This change prepares nothing in code for it, but keeps it easy:

- `/api/me/…` is registered by `web.Mount` with explicit patterns, not as a `/api/` subtree, so `admin-api`
  can mount `/api/` elsewhere and Go's mux will prefer the longer `/api/me…` patterns.
- Every URL the profile app uses is a same-origin path (`/api/me`, `/avatars/…`, `/login`, `/logout`); none
  is absolute, so the app needs no configuration in either layout.
- The cookie stays host-only, as the owner decision requires.

## Risks / Trade-offs

- [The release build now needs Node and npm, and `npm ci` downloads packages at build time] → pinned
  versions in `package-lock.json`, the npm cache mounted in the Docker build, and the Go build without the
  frontend still works for every check that does not need the app.
- [`style-src 'unsafe-inline'` in the app's CSP] → scripts stay `'self'` only; Angular escapes all
  interpolated values; revisit with a nonce if a real need appears.
- [Avatars are public to anyone who knows the user id] → ids are random; that is the nature of a `picture`
  claim; a user can remove theirs at any time.
- [Re-encoding JPEG at quality 90 loses a little quality, and WebP becomes a larger PNG] → 512-pixel limit
  keeps the worst case under 1 MiB; the app uploads a 256×256 JPEG anyway.
- [Two places decide who may change what: `editable` in `GET /api/me` and the check in `PATCH`] → both
  call the same `access` functions; the PATCH check is authoritative.
- [Check-then-write window in `PATCH /api/me`] → Decision 5: needs a concurrent revoke; audited.
- [Removing `/account` breaks old bookmarks] → `GET /account` redirects.

## Migration Plan

- Deploy: the new image carries migration `00005_avatars` (one new table, nothing existing touched) and the
  embedded app; the binary applies the migration at start. Sessions stay valid: the cookie and the
  `sessions` table are unchanged, so users already signed in land on `/profile/` without signing in again.
- Rollback: the previous image refuses to start against schema version 5 (the `platform` newer-schema
  rule); rolling back means restoring the backup taken before the deploy, as for every migration. Avatars
  set since then are lost with it.

## Open Questions

None. The only settings-shaped values (256 KiB, 512 pixels, quality 90, 256×256 upload) are constants in
code, not configuration: nothing suggests an operator needs to change them.
