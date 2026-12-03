## Why

On 2026-12-03 the owner tried to register a hardware security key (a USB key that signs WebAuthn
challenges) on My profile → Security. The key had no PIN set. The browser asked him to touch it, he did,
and the idp answered "passkey could not be registered". The new warn log in
`backend/internal/auth/passkeys.go` (`passkeyRefused`) showed why:

```
level=WARN msg="passkey registration refused" step=verify user_id=… error="User verification required but flag not set by authenticator"
```

Some vocabulary first, because the rest of this change depends on it:

- A **WebAuthn ceremony** is one round trip with an authenticator: the idp sends a random challenge
  plus options, the browser hands them to the key, the key signs, the idp checks the signature. There
  are two kinds: *registration* (the key creates a new credential, a "passkey") and *assertion* (the key
  proves it still holds that credential). The idp runs assertions in two places: on `/login/mfa`, the
  second-factor step after the password, and on `/login` itself ("Sign in with a passkey", no username
  and no password).
- **User presence (UP)** is the touch: someone is physically at the key. Every answer has it.
- **User verification (UV)** is the key checking *who* touches it: a PIN typed into the browser's
  dialog, a fingerprint, Face ID, Windows Hello. The key reports the outcome as the **UV flag** in the
  signed authenticator data of each answer. A key without a PIN and without a sensor can never set it.
- The options carry a **`userVerification`** request: `required` (the browser must obtain UV, so it
  asks for the PIN every time, or fails when the key has none), `preferred` (UV if the key can do it),
  `discouraged` (do not bother the user; touch is enough).
- **`amr`** ("authentication methods references", RFC 8176) is the list of methods a session was
  signed in with, copied into every token: `pwd` (password), `otp` (one-time code), `hwk` (proof of
  possession of a hardware key), `mfa` (more than one factor). **`acr`** is the session's level, which
  the idp derives from `amr`: `mfa` when `amr` contains `mfa`, `pwd` otherwise. A client that needs
  two factors sends `acr_values=mfa` on `/oauth2/authorize`, and the idp sends a `pwd` session through
  `/login` again.

Today the idp asks for `required` in all three ceremonies (`newWebAuthn`, `LoginPasskeyOptions`,
`PendingSignIn`), and `openspec/specs/authentication/spec.md` says so in "Passkeys" ("with user
verification required") and "Passkey sign-in" ("with user verification"). So a PIN-less key is
refused outright, and a key *with* a PIN makes the browser ask for that PIN at every second-factor
step, right after the user has typed their password. The owner dislikes that: for a second factor,
"something you have" is the whole point; the password already is "something you know".

## What Changes

- New setting **`IDP_PASSKEY_LEVEL`** = `none` | `second-factor` | `sign-in`, default `second-factor`,
  validated at start like every other `IDP_*` setting.
- The setting names the **level of a passkey answer without UV**. Levels: 0 = not usable,
  1 = second factor only (password, then key), 2 = signs in alone. An answer **with** UV counts one
  level higher: "a PIN moves the key up one level". There is no level above 2; `sign-in` plus UV
  is simply "level 2 or more", which reaches every ceremony.
- Each ceremony needs a level: registration and the second-factor step need 1, passwordless sign-in
  needs 2. An answer is accepted when its level reaches the ceremony's need; the options ask for no
  more UV than that requires.
- The idp makes that decision itself, on **every** answer, from the UV flag of that answer and the
  setting in force when the answer arrives, before it records the passkey's use or creates a session.
  It never relies on what it asked the browser for five minutes earlier.
- `/login` no longer offers "Sign in with a passkey" when no answer can reach level 2 (`none`).
- The session's methods stay truthful: a passkey used alone **without** UV is `hwk` and not
  `hwk mfa`, because one factor was shown. Its level is then `pwd`. A client that demands
  `acr_values=mfa` sends such a session back to `/login`; there the user must type the password and
  use the key as second factor (or use a key with a PIN). Signing in with the same PIN-less key alone
  again lands on `/login` again, with no message: see design.md Decision 4, which describes this
  honestly and why no notice is added.
- My profile → Security gets one muted line saying a security key without a PIN may be limited or
  refused depending on the server's settings, and the browser-failure message mentions the PIN.

The table the owner decided on, levels × "does the key answer with UV (PIN, biometrics)":

| `IDP_PASSKEY_LEVEL` | answer without UV (no PIN) | answer with UV (PIN) | registration asks | `/login/mfa` asks | `/login` passkey asks |
|---|---|---|---|---|---|
| `none` | 0: refused everywhere | 1: second factor | `required` | `required` | not offered |
| `second-factor` (default) | 1: second factor | 2: also signs in alone | `preferred` | `discouraged` | `required` |
| `sign-in` | 2: signs in alone | 2: signs in alone | `preferred` | `discouraged` | `preferred` |

The owner's key under the default: registration succeeds (UV `preferred`, the key answers without it,
level 1 reaches the need of 1). At `/login/mfa` the options say `discouraged`, the browser asks only
for a touch, the session's methods are `pwd hwk mfa`. On `/login` "Sign in with a passkey" asks for
`required`; his PIN-less key cannot answer, so he signs in with his password as before. A colleague's
MacBook passkey (Touch ID, always UV) under the same default signs in alone, `hwk mfa`.

