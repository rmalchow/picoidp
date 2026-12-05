## Why

The security review of 2026-12-05 (`findings/security.html`, finding **S2**, verified severity
medium) found that a user who reacts to a compromise by changing their credentials does not end it.

Two terms first, as the oidc spec uses them:

- A **sign-in** (one row of the `grants` table, Go type `grant` in `backend/internal/oidc/oidc.go`)
  is one user signed in to one application (an OIDC **client**, e.g. `wiki`). It starts as an
  authorization code and, once the code is exchanged at `/oauth2/token`, holds the hash of the
  client's current **refresh token** — the long-lived token the application trades for new access
  tokens without bothering the user.
- A sign-in is **offline** when its scope contains `offline_access` (`grant.offline()`,
  `oidc.go:141`), and **online** otherwise. An online sign-in is tied to the idp **session** it was
  made in (the browser's `__Host-idp_session` cookie, a `sessions` row): every refresh checks that
  session (`grantAlive`, `backend/internal/oidc/grants.go:49`), so the sign-in dies with it. An
  offline sign-in skips that check on purpose — it is meant for a phone app or a sync job that must
  keep working after the browser signed out — and lives 30 days after its last use, at most 90 days.

Today exactly one thing revokes offline sign-ins: the directory's `EndGrants` hook
(`oidc.go:71`), which fires when a user becomes inactive (disabled, expired, deleted). A user's own
credential changes do not:

| credential change | code | what it ends today |
|---|---|---|
| password set through a reset link | `ResetPassword`, `backend/internal/auth/resets.go:173` | every session of the user |
| password change in My profile | `ChangePassword`, `backend/internal/auth/service.go:445` | every other session |
| first second factor (TOTP or passkey) | `firstFactor`, `backend/internal/auth/totp.go:171`, reached from `ConfirmTOTP` and `FinishPasskeyRegistration` (`passkeys.go:298`) | every other session |

None of them touches `grants`.

**Worked example.** Someone uses alice's unlocked browser for two minutes and runs the code flow for
the public client `wiki` with `scope=openid offline_access`. No prompt appears (no consent step, by
design), and the result is a refresh token on the intruder's machine. Alice notices, resets her
password and sets up TOTP. Her sessions end — but the stolen refresh token still answers 200 at
`/oauth2/token` for up to 90 days. Her only remedy today is to ask an administrator to run
`DELETE FROM grants;` (`docs/admin/security.md`, "Sign everyone out"), which signs out every user's
applications.

The owner decided on 2026-12-05 that a credential change revokes the user's offline sign-ins, **those
made in the session that stays included**: in the worked example the intruder's sign-in was made in
exactly the browser session alice keeps when she changes her password in My profile, and the idp
cannot tell alice's own phone app from the intruder's.

## What Changes

- **A credential change revokes every offline sign-in of the user**, in the same database
  transaction as the credential write: a password set through a reset link, a password change in My
  profile, and the adding of the user's first second factor (TOTP or passkey). The next refresh of
  such a sign-in is refused with `invalid_grant`, and a code of one not yet exchanged is refused too.
- **Online sign-ins are unchanged.** Those of ended sessions already die with them; those of the
  session that stays — the admin app's own sign-in to the built-in client `idp-admin` among them —
  keep working, as the session does.
- **What does not count as a credential change**: the silent re-hash of a password on sign-in
  (`rehash`, `service.go:261`: same password, new parameters), sign-up (`signup.go:338`: a user
  created in that transaction, who has no sign-ins), adding a second or further factor, removing a
  factor, and issuing recovery codes. The admin API sets no password.
- **Mechanism**: a new function-field hook `CredentialChanged func(tx *gorm.DB, userID uuid.UUID) error`
  on `auth.Service`, beside `SessionRotated`, set by `oidc.New` and called at the three sites after
  their session delete. `auth` keeps not knowing the `grants` table.
- **Docs**: `docs/admin/security.md` says what a credential change revokes, and that changing the
  password is the user's own remedy; the caveats in `docs/users/caveats-and-faq.md` and
  `docs/users/signing-in.md` that say the opposite go, and the password and first-factor rules in
  `signing-in.md` name the offline sign-ins. My profile's status line after a password change says it
  too.

No new table, column, setting, endpoint, audit event, log line or dependency.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `oidc`: "Refresh tokens" — a password reset, a password change and the adding of a first second
  factor revoke every offline sign-in of the user.
- `authentication`: "Password reset" — setting a password through the link also ends the user's
  offline sign-ins.
- `profile`: "Password change" and "Recent authentication" — the password change and the first second
  factor also end the caller's offline sign-ins, those of the current session included.

## Impact

- `backend/internal/auth/service.go`: the `CredentialChanged` field and a nil-safe helper;
  `ChangePassword` calls it. `backend/internal/auth/resets.go` (`ResetPassword`) and
  `backend/internal/auth/totp.go` (`firstFactor`) call it.
- `backend/internal/oidc/oidc.go`: `New` sets the hook inside the existing `if authn != nil`.
- `backend/internal/oidc/store_test.go`: one store test (all three databases).
- Docs: `docs/admin/security.md`, `docs/users/caveats-and-faq.md`, `docs/users/signing-in.md`.
- `frontend/projects/profile/src/app/security.ts`: the one-line status after a password change also
  names the applications' long-lived sign-ins (today: "Your other sessions have ended."). No other
  frontend change.
- No migration, no API shape change.
- **Behaviour change for users**: an application holding an offline refresh token (a phone app, a
  sync job) must be signed in again after that user resets or changes their password or adds their
  first second factor.
