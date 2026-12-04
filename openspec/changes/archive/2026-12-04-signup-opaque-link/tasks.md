## 1. Storage

- [x] 1.1 Add `backend/migrations/{sqlite,postgres,mysql}/00017_pending_signups.sql`, Up only, one `CREATE TABLE` each, types and lengths as design Decision 1 names them
- [x] 1.2 Add the `pendingSignup` row type with `TableName() "pending_signups"` in `backend/internal/auth/model.go`

## 2. Sign-up flow

- [x] 2.1 In `RequestSignUp`, move the storing into the mail job: take the cap slot, then `newToken()`, then insert the row (`now := s.ts()`, expiry `now + SignupTTL`, 10-second timeout), then send `/signup/verify?token=<token>`. A failed insert logs the fixed message `signup not stored` without error text and sends nothing (Decision 2)
- [x] 2.2 Replace the seal in `openSignUp` with the lookup by `tokenHash` and `expires_at > utc(now)`, returning `(signupState, bool, error)`: only not-found is invalid, other errors reach the callers. Refuse a token whose length is not 43 without a query; keep the pepper check (Decision 3)
- [x] 2.3 Remove `signupPurpose`, `sealSignUp`, `maxSignupToken` and the dropped-return-target fallback, and the "sealed" wording in `signup.go`'s comments (Decision 4)
- [x] 2.4 Delete expired pending sign-ups in `PurgeExpired`; update its comment and the purge log message (Decision 5)

## 3. Tests

- [x] 3.1 Auth sign-up tests: a helper inserting a pending row directly (for the unknown-pepper and expired cases); link length (43-character token); a 2 000-character return target kept; nothing stored at the cap (`TestSignUpMailCap` counts rows); token not in the table; unknown and altered tokens invalid; a database error is not "invalid"; used twice; replay after deletion; wrong password. Drop the "other key" case
- [x] 3.2 Web sign-up tests (`backend/internal/web/signup_test.go`): the long-return-target case now expects the return target kept, not `/profile/`
- [x] 3.3 Purge test: an expired pending sign-up is deleted, an unexpired one kept
- [x] 3.4 Store tests pass on all three dialects (`development/dev test`)

## 4. Docs and checks

- [x] 4.1 Admin docs (design Decision 6): `security.md`, `operations.md` (purge row, "leave nothing behind", log table, 00017 upgrade row), `configuration.md`, `mail.md`, `keys-and-secrets.md` (KEK rows; pending rows hold third parties' addresses, and backups keep them)
- [x] 4.2 `development/dev check` passes; `npx openspec validate --strict` passes
- [x] 4.3 In the dev stack, sign up through https://wiki.idp.acmealias.org and check that the mail in mailpit carries a 93-character link that confirms
