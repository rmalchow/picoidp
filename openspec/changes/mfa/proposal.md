## Why

After `login` and `profile`, a user proves who they are with one thing only: a password. Anyone who learns
it (phishing, reuse from a breached site, a shoulder) is that user, in the idp and, once `oidc` lands, in
every application behind it. This change adds **second factors** and **passwordless sign-in**:

- a **second factor** is something the user has, asked for after the password: here a code from an
  authenticator app (TOTP), a passkey, or a one-time recovery code;
- **passwordless sign-in** is signing in with a passkey alone, no password typed at all.

It comes now, before `oidc`, so that `oidc` can tell applications from its first day how a user signed in
(the `amr` and `acr` claims, explained below) and can honour an application that demands a second factor
(`acr_values=mfa`).

The three kinds of second factor, in the words used throughout this change:

- **TOTP** (Time-based One-Time Password, RFC 6238): the user scans a QR code into an app such as Aegis,
  Google Authenticator or 1Password. App and idp share a random secret, the *seed*; every 30 seconds both
  compute the same six-digit code from the seed and the current time. Typing the code proves the user holds
  the phone with the seed.
- **Passkey** (a WebAuthn credential): a key pair made by the user's device (phone, laptop, security key or
  password manager). The private key never leaves the device; the idp stores only the public key. To sign
  in, the device signs a random challenge from the idp after the user unlocks it with a fingerprint, face or
  PIN. Because of that unlock, one passkey is already two factors: the device (have) plus the fingerprint or
  PIN (are / know). The browser API for this is `navigator.credentials`.
- **Recovery code**: ten random codes such as `k3m7p-x2r6q`, shown once when the first second factor is
  added, each usable once instead of the TOTP code or passkey, for the day the phone is lost.

## What Changes

- **Sign-in becomes two steps for users who have a second factor.** `POST /login` with the right password
  no longer creates a session for such a user; it sets a short-lived *pending sign-in* cookie (5 minutes,
  encrypted, naming the user) and redirects to the new server-rendered page **`/login/mfa`**, which asks
  for a TOTP code, a passkey or a recovery code. Only then is the session created. Users without a second
  factor sign in exactly as before.
- **"Sign in with a passkey" on `/login`**, next to the password form: the browser offers the user's
  passkeys for this site without a username being typed (a *discoverable* credential, see design), and the
  signed answer creates a session directly. Users who do not use passkeys see no difference.
- **The only JavaScript on the server-rendered pages**: one small embedded script, `/static/passkey.js`,
  loaded by `/login` and `/login/mfa` only. Without JavaScript (or in a browser without passkey support)
  the passkey buttons stay hidden and the password and code forms work as before.
- **Sessions record how the user signed in** (`amr`, Authentication Methods References, RFC 8176 values):
  `pwd` (password), `pwd otp mfa` (password plus TOTP or recovery code), `pwd hwk mfa` (password plus
  passkey), `hwk mfa` (passkey alone). The session's **`acr`** (Authentication Context Class Reference, the
  "level" `oidc` will put in tokens) is derived from it: `mfa` when `amr` contains `mfa`, `pwd` otherwise.
- **Self-service in the profile app's Security tab** (`/profile/security`), over new `/api/me/mfa/…`
  endpoints on the base host:
  - **Authenticator app**: set up (QR code plus the secret as text, confirmed by a first code), remove;
  - **Passkeys**: add (the Angular app runs the browser's registration through `navigator.credentials`),
    rename, remove; several per user, each with a name such as "MacBook" or "YubiKey";
  - **Recovery codes**: ten issued automatically with the first second factor, shown once; the count left;
    "generate new codes" replaces them all.
  - Adding or removing a factor and generating codes require a **recent sign-in** (within the last
    15 minutes); otherwise the API answers `403 reauth_required` and the app offers "Sign in again".
  - Adding a first second factor ends the user's other sessions, as a password change does.
- **Storage**: new tables `totp_secrets`, `recovery_codes`, `passkeys` (migration `00006_mfa`, all three
  dialects). TOTP seeds are encrypted; recovery codes are stored only as keyed hashes; passkeys store public
  keys only.
- **New required setting `IDP_KEY_ENCRYPTION_KEY`**: 32 random bytes in base64. It encrypts TOTP seeds,
  keys the recovery-code hashes and seals the pending sign-in cookie and the passkey/TOTP ceremony state;
  `oidc` will reuse it to encrypt its token-signing keys. **BREAKING** for deployments: the binary refuses
  to start without it. `development/dev` generates it once, as it does the pepper.
- **Throttle**: second-factor attempts are counted per user and per client address, with the account delay
  capped at 15 minutes instead of 1 and the count kept until a success or for 24 hours (instead of being
  forgotten 15 minutes after the delay), because a six-digit code is far easier to guess than a password.
- **New dependencies**: `github.com/go-webauthn/webauthn` (the WebAuthn protocol: CBOR, COSE keys,
  signature and flag checks) and `rsc.io/qr` (QR code PNG for the TOTP setup, no transitive dependencies).

## Capabilities

### New Capabilities

None. Second factors are part of how users prove their identity (`authentication`) and of what they manage
about themselves (`profile`).

### Modified Capabilities

- `authentication`: "Sign-in" (two steps for users with a second factor; the passkey sign-in), "Sign-in
  throttle" (second-factor and passkey attempts), "Cross-site request forgery" (the new forms), "Page
  responses" (the passkey script); new requirements for the second-factor step, passkey sign-in,
  authentication methods and level, TOTP, passkeys, recovery codes and the audit of factor changes.
- `profile`: new requirements for the second-factor overview, recent authentication, TOTP set-up and
  removal, passkey management and recovery codes over `/api/me/mfa/…`, each including what the Security
  section shows.
- `platform`: a new "Key encryption key" requirement (`IDP_KEY_ENCRYPTION_KEY`).

`access-control` is unchanged: its "Self-service profile" rule and the `credentials` permission already
cover this (users manage their own factors; an administrator's removal, `DELETE /api/users/{id}/mfa`, comes
with `admin-api`). `directory` is unchanged: the new rows go with the user through foreign keys.

## Impact

- New: `backend/internal/kek` (the key encryption key: AES-256-GCM, derived subkeys, sealed tokens),
  `backend/internal/auth/totp.go`, `recovery.go`, `passkeys.go`, `pending.go`,
  `backend/internal/web/mfa.go` (pages `/login/mfa`, `/login/passkey`), `backend/internal/web/me_mfa.go`
  (`/api/me/mfa/…`), `templates/mfa.html`, `static/passkey.js`, migration `00006_mfa` in all three
  dialects; in the profile app `frontend/projects/profile/src/app/mfa.ts` (the Security tab's new sections)
  and `webauthn.ts`.
- Changed: `internal/config` (`IDP_KEY_ENCRYPTION_KEY`), `internal/auth` (`Login` returns either a session
  or a pending sign-in; throttle cap per key kind; `Session.ACR`), `internal/web` (login page and template,
  per-page CSP, mount), `cmd/idp/main.go` (wiring), the Security tab (`security.ts`, `me-api.ts`),
  `development/dev` and `.env.example` (generate the key), `development/docker-compose.yml`,
  `deployment/docker-compose.example.yml`, `deployment/README.md`, `docs/development.md`.
- What later changes build on: `oidc` emits `amr` and `acr` from the session, sends a user whose session
  is `pwd` through `/login` again when a client asks `acr_values=mfa`, and encrypts its signing keys with
  `kek`; `admin-api` adds `DELETE /api/users/{id}/mfa` (with `credentials` on the user) on top of this
  change's removal functions.
