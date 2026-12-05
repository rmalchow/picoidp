Paths are under `backend/` unless written out. The oidc store tests run on SQLite, PostgreSQL and
MariaDB (`dbtest.Each`, `development/dev test`).

## 1. Hook (design Decisions 1, 2, 3)

- [ ] 1.1 `internal/auth/service.go`: field `CredentialChanged func(tx *gorm.DB, userID uuid.UUID) error` beside `SessionRotated`, with the comment of design Decision 1; nil-safe helper `credentialChanged(tx, userID)`
- [ ] 1.2 Call `s.credentialChanged(tx, u.ID)` after the session delete in `ResetPassword` (`internal/auth/resets.go`), `ChangePassword` (`internal/auth/service.go`) and `firstFactor` (`internal/auth/totp.go`, `cur.User.ID`); an error rolls the transaction back. Not in `rehash`, `CompleteSignUp`, factor removal or recovery codes (Decision 3). Update the doc comments of the three functions to name the offline sign-ins
- [ ] 1.3 `internal/oidc/oidc.go` `New`: set `authn.CredentialChanged` inside the existing `if authn != nil` (select `id`, `scope` of the user's grants, keep those with `g.offline()`, delete them by id; nothing to do when none); extend `New`'s doc comment

## 2. Test (`internal/oidc/store_test.go`)

- [ ] 2.1 New `TestCredentialChange`: alice, in one session, gets an offline and an online refresh token for `wiki`; `f.a.ChangePassword` with an `auth.Current` for that session → the offline refresh is `invalid_grant`, the online refresh succeeds. Then a fresh offline token and `ResetPassword` through a reset row (as the auth tests create one) → the offline refresh is `invalid_grant`

## 3. Docs

- [ ] 3.1 `docs/admin/security.md` (sessions paragraph above "Sign everyone out"): a password reset, a password change and a first second factor also revoke the user's `offline_access` refresh tokens, those of the current browser included; changing the password is the user's own remedy after a compromise, `DELETE FROM grants;` stays for everyone at once
- [ ] 3.2 `docs/users/caveats-and-faq.md`: the caveat "Changing your password does not end long-lived application sign-ins" goes, or turns into what it now does (apps with long-lived access must be signed in again)
- [ ] 3.3 `docs/users/signing-in.md` (Sessions caveat): long-lived application access ends when you reset or change your password or set up your first second factor, besides disabling and the application's own sign-out

## 4. Checks

- [ ] 4.1 `development/dev test` and `development/dev check` pass; `npx openspec validate credential-change-revokes-offline --strict` is clean. No frontend change, so `development/dev ui-check` is not required
