## Why

Two leftovers of the earlier code review (`findings/craft.html`, C-12 and C-09), confirmed by the
simplification review (`findings/simplification.html`, C12 and X3):

- **Conventions copied per package.** The storage time convention ("UTC, truncated to microseconds",
  the finest precision all three databases keep) was a private `utc()` in `directory`, `auth` and
  `oidc`, a fourth spelling in `access`, and a fifth as GORM's `NowFunc` in `internal/db`. "256
  random bits in base64url", the form of every token, code, state and client secret the idp hands
  out, was written four times (`directory` `newSecret`, `auth` `newToken`, `web` `random32`, `oidc`
  `randomToken`). Every cookie was an `http.Cookie` literal repeating `Path=/`, `Secure`, `HttpOnly`
  (eight of them), and the embedded static files had four handlers setting the same three headers.
  A copy that drifts (a cookie without `HttpOnly`, a time kept in nanoseconds on one path) is a
  security or correctness bug that no single place shows.
- **Paired hooks.** `directory.Service` had four hooks in two pairs that fire on the same event in
  the same transaction: `EndSessions` (set by auth) and `EndGrants` (set by oidc) when a user becomes
  inactive, `EndPasswordlessSessions` and `EndPasswordlessGrants` when passkey sign-in is switched
  off. Each call site nil-checked both.

## What Changes

- `db.UTC(t)` is the one storage time convention; `directory`, `auth`, `oidc`, `access` and GORM's
  `NowFunc` use it (`directory.utcPtr` stays, on top of it).
- `kek.Token()` returns 256 random bits in base64url; the four copies use it.
- `web.cookie(w, name, value, maxAge, sameSite)` sets every cookie (host-wide, `Secure`,
  `HttpOnly`); the session, sign-in flow, admin session and admin flow cookies go through it.
- One `static(contentType, cacheControl, body)` handler maker for the embedded stylesheet, scripts,
  icon and font.
- The hooks are named for the event and take any number of subscribers:
  `directory.Service.UserInactive []func(tx, userID) error` and `PasswordlessOff []func(tx) error`;
  `auth.New` and `oidc.New` append to them. The constructor wiring stays where it is.

No behaviour changes. The spec delta states the microsecond precision that `Times in UTC` relied on
without saying.

Rejected: a new `internal/conv` package for the helpers (one more package for three one-liners; the
time convention belongs with the database layer that defines it, the token with the key package that
already deals in secrets); removing the named cookie helpers (`setCookie`, `clearSignIn`, …): the
sign-in pages call them in many places, and they now are one line each.

## Capabilities

### Modified Capabilities

- `platform`: "Times in UTC" names the stored precision, microseconds, on every database.

## Impact

- `backend/internal/db/db.go`, `kek/kek.go`; `directory` (`service.go`, `clients.go`, `users.go`,
  `policy.go`, and the `utc` call sites), `auth` (`service.go`, call sites), `oidc` (`oidc.go`,
  `authorize.go`, `token.go`, call sites), `access/access.go`, `web` (`web.go`, `admin.go`,
  `adminhost.go`); `directory/policy_test.go`.
- No API, schema or UI change.
