Paths are under `backend/` unless written out. Store tests run on SQLite, PostgreSQL and MariaDB
(`internal/db/dbtest`, `development/dev test`). Test policy (owner, 2026-12-05): only the tests named
here; while iterating run the affected ones (`development/dev test -run 'TestName'`).

## 1. Request id on every line (design Decisions 1, 2)

- [x] 1.1 New `internal/server/log.go`: `type Handler struct{ slog.Handler }` with `Handle` adding `request_id` from `RequestID(ctx)` when non-empty, and `WithAttrs`/`WithGroup` returning a wrapped `Handler`; doc comment says to install it once around the process's handler
- [x] 1.2 `cmd/idp/main.go`: `log := slog.New(server.Handler{Handler: h})`
- [x] 1.3 `internal/server/server.go` `accessLog`: drop the `"request_id"` attribute; keep `client`; update the function comment that the id comes from the wrapping handler
- [x] 1.4 `internal/server/server_test.go`: the loggers passed to `New` (`testServer`, `TestAccessLogClient`) wrap their text handler in `Handler`, so the existing `request_id=` assertions hold
- [x] 1.5 Context on the in-request lines that lack it (design Decision 1, table): `internal/auth/passkeys.go` `passkeyRefused(ctx, step, userID, err)` with `WarnContext` (three callers in `FinishPasskeyRegistration`); `internal/web/clientip.go` the `X-Forwarded-For` warning with `WarnContext(r.Context(), …)`; `internal/web/theme.go` `merge(ctx, def, own)` with `ErrorContext` (callers `pageTheme`, `themeStylesheet`; `theme_test.go` passes `context.Background()`). Touch only `merge` in `theme.go`: accent-any-colour changes `css()`
- [x] 1.6 Test (`internal/server`): a route mounted through `New` logs `ErrorContext(r.Context(), "request failed")` with the wrapped logger; that line carries the same `request_id` as the access line

## 2. Failure lines and the 500 page (Decisions 3, 4)

- [x] 2.1 `"method", r.Method` after `"path"` on the `request failed` lines of `internal/web/web.go` `fail`, `internal/web/me.go` (`apiFail` default branch) and `internal/oidc/endpoints.go` `answer`
- [x] 2.2 `internal/web/web.go` `fail`: append ` Reference: <id>` (no full stop after the id) to the notice sentence when `w.Header().Get("X-Request-Id")` is non-empty; no template change, no import of `internal/server`

## 3. Status 499 (Decision 5)

- [x] 3.1 `internal/server/server.go`: `statusWriter.Write` sets `wroteHeader` and forwards
- [x] 3.2 `accessLog`: log status 499 when `!sw.wroteHeader && r.Context().Err() != nil`, else `sw.status`; comment that nothing is sent
- [x] 3.3 Test (`internal/server`): `accessLog` served with an already cancelled request context logs `status=499` for a handler that writes nothing and `status=200` for one that only writes a body

## 4. Token refusals and revocations (Decisions 6, 7)

- [x] 4.1 `internal/oidc/token.go`: lift the three supported grant types into a package variable `grantTypes`, used by `token`
- [x] 4.2 `internal/oidc/endpoints.go`: `handleToken` keeps the resolved client across its three steps and calls a new `refused(ctx, c, f, err)` before `answer` on error; `refused` logs `token request refused` for a `*protoError` only, with `error`, `reason`, `grant_type` only when in `grantTypes`, `client_id` only when `c.ID != uuid.Nil`; warn for `invalid_client`, info otherwise
- [x] 4.3 `internal/oidc/token.go`: `revoke(ctx, c directory.Client, g grant, answer error)` logs warn `sign-in revoked` with `reason`, `presented_by` (`c.Slug`) and `user_id` before deleting; new `reason(err)` (protocol error's description, else `err.Error()`)
- [x] 4.4 Update the seven callers (`token.go` `exchangeCode` ×3, `refresh` ×1; `admin.go` `AdminSignIn` ×3); remove `reused`, its two callers call `revoke` with `invalidGrant("refresh token already used")`
- [x] 4.5 Test (`internal/oidc`): with a log buffer, `POST /oauth2/token` for `wiki` with a wrong `client_secret` and a `code` logs `token request refused` with `error=invalid_client` and `client_id=wiki`, and the buffer contains neither the secret nor the code; with an unknown `client_id` the line does not contain that id

## 5. Docs

- [x] 5.1 `docs/admin/operations.md` "Logs": every line logged while serving a request carries its `request_id` (mail sent afterwards in the background does not), and the 500 page shows it as "Reference"; status 499 means the connection closed before an answer (the client left, or the shutdown grace period ended)
- [x] 5.2 `docs/admin/operations.md` alert table: `request failed` mentions `method`; replace the `refresh token reused, sign-in revoked` row with `sign-in revoked` (warn: a code or refresh token was refused in a way that ended the sign-in; `reason`, `presented_by`, `user_id`; the reasons `the code is invalid, expired or already used`, `the code is already used` and `refresh token already used` point at a leaked code or token or a client bug, `no access` and `the sign-in has ended` are routine ends); add `token request refused` (warn for `invalid_client`: wrong secret or guessing; info otherwise; fields `error`, `reason`, `grant_type`, `client_id` when known)
- [x] 5.3 `docs/admin/operations.md` "Upgrade notes": row "Log correlation", migration none: `refresh token reused, sign-in revoked` is now `sign-in revoked` (reason `refresh token already used`): update alerts to match `msg="sign-in revoked"` with `reason="refresh token already used"` for the old meaning
- [x] 5.4 `docs/admin/security.md` "Logging": refused token requests are logged without any request value except a client id that resolved and a supported grant type

## 6. Checks

- [x] 6.1 `development/dev check` passes
- [x] 6.2 `development/dev test` passes (store tests on all three databases)
- [x] 6.3 `development/dev ui-check` passes (builds the embedded documentation site from `docs/admin/`; no `frontend/` code change)
- [x] 6.4 `npx openspec validate log-correlation --strict` passes
