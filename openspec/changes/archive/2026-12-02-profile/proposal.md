## Why

After `login` and `access-control`, a signed-in user's whole view of themselves is one server-rendered page,
`/account`: change the password, list and end sessions, nothing else. The owner decided (2026-12-02) that the
user side of the idp is split in two: the **sign-in flow** (`/login`, `/logout`, `/password/forgot`,
`/password/reset`, later `/login/mfa`) stays server-rendered, minimal and free of JavaScript, and
**everything a signed-in user sees about themselves** becomes "My profile", an Angular single-page app at
`/profile/`. A *single-page app* (SPA) is one HTML page plus JavaScript bundles; the browser loads it once
and then switches between views (`/profile/apps`, `/profile/security`, …) without reloading, talking to the
server only through a JSON API.

Three things need that app now rather than later. `access-control` already states the *self-service rule*
(a user may always change their own display, given and family name and avatar; username and email only with
`write` on themselves), but nothing lets a user exercise it. The **avatar** (a small profile picture) does
not exist yet, and `oidc` wants a stable URL for it to emit as the `picture` claim. And `mfa` (next in line)
must put TOTP, passkey and recovery-code enrolment somewhere: into this app's Security section, over this
change's API, instead of growing the server-rendered `/account`.

This change also creates the `frontend/` Angular workspace and the way built apps are embedded in the one
binary, which `admin-ui` reuses for the admin app.

## What Changes

- **`frontend/`: one Angular workspace** (an Angular *workspace* is one `angular.json` and one
  `node_modules` holding several *projects*, here apps) with:
  - `projects/kit/`: a trimmed copy of the owner's `katalog` kit: design tokens (the CSS custom properties
    for colours, spacing and type, e.g. `--color-surface`), base and form styles, Roboto Condensed,
    lucide icons (an open-source icon set, imported per icon) and the light/dark/system theme switch;
  - `projects/profile/`: the profile app with exactly three sections, each with its own URL:
    **My apps** (`/profile/apps`, default; an empty state until `oidc` fills it), **Profile**
    (`/profile/profile`: avatar, names, username and email) and **Security** (`/profile/security`: password
    change behind a button, own sessions shown as "Firefox 161 on Linux"). No administration of any kind.
  - `admin-ui` adds `projects/admin/` to the same workspace later.
- **Embedding**: `ng build profile` writes into `backend/internal/spa/dist/profile/`; package
  `internal/spa` embeds it with `go:embed`. A checkout without a frontend build still compiles (a committed
  `.gitkeep`) and answers `/profile/` with 503 "not built". The release image builds the frontend in a
  Node stage first.
- **Serving `/profile/`** (package `web`): real files of the build (hashed bundles, fonts) are served as is
  and cached for a year; a missing file (an old bundle after a deploy) is a 404; every other path under
  `/profile/`, `index.html` itself included, is the app's entry page (so a reload on `/profile/security`
  works), but only with a session: without one it redirects to `/login?return=/profile/security`.
- **Self-service API `/api/me/…`** on the session cookie, acting only on the caller:
  - `GET /api/me`, `PATCH /api/me`: own profile; self-edit under `access-control`'s rule; the response
    lists which fields the caller may change, so the app shows username and email read-only otherwise;
  - `PUT /api/me/avatar` (raw image body), `DELETE /api/me/avatar`;
  - `POST /api/me/password` (current and new password);
  - `GET /api/me/sessions`, `DELETE /api/me/sessions/{id}`.
  JSON only; writes refused when the browser marks them cross-site; no CORS.
- **Avatars**: new table `avatars` (one row per user, the image bytes in a `BYTEA`/`MEDIUMBLOB`/`BLOB`
  column). Uploads are PNG, JPEG or WebP, ≤ 256 KiB, ≤ 512×512 pixels, recognised by decoding, then
  **re-encoded** by the idp (JPEG stays JPEG, everything else becomes PNG), which drops EXIF location data
  and any non-image bytes. Served at the stable, public URL `GET /avatars/{user-id}` with an entity tag,
  only while the user is active. `directory` gets `SetAvatar`/`RemoveAvatar` (audited
  `user.avatar.set`/`user.avatar.remove`, and both advance the user's `updated_at`);
  `access` gets the check "self, or `write` on the user" that `admin-api`'s
  `DELETE /api/users/{id}/avatar` will reuse.
- **BREAKING** for bookmarks only: the server-rendered `/account` page, its forms
  (`POST /account/password`, `POST /account/sessions/end`) and template are removed. `GET /account`
  redirects to `/profile/`; `GET /` and the default sign-in return target go to `/profile/` instead of
  `/account`.
- **Dev stack**: a `profile-ui` service (`ng serve` with hot reload) behind Traefik on
  `https://www.idp.acmealias.org/profile`; `development/dev ui-check` runs the frontend build and tests as
  CI does. **CI**: a `frontend:check` job. **Image**: `deployment/Dockerfile` gains the Node build stage.
- **New dependency** `golang.org/x/image` (WebP decoding; the standard library has PNG and JPEG only).
  Frontend dependencies as in `katalog`: Angular 22, lucide, `@fontsource-variable/roboto-condensed`,
  vitest.

## Capabilities

### New Capabilities

- `profile`: the profile app (paths, sections, session gate, response headers), the self-service API
  `/api/me/…` (own profile and self-edit, avatar, password change, own sessions) and the public avatar URL.

### Modified Capabilities

- `authentication`: the "Account page" requirement is removed (its rules move to `profile`); "Sign-in",
  "Return target" and "Root page" go to `/profile/` instead of `/account`; "Sign-in throttle" and
  "Cross-site request forgery" no longer mention the account page (the throttle now says correctly that
  password-change checks are counted per user, not per name as entered); "Password reset" gains "a change
  of email invalidates the pending link", because a user with `write` on themselves can now change their
  email in the profile app.
- `directory`: a new "Avatar" requirement (format, size, re-encoding, last writer wins, audit, deleted
  with the user).
- `platform`: a new "Embedded web apps" requirement (apps embedded in the binary, builds without them still
  compile, the release image always carries them).

`access-control` is unchanged: its "Self-service profile" requirement already names the avatar among the
fields a user changes without a grant.

## Impact

- New: `frontend/` (workspace, kit, profile app, `scripts/check.sh`), `backend/internal/spa`
  (embed and SPA file handler), `backend/internal/web/me.go`, `profile.go`, `avatar.go`,
  `backend/internal/directory/avatar.go`, migration `00005_avatars` in all three dialects.
- Changed: `internal/web` (mount, root and return default, `/account` handlers and template removed,
  `Deps` gains the directory and access services), `internal/access` (`CanChangeAvatar`),
  `cmd/idp/main.go` (wiring), `development/docker-compose.yml` (`profile-ui`), `development/dev`
  (`ui-check`, `status`), `development/air/idp.toml` (ignore `internal/spa/dist`), `.gitignore`,
  `deployment/Dockerfile` and `Dockerfile.dockerignore`, `.gitlab-ci.yml`, `docs/development.md`,
  `AGENTS.md` (layout line).
- What later changes build on: `mfa` adds `/api/me/mfa/…` endpoints and its parts of the Security section;
  `oidc` adds `GET /api/me/applications`, fills My apps, and emits `<IDP_PUBLIC_URL>/avatars/<id>` as
  `picture`; `admin-api` adds `DELETE /api/users/{id}/avatar` on `access.CanChangeAvatar` and keeps
  `/profile/` and `/api/me/…` on the base host when `IDP_ADMIN_URL` is set; `admin-ui` adds
  `projects/admin` and `spa`'s second embedded build.
