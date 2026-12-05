Paths are under `backend/` or `frontend/projects/` unless written out. Store tests run on SQLite,
PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Schema and directory (design Decisions 1, 2, 14)

- [x] 1.1 `migrations/{sqlite,postgres,mysql}/00018_email_verification.sql`: `users.email_verified` boolean NOT NULL default false; table `email_verifications` (`id`, `user_id` UNIQUE FK cascade, `email`, `code_hash`, `token_hash` UNIQUE, `created_at`, `expires_at`); `password_resets.email` NOT NULL default `''` (Decision 16); MariaDB with `IF NOT EXISTS` and `VARCHAR(254)` for addresses; header comment naming this change; the parity check of `scripts/check.sh` passes
- [x] 1.2 `internal/directory/model.go`: `User.EmailVerified`; `CreateUser` and `Bootstrap` store false; `SignUpUser` stores true and records `user.email.verified` `{"via":"signup"}` in its transaction
- [x] 1.3 `internal/directory/users.go` `UpdateUser`: an email change sets `email_verified` false in the same row update and, when it was true, adds `email_verified` `[true, false]` to the `user.update` changes
- [x] 1.4 Store tests: created by administrator/bootstrap unverified; email change clears (also case-only change); other changes keep it; existing rows false after migration

## 2. Verification core in `internal/auth` (Decisions 3, 4, 5, 8, 15)

- [x] 2.1 `model.go`: `emailVerification` row type (with `Email`), `passwordReset.Email`; `auth.New`'s `EmailChanged` hook also deletes `email_verifications`
- [x] 2.2 New `verify.go`: `verifyState` (with `At`) sealed under `"email-pending"` for `VerifyTTL` 30 min; `openVerify` (user active, password fingerprint if set); `issueVerification` (6-digit code, 256-bit token, HMAC `"email-code"` bound to user id, SHA-256 token, the address mailed stored in the row; one row per user; under a minute old → keep, send nothing; mail `mail.VerifyEmail` in the background; never logs code, token or link); a code or link is usable only while `users.email` equals the row's `email`; `markVerified(tx, userID, email, via)` as the compare-and-set `UPDATE users SET email_verified = TRUE WHERE id = ? AND email = ? AND email_verified = FALSE` (row deleted; `user.email.verified` only when one row changed) — Decision 16
- [x] 2.3 `finish` in `service.go` in front of `completeLogin` for `Login`, `SecondFactor`, `PasskeyLogin`; `Outcome.Verify`; `SecondFactor` and `PasskeyLogin` return `Outcome`; `PasskeyLogin` takes the return target; `completeLogin` takes the authentication time (callers other than the verification pass now)
- [x] 2.4 `VerifyCode(ctx, pending, code, client, prev)`: verified meanwhile → complete without code; empty code while unverified → `ErrWrongCode` before the throttle (not counted); otherwise throttle `mfa:email:<id>` + address; correct code → `markVerified(code)` and `completeLogin` with the sealed methods; wrong → `ErrWrongCode`; `ResendVerification(ctx, pending)`; `PendingVerification(ctx, pending)` (masked address, return)
- [x] 2.5 `ValidVerifyToken`, `VerifyLink(ctx, token, pending, client, prev)`: verifies (`link`), completes when `pending` opens for the same user, otherwise returns the return target of a same-user cookie that opens
- [x] 2.6 `resets.go`: `RequestReset` sends only when `u.EmailVerified` (inside the background job); `send` stores the address it mails to; `validReset` refuses a row whose `email` differs from the user's; `ResetPassword` calls `markVerified(…, r.Email, reset)` in its transaction
- [x] 2.7 `purge.go`: delete expired `email_verifications`
- [x] 2.8 `internal/mail`: `templates/verify-email.txt` and constant `VerifyEmail` (design Decision 13 text); mail test checks the code is not in the subject
- [x] 2.9 Tests (`internal/auth`): each sign-in path of an unverified user yields `Verify` and no session; code completes with the original methods (`pwd otp mfa`); wrong code; throttle separate from `mfa:<id>`; resend within a minute keeps the pair; replacement after a minute; email change voids code and link; expired; password reset meanwhile voids the pending verification; link completes only for the same user; forgot sends nothing for unverified; reset verifies and audits once; sign-up creates verified; no code/token in the log or the tables in plain; a reset or verification row whose `email` is not the user's current address neither works nor verifies (the race of Decision 16, provoked by writing the row directly); a session completed by code carries the sealed authentication time; pre-upgrade reset rows (`email` `''`) refused

## 3. Pages (Decisions 3, 7, 13)

