Paths are under `backend/` unless written out. The oidc store tests run on SQLite, PostgreSQL and
MariaDB (`dbtest.Each`, `development/dev test`).

## 1. Hook (design Decisions 1, 2, 3)

- [ ] 1.1 `internal/auth/service.go`: field `CredentialChanged func(tx *gorm.DB, userID uuid.UUID) error` beside `SessionRotated`, with the comment of design Decision 1; nil-safe helper `credentialChanged(tx, userID)`
- [ ] 1.2 Call `s.credentialChanged(tx, u.ID)` after the session delete in `ResetPassword` (`internal/auth/resets.go`), `ChangePassword` (`internal/auth/service.go`) and `firstFactor` (`internal/auth/totp.go`, `cur.User.ID`); an error rolls the transaction back. Not in `rehash`, `CompleteSignUp`, factor removal or recovery codes (Decision 3). Update the doc comments of the three functions to name the offline sign-ins
- [ ] 1.3 `internal/oidc/oidc.go` `New`: set `authn.CredentialChanged` inside the existing `if authn != nil` (select `id`, `scope` of the user's grants, keep those with `g.offline()`, delete them by id; nothing to do when none); extend `New`'s doc comment

## 2. Test (`internal/oidc/store_test.go`)

- [ ] 2.1 New `TestCredentialChange`: alice, in one session, gets an offline and an online refresh token for `wiki`; `f.a.ChangePassword` with the `*auth.Current` that `f.a.Session(ctx, cookie)` returns for that session → the offline refresh is `invalid_grant`, the online refresh succeeds. Then a fresh offline token and `f.a.ResetPassword` with a known token: `passwordReset` is unexported in `auth`, so the test inserts the row through `gdb.Table("password_resets")` (`id`, `user_id`, `email` = alice's address, `token_hash` = hex SHA-256 of the token, `created_at`, `expires_at` after the fixture clock) → the offline refresh is `invalid_grant`

## 3. Docs

- [ ] 3.1 `docs/admin/security.md` (sessions paragraph above "Sign everyone out"): a password reset, a password change and a first second factor also revoke the user's `offline_access` refresh tokens, those of the current browser included; changing the password is the user's own remedy after a compromise — from a browser the intruder no longer holds, or through "Forgot your password?", since a change keeps the current session (design Risks); `DELETE FROM grants;` stays for everyone at once
- [ ] 3.2 `docs/users/caveats-and-faq.md`: the caveat "Changing your password does not end long-lived application sign-ins" goes, or turns into what it now does (apps with long-lived access must be signed in again)
- [ ] 3.3 `docs/users/signing-in.md`, three places: "Passwords" (setting a password through the link and changing it also end applications' long-lived access, the current browser's included), "Rules worth knowing" (setting up the first factor does the same), and the Sessions caveat (long-lived application access ends when you reset or change your password or set up your first second factor, besides disabling and the application's own sign-out)

## 4. Profile app

- [ ] 4.1 `frontend/projects/profile/src/app/security.ts`: the status after a password change ("Your password has been changed. Your other sessions have ended.") also says that applications' long-lived sign-ins have ended, so a user whose phone app then asks to sign in again knows why. No other UI change: the first-factor flow shows the recovery codes, and its effect on sessions is not announced today either

## 5. Checks

- [ ] 5.1 `development/dev test`, `development/dev check` and (task 4.1 touches `frontend/`) `development/dev ui-check` pass; `npx openspec validate credential-change-revokes-offline --strict` is clean
