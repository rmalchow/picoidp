Paths are under `backend/` unless written out. Store tests run on SQLite, PostgreSQL and MariaDB
(`internal/db/dbtest`, `development/dev test`).

## 1. Directory choke points (design Decision 5)

- [x] 1.1 `internal/directory/validate.go`: export the limits as `MaxName` (128), `MaxUsername` (64), `MaxEmail` (254) and add `MaxLogin = MaxEmail`; `clients.go`: export `MaxSlug` (64) and `MaxURILen` (512); `internal/oidc/authorize.go`: the `state` literal 512 becomes `MaxState`; update their uses
- [x] 1.2 `internal/directory/users.go` `UserByLogin`: an empty name or one over `MaxLogin` characters returns `ErrNotFound` without a query
- [x] 1.3 `internal/directory/clients.go` `ClientBySlug`: an empty slug or one over `MaxSlug` returns `ErrNotFound` without a query
- [x] 1.4 Tests: both return `ErrNotFound` for an empty and an over-long value and issue no statement (a counting GORM callback or logger); a 254-character address of a real user still matches
- [x] 1.5 `internal/directory/settings.go` `PageSettings` (found in verification): a `client_id` over `MaxSlug` is read as `""` (the default's settings alone) and not sent to the database; and (all three choke points) a value with invalid UTF-8 or a NUL byte is not found without a query, which PostgreSQL answered with an error (a 500 at `/login`); tests in `directory/limits_test.go` and `web/limits_test.go` `TestLoginUnstorableName`

## 2. Field maxima in `internal/auth` (Decisions 3, 4, 6, 8)

- [x] 2.1 `service.go` `Login` (design Decision 3): the length checks come before `db.Key`; an empty name or one over `directory.MaxLogin` → account key `""` and name `""`; a password over `MaxPasswordLen` characters → name and password `""`, the account key of a within-limit name kept; then the ordinary path (throttle, `UserByLogin("")` without a query, dummy Argon2id, `ErrBadCredentials`)
- [x] 2.2 `resets.go` `RequestReset`: a name over `MaxLogin` queues no background job (the throttle and the answer unchanged)
- [x] 2.3 `signup.go` `RequestSignUp`: an empty email or one over `MaxEmail` characters → throttle account key `""` (address only), before `db.Key`; `CompleteSignUp`: a password over `MaxPasswordLen` is a wrong password after the throttle, without `hasher.Verify`
- [x] 2.4 `pending.go` `SecondFactor` and `verify.go` `VerifyCode`: new `maxCode = 32`; a longer code is `ErrWrongCode` after the throttle, before `checkTOTP`, `useRecoveryCode` or the email-code HMAC; `passkeys.go` `PasskeyLogin` and `checkPasskey`: new `maxCredential = 16 << 10`; a longer answer is a failure (as a parse failure today) before `ParseCredentialRequestResponseBytes`
- [x] 2.5 `service.go` `ChangePassword`: a current password over `MaxPasswordLen` is `ErrBadCredentials` after the throttle, before `storedHash`; `resets.go` and `verify.go`: the literal `100` of `validReset` and `validVerification` becomes the exported `MaxLinkToken`
- [x] 2.6 Tests (`internal/auth`): over-long name → `ErrBadCredentials`, address counted, no account counter holds it (inspect `Throttle`), no user query; empty name likewise; over-long password at sign-in with alice's name → `ErrBadCredentials`, counted on `login:alice` (a sixth such attempt within a second of five wrong passwords is throttled), no user query; over-long password at sign-up confirmation and password change refused as wrong; over-long code counted and no recovery code used up; over-long credential refused; over-long and empty sign-up email counted on the address only and refused ("too long", "required")

## 3. Pages (Decisions 1, 2, 7)

- [x] 3.1 `internal/web/web.go`: `const maxFormBody = 64 << 10`; `page` and `adminhost.go` `plain` wrap every request body in `http.MaxBytesReader` and call `r.ParseForm()` (error ignored: an over-cap body becomes an empty form; a multipart or other non-form body is not parsed and, `r.PostForm` being set, never reaches `ParseMultipartForm`) before the session lookup and the handler
- [x] 3.2 `pages.go` `login`: the 401 page shows the name only when within `directory.MaxLogin`
- [x] 3.3 `signup.go` `signup`: the form shown again keeps `username`, `email`, `display_name` each only when within `MaxUsername`, `MaxEmail`, `MaxName`; `pages.go` `reset`: a token over `auth.MaxLinkToken` → the invalid-link page before the passwords are compared (design Decision 7), so it is never written back into the form
- [x] 3.4 `oidc.go` `rpLogout`: `client_id` over `directory.MaxSlug`, `post_logout_redirect_uri` over `directory.MaxURILen` or `state` over `oidc.MaxState` characters → 400 "This sign-out link is invalid." in the default theme, before `LogoutHint` and `ClientBySlug`
- [x] 3.5 Tests (`internal/web`): 1 MiB `POST /login` → 401 page identical to an unknown name, at most 64 KiB read (a counting body), connection closed; 10 MiB name → 401 without the name in the body; `POST /login` as `multipart/form-data` with alice's correct name and password → 401, no session, no temporary file; over-cap `POST /signup`, `/password/reset`, `/login/mfa`, `/logout` → each form's ordinary bad-input answer; `POST /password/reset` with a 1 000-character token and two different passwords → invalid-link page without the token; sign-up with a 5000-character username → 400, field empty, address kept, no mail; `GET /oauth2/logout?client_id=<10 000>` signed in → 400, value not in the body, session remains; admin-host `POST /logout` with an over-cap body still signs out (no fields needed); golden pages unchanged (no template change, design Decision 7)
- [x] 3.6 Worst-case forms (design Decision 1): `internal/auth/authtest` `SoftKey` gets a way to choose its credential id length; alice registers 20 soft keys with 1023-byte ids, passes the password step and answers `/login/mfa` with one of them through the real mux → signed in; the worst-case `/signup` form (1024 four-byte characters twice, 64/254/128 four-byte characters for username, email, display name as far as the directory rules accept them, a 2048-byte return target, form-encoded) posted → reaches the sign-up logic (an answer other than the empty form's "Required.")

## 4. JSON APIs and OIDC (Decision 8)

- [x] 4.1 `internal/web/me.go` `decode`: a `*http.MaxBytesError` → 413 `too_large` "the body must be at most 64 KiB"
- [x] 4.2 Tests: 100 KiB `PATCH /api/me` → 413 and unchanged; 100 KiB `PATCH /api/objects/{id}` → 413 and unchanged; a 255 KiB avatar is still accepted up to its own limit
- [x] 4.3 `internal/oidc`: test that a 100 KiB `POST /oauth2/token` is 400 `invalid_request` and authenticates no client (`maxForm` unchanged); a `client_id` of 10 000 characters in `Authorization: Basic` is `invalid_client` without a query (Decision 5)

## 5. Docs

- [x] 5.1 `docs/admin/security.md`: a short "Request limits" paragraph: 64 KiB per form or JSON body (images: their own limits), the field maxima of design Decision 4 in one sentence, over-long input answered as bad input and never shown back; page forms are read only as `application/x-www-form-urlencoded` (a `curl -F` script must use `--data-urlencode`); a body limit in the proxy, if any, must be at least 64 KiB on the idp's routes (larger for the avatar and theme uploads)
- [x] 5.2 `docs/users/signing-in.md` only if it states a sign-in name or code length today (check; otherwise no change)

## 6. Checks

- [x] 6.1 `development/dev check` passes
- [x] 6.2 `development/dev test` passes (store tests on all three databases)
- [x] 6.3 `development/dev ui-check` passes (no Angular change: the apps already show a 413's message; no template change: design Decision 7)
- [x] 6.4 `npx openspec validate request-limits --strict` passes