- [x] 3.1 `internal/web/web.go`: routes `GET`/`POST /login/email`, `GET`/`POST /login/email/verify` under the cross-origin check; cookie `__Host-idp_verify` helpers (`Max-Age` 1800); templates `email`, `email-verify` in the page list, not in `scripted`
- [x] 3.2 `pages.go` `login`, `mfa.go` `mfa` and `passkeyLogin`: on `out.Verify` set the cookie (clear `__Host-idp_mfa`), redirect to `/login/email`
- [x] 3.3 New `internal/web/verify.go` and templates `email.html`, `email-verify.html`: the answers of design Decision 13's table; the return target re-checked with `safeReturn` on completion; link page GET shows the confirm form with "Confirm this address only if you are signing in right now." (Decision 7), POST verifies and completes or shows "Your address is verified. Sign in to continue."; invalid link → "This link is invalid or has expired."; `theme.go` `pageClient`: the email verification form belongs to its pending verification's return target
- [x] 3.4 Tests (`internal/web`): redirects to `/login/email` from all three paths; 401 wrong code; 401 and not counted for an empty code; 429; cross-site POST refused; CSP without script; masked address; crm's theme on `/login/email`, default theme on the link pages; GET of the link changes nothing; same-browser and other-device link; golden pages updated

## 4. OIDC and APIs (Decisions 9, 10, 11)

- [x] 4.1 `internal/oidc/claims.go`: `email_verified` = `u.EmailVerified`; test for both values in ID token and userinfo
- [x] 4.2 `internal/web/admin.go` `objectsJSON`, `refsJSON`: `email_verified`; tests for object, children, members
- [x] 4.3 `admin_test.go`: patch with `email_verified` → 400 and unchanged; password reset with `write` only → 403; reset to an unverified address → 202 and mailed
- [x] 4.4 `internal/web/me.go` `profileOf`: `email_verified`; `me_test.go`: returned; a patch naming it → 400

## 5. Apps (Decision 11)

- [x] 5.1 `admin/src/app/admin-api.ts`: `email_verified` on user objects and references
- [x] 5.2 `object-pane.ts` (pill beside the name), `user-attrs.ts` (pill beside Email, both modes; done as a `mark` on the Email field of `fields.ts`, which `attr-form.ts` shows beside the label), `object-list.ts` and `relations.ts` (pill after the factor pills); no control to set it; specs for each
- [x] 5.3 `profile/src/app/me-api.ts` (`email_verified` on `Profile`), `profile.ts`: "Verified" / "Not verified" beside the email; `profile.spec.ts`
- [x] 5.4 `admin/src/app/audit-list.ts`: `user.email.verified` reads "+ Email verified" (`NOUN['user.email']`, `VERB['verified']`, adding set; Decision 17); `audit-list.spec.ts`

## 6. Docs

- [x] 6.1 `deployment/README.md` (~line 270): replace "`email_verified` is always `true`" with the new behaviour and an upgrade note (existing users unverified; next sign-in asks; forgot-password needs a verified address; administrators sign in once right after upgrading; reset links in flight stop working; rollback is backup restore, the previous image refuses schema 18)
- [x] 6.2 `docs/admin/security.md` (~line 166): `write` on a user no longer leads to a takeover through the public reset; the remaining link risk (design Risks) stated plainly; checklist adjusted
- [x] 6.3 `docs/admin/mail.md`: `verify-email` row in the template table; mail outage now stops unverified sign-ins
- [x] 6.4 `docs/admin/troubleshooting.md` ("first administrator never set a password": `/password/forgot` needs a verified address; the empty-database and SQL recoveries of Decision 18; "no `mail sent`" also when the address is unverified), `installation.md` (~line 136, expired first link), `keys-and-secrets.md` (pepper lost: only verified users recover through `/password/forgot`; the key encryption key also keys pending verification codes), `overview.md` (route table: `/login/email`, `/login/email/verify`), `docs/users/theming.md` (the email verification form is themed like the second-factor form)
- [x] 6.5 `docs/development.md`: signing in as seeded users and the expired first link no longer go through `/password/forgot`; use the admin app's Send password reset (Decision 18)
- [x] 6.6 `docs/users/signing-in.md` (sign-in, reset, Profile section), `caveats-and-faq.md` (remove the always-true caveat; FAQ "Why am I asked to confirm my address?"), `example-setups.md` (~line 199), `applications.md` (claims table note), `audit-log.md` (address verified), `admin-app.md` (Unverified pill; no way to set it), `self-sign-up.md` (sign-up verifies)

## 7. Checks

- [x] 7.1 `development/dev check` passes
- [x] 7.2 `development/dev test` passes (store tests on all three databases)
- [x] 7.3 `development/dev ui-check` passes
- [x] 7.4 `npx openspec validate email-verification --strict` passes
- [ ] 7.5 Owner hand check in the browser: an unverified user signs in, receives the mail (local mail catcher), enters the code; another follows the link on a second browser; admin app shows the Unverified pill; profile shows the state — deferred: archived before this check (2026-12-05); it is done after the fact.
