## 1. Avatar storage

- [x] 1.1 `backend/migrations/{postgres,mysql,sqlite}/00005_avatars.sql`: table `avatars` (`user_id` primary key, foreign key to `users` with `ON DELETE CASCADE`, `content_type`, `data` as `BYTEA`/`MEDIUMBLOB`/`BLOB`, `digest`, `updated_at`), types per `backend/migrations/README.md` (design.md Decision 6)
- [x] 1.2 Add `golang.org/x/image` to `backend/go.mod` (WebP decoding only)
- [x] 1.3 `internal/directory/avatar.go`: `Avatar` model, `NormalizeAvatar` (≤ 256 KiB, `DecodeConfig` first, png/jpeg/webp, 1–512 px, full decode, re-encode JPEG→JPEG q90, else PNG, SHA-256 digest; `InvalidError{Field: "avatar"}`), `SetAvatar` (user row `FOR UPDATE`, delete + insert, bump `users.updated_at`, `user.avatar.set` with format, bytes, width, height), `RemoveAvatar` (same lock; `updated_at` and `user.avatar.remove` only when a row existed), `Avatar` (joined with the user's `enabled`/`expires_at`), `AvatarDigest`
- [x] 1.4 `directory.Service.EmailChanged` hook, called by `UpdateUser` inside its transaction when the email changes; `auth.New` sets it to delete the user's `password_resets` row (design.md Decision 5)
- [x] 1.5 `internal/access`: `CanChangeAvatar(ctx, actor, userID)` (self, or `write` on the user)
- [x] 1.6 Store tests through `dbtest.Each`: a PNG is set and read back as PNG with its digest and `users.updated_at` advances; a JPEG is stored as JPEG without EXIF, a WebP as PNG; a 4000×3000 image and a non-image are refused and the previous avatar remains; set and remove are audited without image data; deleting the user deletes the avatar; `CanChangeAvatar` true for self, false for another user without `write`; an email change through `UpdateUser` deletes the pending reset row (auth test)

## 2. Self-service API and avatar URL

- [x] 2.1 `internal/web`: `Deps` gains `Dir` and `Access`; an API wrapper (session lookup → 401 JSON, `Cache-Control: no-store`, `nosniff`, `CrossOriginProtection`), JSON helpers (content-type check → 415, `MaxBytesReader`, `DisallowUnknownFields`) and the error mapping table of design.md Decision 4
- [x] 2.2 `internal/web/me.go`: `GET /api/me` (profile with `editable` and `avatar_url?v=`), `PATCH /api/me` (drop fields equal to the current value, `CanUpdateUser`, then `UpdateUser` with the caller as actor; 403/409/422), `PUT`/`DELETE /api/me/avatar` (413 over 256 KiB, 415, 422), `POST /api/me/password` (`ChangePassword`; 400 `wrong_password`, 422, 429 with `Retry-After`), `GET /api/me/sessions`, `DELETE /api/me/sessions/{id}` (clears the cookie when current)
- [x] 2.3 `internal/web/avatar.go`: `GET /avatars/{id}` with ETag/`If-None-Match` → 304, `Cache-Control: no-cache`, `nosniff`, `Content-Security-Policy: default-src 'none'; sandbox`, `Cross-Origin-Resource-Policy: cross-origin`; 404 for no avatar, an inactive user and an unknown or unparsable id
- [x] 2.4 `cmd/idp/main.go`: keep the access service and pass `Dir` and `Access` to `web.Mount`
- [x] 2.5 Handler tests through `dbtest.Each`: `GET /api/me` without session → 401; alice patches her display name → 200 and a `user.update` event with her as actor; display name + email without `write` → 403 and nothing changes; with `write` on herself the email changes and `editable` lists it; the whole profile sent back with only the display name changed and no `write` → 200; `PATCH` with `Sec-Fetch-Site: cross-site` → 403; form-encoded `POST /api/me/password` → 415; password change with a wrong current password → 400, with the right one ends her other session; deleting bob's session id leaves it; PNG upload then `GET /avatars/{id}` serves `image/png` and a repeat with `If-None-Match` → 304; a JPEG put as `image/png` is served as `image/jpeg`; `GET /avatars/{unknown}` → 404; a disabled user's avatar → 404

## 3. Removing `/account`

- [x] 3.1 `internal/web`: remove `/account`, `/account/password`, `/account/sessions/end`, their handlers, `sessionRow`/`view.Sessions`, `templates/account.html` and its styles; add `GET /account` → 303 `/profile/`; `GET /` signed in → `/profile/`; `defaultReturn` → `/profile/`; layout header link → `/profile/`; package comment updated
- [x] 3.2 Update `web_test.go` and `web_unit_test.go` to the new targets (`/profile/` instead of `/account`, the CSRF-token case on `POST /logout`) and add `GET /account` → `/profile/`

## 4. Embedding and serving `/profile/`

- [x] 4.1 `backend/internal/spa`: `//go:embed all:dist`, committed `dist/.gitkeep`, `App(name) (fs.FS, bool)`, `Handler(app, gate)` with the table of design.md Decision 3 (no `http.FileServerFS`: `fs.Stat`, regular files only via `http.ServeContent`; hashed files immutable for a year, other files `no-cache`; `index.html` and directories are the entry page; missing path with an extension → 404; entry page `no-store` behind the gate, 503 when not built) and the app headers (CSP, `nosniff`, `Referrer-Policy`)
- [x] 4.2 `internal/web`: mount `GET /profile/` with the session gate (redirect to `/login?return=` + the path escaped as a query value except `/`, design.md Decision 3)
- [x] 4.3 `.gitignore` (`backend/internal/spa/dist/*`, `!…/.gitkeep`, replacing the `adminui` lines); `development/air/idp.toml` excludes `internal/spa/dist`
- [x] 4.4 Tests with an in-memory `fstest.MapFS` app: hashed file served without session and immutable; `/profile/security` without session → `/login?return=/profile/security`, with session → entry page with `no-store` and the CSP; `/profile/index.html` without session → redirect to `/login`; missing `chunk-AAAAAAAA.js` → 404; missing build → 503

## 5. Frontend workspace and kit

- [x] 5.1 `frontend/package.json`, `package-lock.json`, `angular.json` (project `profile`: `baseHref` `/profile/`, `outputPath` `{base: "../backend/internal/spa/dist/profile", browser: ""}`, `outputHashing: all`, `inlineCritical: false`, Roboto Condensed in `styles`, unit-test builder with vitest), `tsconfig.json` with the `@idp/kit` path
- [x] 5.2 `frontend/projects/kit/src`: tokens, base, forms and tab styles, `Theme` (key `idp.theme`) and theme button, `icon.ts` and the trimmed `icons.ts`, trimmed from `../katalog` without katalog branding
- [x] 5.3 `frontend/scripts/check.sh`: `npm ci` when the lockfile is newer, `ng build profile`, `ng test profile --watch=false`

## 6. Profile app

- [x] 6.1 App shell: top bar (avatar or initials, display name, theme button, sign-out link to `/logout`), tab navigation, routes `apps` (default), `profile`, `security`, unknown → `apps`; `provideHttpClient` with an interceptor sending any 401 to `/login?return=<current path>`
- [x] 6.2 `MeApi` service over the `/api/me` endpoints and the error shape of design.md Decision 4
- [x] 6.3 My apps section: empty state ("No applications yet")
- [x] 6.4 Profile section: avatar (pick, 256×256 centre crop on a canvas, upload as `toBlob(…, 'image/jpeg', 0.9)`, remove), name form, username and email read-only unless listed in `editable`; the PATCH carries only fields listed in `editable` that the user changed; field errors shown from `field`
- [x] 6.5 Security section: "Change password" button opening the form (current, new, repeat; repeat checked in the app; wrong-password, rule and throttle messages), session list with `user-agent.ts` summaries, current marked, "End" per session (current → `/login`)
- [x] 6.6 Basic tests: `user-agent.ts` (Firefox on Linux, Chrome on Windows, Edge, Safari on iPhone, unknown → raw) and the 401 interceptor redirect

## 7. Build, dev stack, CI, docs

- [ ] 7.1 `deployment/Dockerfile`: Node stage `uibuild` running `npm ci` and `ng build profile`; in the Go stage, after `COPY backend/ ./`, `COPY --from=uibuild /src/backend/internal/spa/dist ./internal/spa/dist`; `Dockerfile.dockerignore` lets in `frontend/` without `node_modules` and `.angular`, and excludes `backend/internal/spa/dist/*` (header comments updated: the context is no longer backend/ only)
- [ ] 7.2 `development/docker-compose.yml`: `profile-ui` service (design.md Decision 10, port 4420, Traefik `PathPrefix(/profile)` with priority 100); `development/.env.example` `DEV_PROFILE_UI_PORT=4420`; `development/dev`: pre-create `development/data/ui/*`, `ui-check` command, `status` prints the profile URL
- [ ] 7.3 `.gitlab-ci.yml`: `frontend:check` job running `frontend/scripts/check.sh`; `images` needs it
- [ ] 7.4 `docs/development.md` (profile-ui, `ui-check`, the frontend build and embedding), `deployment/README.md` (image now built with the frontend), `AGENTS.md` layout line (two apps, built into `backend/internal/spa/dist`)

## 8. Verification

- [ ] 8.1 `development/dev check`, `development/dev test`, `development/dev ui-check`, `deployment/build.sh` (no push) and `npx openspec validate profile --strict` pass
- [ ] 8.2 On archive: update the Purpose line of `openspec/specs/authentication/spec.md` (no more account page: "server-rendered sign-in, sign-out and password-reset pages")
