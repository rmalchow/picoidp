Paths are under `backend/` unless written out. Store tests run on SQLite, PostgreSQL and MariaDB
(`internal/db/dbtest`, `development/dev test`).

## 1. Directory choke points (design Decision 5)

- [ ] 1.1 `internal/directory/validate.go`: export the limits as `MaxName` (128), `MaxUsername` (64), `MaxEmail` (254) and add `MaxLogin = MaxEmail`; update their uses in the package
- [ ] 1.2 `internal/directory/users.go` `UserByLogin`: a name over `MaxLogin` characters returns `ErrNotFound` without a query
- [ ] 1.3 `internal/directory/clients.go` `ClientBySlug`: a slug over `maxSlug` returns `ErrNotFound` without a query
- [ ] 1.4 Tests: both return `ErrNotFound` for an over-long value and issue no statement (a counting GORM callback or logger); a 254-character address of a real user still matches

## 2. Field maxima in `internal/auth` (Decisions 3, 4, 6, 8)

- [ ] 2.1 `service.go` `Login`: an empty name, a name over `directory.MaxLogin` or a password over `MaxPasswordLen` characters → account key `""`, name and password `""`, before `db.Key`; then the ordinary path (address throttle, dummy Argon2id, `ErrBadCredentials`)
- [ ] 2.2 `resets.go` `RequestReset`: a name over `MaxLogin` queues no background job (the throttle and the answer unchanged)
- [ ] 2.3 `signup.go` `RequestSignUp`: an email over `MaxEmail` characters → throttle account key `""` (address only), before `db.Key`; `CompleteSignUp`: a password over `MaxPasswordLen` is a wrong password after the throttle, without `hasher.Verify`
- [ ] 2.4 `pending.go` `SecondFactor` and `verify.go` `VerifyCode`: new `maxCode = 32`; a longer code is `ErrWrongCode` after the throttle, before `checkTOTP`, `useRecoveryCode` or the email-code HMAC; `passkeys.go` `PasskeyLogin` and `checkPasskey`: new `maxCredential = 16 << 10`; a longer answer is a failure (as a parse failure today) before `ParseCredentialRequestResponseBytes`
- [ ] 2.5 `service.go` `ChangePassword`: a current password over `MaxPasswordLen` is `ErrBadCredentials` after the throttle, before `storedHash`
- [ ] 2.6 Tests (`internal/auth`): over-long name → `ErrBadCredentials`, address counted, no account counter holds it (inspect `Throttle`), no user query; empty name likewise; over-long password at sign-in, sign-up confirmation and password change refused as wrong; over-long code counted and no recovery code used up; over-long credential refused; over-long sign-up email counted on the address only and refused "too long"; **the arithmetic of design Decision 1**: build the worst-case `/login/mfa` passkey form (a user with `MaxPasskeys` passkeys with 1023-byte credential ids: the sealed state from `BeginLogin`, a 5 KB answer, form-encoded) and the worst-case `/signup` form (1024 four-byte characters twice, 254/128/64 four-byte characters, a 2048-byte return target, form-encoded) and assert both are under the web layer's cap (export the cap to the test or repeat the test in `internal/web`)

## 3. Pages (Decisions 1, 2, 7)

- [ ] 3.1 `internal/web/web.go`: `const maxFormBody = 64 << 10`; `page` and `adminhost.go` `plain` wrap every request body in `http.MaxBytesReader` and call `r.ParseForm()` (error ignored: an over-cap body becomes an empty form) before the session lookup and the handler
- [ ] 3.2 `pages.go` `login`: the 401 page shows the name only when within `directory.MaxLogin`
- [ ] 3.3 `signup.go` `signup`: the form shown again keeps `username`, `email`, `display_name` each only when within `MaxUsername`, `MaxEmail`, `MaxName`
- [ ] 3.4 `oidc.go` `rpLogout`: `client_id` over 64, `post_logout_redirect_uri` over 512 or `state` over 512 characters → 400 "This sign-out link is invalid." in the default theme, before `LogoutHint` and `ClientBySlug`
- [ ] 3.5 Tests (`internal/web`): 1 MiB `POST /login` → 401 page identical to an unknown name, response small, connection closed; 10 MiB name → 401 without the name in the body; over-cap `POST /signup`, `/password/reset`, `/login/mfa`, `/logout` → each form's ordinary bad-input answer; sign-up with a 5000-character username → 400, field empty, address kept, no mail; `GET /oauth2/logout?client_id=<10 000>` signed in → 400, value not in the body, session remains; admin-host `POST /logout` with an over-cap body still signs out (no fields needed); golden pages unchanged

## 4. JSON APIs and OIDC (Decision 8)

- [ ] 4.1 `internal/web/me.go` `decode`: a `*http.MaxBytesError` → 413 `too_large` "the body must be at most 64 KiB"
- [ ] 4.2 Tests: 100 KiB `PATCH /api/me` → 413 and unchanged; 100 KiB `PATCH /api/objects/{id}` → 413 and unchanged; a 255 KiB avatar is still accepted up to its own limit
- [ ] 4.3 `internal/oidc`: test that a 100 KiB `POST /oauth2/token` is 400 `invalid_request` and authenticates no client (`maxForm` unchanged); a `client_id` of 10 000 characters in `Authorization: Basic` is `invalid_client` without a query (Decision 5)

## 5. Docs

- [ ] 5.1 `docs/admin/security.md`: a short "Request limits" paragraph: 64 KiB per form or JSON body (images: their own limits), the field maxima of design Decision 4 in one sentence, over-long input answered as bad input and never shown back; a body limit in the proxy, if any, must be at least 64 KiB on the idp's routes (larger for the avatar and theme uploads)
- [ ] 5.2 `docs/users/signing-in.md` only if it states a sign-in name or code length today (check; otherwise no change)

## 6. Checks

- [ ] 6.1 `development/dev check` passes
- [ ] 6.2 `development/dev test` passes (store tests on all three databases)
- [ ] 6.3 `development/dev ui-check` passes (no frontend change expected)
- [ ] 6.4 `npx openspec validate request-limits --strict` passes
