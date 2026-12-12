## Why

An administrator looking at a user today can see *what* the user holds (a password, an authenticator app, two
passkeys) but not whether any of it is still in use. "Has anyone signed in as `yusuf` this year?" and "is
this old passkey of walter's still alive?" have no answer short of searching the audit log by hand. Spotting
dormant accounts and forgotten factors is the everyday reason to look at a directory, so the dates belong
next to the things they describe.

## What Changes

- **Last sign-in of a user.** A new nullable column `users.last_sign_in_at` is written whenever a sign-in
  *completes*: a new session is made or an existing one renewed by a full sign-in, including the resume of a
  remembered sign-in ("Remember me", which signs the user in again without a password). It is **not** written
  by a step-up (a session proving one more factor for an application that asks for more), by an ordinary
  request on a session, or by an application refreshing its tokens. Users who never signed in since the
  upgrade read as "never".
- **Last use of the authenticator app (TOTP).** Not stored anew: `totp_secrets.last_step` already records the
  last 30-second step whose code was accepted (that is how a code is refused when replayed). Its start time is
  the last use, except that enrolment itself also writes it; a step no later than the one following the
  enrolment's counts as "not used yet".
- **Last use of a passkey.** Already stored (`passkeys.last_used_at`) and already shown in My profile; now also
  given to the admin app, as the latest use across the user's passkeys.
- **Admin app.** The Users list gets a "Last sign-in" column. A user's Sign-in section gets a "Last sign-in"
  row, and its Second factors row says when the authenticator app and the passkeys were last used.
- **My profile.** Security's authenticator line says "used <date>" once it has been used, as passkey lines do.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: a new requirement, Last sign-in (what writes it and what does not); TOTP gains its last
  use.
- `admin-api`: Browsing returns a user's last sign-in and its factors' last uses; Search lists them with the
  second factors.
- `admin-ui`: Object lists (Last sign-in column) and Attribute display (Sign-in section rows).
- `profile`: Second factors overview returns and shows the authenticator app's last use.

## Impact

- Migration `00009_last_sign_in.sql` in all three dialects: one nullable column on `users`.
- `backend/internal/auth`: `completeLogin` writes the column; `SecondFactors` also reads the factors' last
  uses; a batch read of last sign-ins; the profile's MFA overview carries the TOTP's last use.
- `backend/internal/web/admin.go` (`rowsOf`), `me_mfa.go`.
- `frontend/projects/admin` (`object-list.ts`, `user-attrs.ts`, `rules.ts`, `admin-api.ts`),
  `frontend/projects/profile` (`mfa.ts`, `me-api.ts`).
- No new endpoint, setting or dependency.