Things an operator must know about the two non-default values (they go into `deployment/README.md`
next to the setting):

- **`none` can lock users out of the second-factor step.** Under the default, PIN-less keys can be
  registered and count as a second factor. Switch to `none` and `/login/mfa` asks `required`: alice,
  whose only second factor is a PIN-less key, cannot answer. She gets in with a recovery code or a TOTP
  code, or an administrator removes her second factors.
- **`sign-in` lets a stolen PIN-less key sign in alone.** The session is `acr` `pwd`, so clients that
  demand `mfa` still ask for more, but inside the idp such a session may, within the 15 minutes the
  "recent sign-in" rule allows, manage the user's second factors, and an administrator's may use the
  admin app.

Rejected:

- **Keep strict UV** (`required` everywhere, as specified today). Rejected by the owner: it refuses
  PIN-less keys and makes PIN keys prompt at every second-factor step, where the PIN adds nothing a
  password has not already proven.
- **Store a per-passkey "UV capable" flag** at registration and decide by it later. Rejected: UV is a
  property of each *answer*, not of the key: a key may gain a PIN later, a platform authenticator may
  skip biometrics when asked `discouraged`. The decision needs the flag of the answer at hand, which
  the signed authenticator data already carries; a stored copy would be stale and would need a column
  in all three dialects' migrations for nothing. Worse, with no attestation the registration's UV flag
  is the client's word (design.md Decision 3), so storing it would store an unverified claim.
- **A boolean "require UV" setting.** It cannot express the owner's middle ground (PIN-less keys as
  second factor, PIN keys also passwordless), which is the default.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `authentication`: "Passkeys" gains `IDP_PASSKEY_LEVEL`, the per-answer level rule (decided by the
  idp on every answer with the current setting) and the rule for which `userVerification` to request,
  instead of "user verification required"; "Passkey sign-in" accepts an answer by its level and is not
  offered where no answer can reach it; "Authentication methods" adds `hwk` for a passkey alone without
  user verification.
- `oidc`: "Token format"'s passkey scenario names the answer's user verification and gains the
  `["hwk"]` / `pwd` case; "Sign-in for authorization" gains a scenario for `acr_values=mfa` against such a
  session. The requirement texts do not change.

The setting is specified in "Passkeys" itself, as `IDP_BASE_URL` and `IDP_ADMIN_URL` are specified in
their own requirements: `platform`'s "Configuration from the environment" covers validation of every
setting generally and lists none, so it does not change. "Second-factor step" does not mention user
verification and does not change either. The profile app's wording is not specified, so `profile` does
not change.

## Impact

- `backend/internal/auth/passkeys.go`, `pending.go`, `service.go` (`Config.PasskeyLevel`), `model.go`
  (comment); the level decision in one small function with a table test.
- A test-only software authenticator in `backend/internal/auth` (standard library only) and tests of
  every level × UV × ceremony cell end to end.
- `backend/internal/config/config.go` (+ test), `backend/cmd/idp/main.go`.
- `backend/internal/web/pages.go`: no passkey button and no error log when the level offers none.
- `frontend/projects/profile/src/app/mfa.ts`: wording only.
- `docs/development.md`, `deployment/README.md`, `deployment/docker-compose.example.yml`.
- No migration, no new endpoint, no new API field, no new dependency. Existing passkeys keep working;
  under the default a PIN key no longer asks for its PIN at `/login/mfa`.
