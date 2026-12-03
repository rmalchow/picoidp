## Context

What exists on `main` after `foundation`, `directory`, `login`, `access-control` and `profile`:

- **Sign-in** lives in `backend/internal/auth/service.go`. `auth.Service.Login(ctx, login, password,
  client, prevCookie)` runs the throttle, looks the user up by username or email, verifies the peppered
  Argon2id hash and, on success, calls the private `completeLogin(ctx, user, verifiedHash, amr, client,
  prevCookie)`. That function creates a `sessions` row inside a transaction that first re-reads the stored
  password hash and refuses if it is no longer the one just verified (a password changed between check and
  session creation does not yield a session), and deletes the session the request carried (*session
  rotation*: a new cookie value at every sign-in, so a cookie planted before sign-in is worthless after it).
  `Login` passes `amr = "pwd"`; the `sessions.amr` column (`TEXT NOT NULL`, "space-separated") was created
  by `login` for exactly this change and has only ever held `pwd`.
- **Sessions** are the cookie `__Host-idp_session` (the `__Host-` prefix makes the browser refuse it unless
  it is Secure, host-only and `Path=/`), stored as the SHA-256 of the cookie value. `auth.Current` is a
  valid session with its user; `Session.AuthTime` is when the user last proved who they are.
- **The throttle** (`internal/auth/throttle.go`) counts attempts in memory per *account key* (a string such
  as `login:alice` or `user:<uuid>`) and per *address key* (the client IPv4 address, or the /64 of an IPv6
  one). After five counted failures the delay doubles from one second, capped at `accountCap` (1 minute)
  for account keys and `addressCap` (15 minutes) for address keys.
- **The pages** (`internal/web/web.go`, `pages.go`, `templates/*.html`) are `html/template` pages with no
  JavaScript. Every page gets one fixed Content-Security-Policy (CSP, the response header that tells the
  browser which sources a page may load scripts, styles and images from):
  `default-src 'none'; style-src 'self'; img-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'`
  — no `script-src` at all, so no script can run. Every non-GET page request passes
  `http.CrossOriginProtection` (it refuses a request the browser marks as coming from another site through
  `Sec-Fetch-Site` or `Origin`).
- **The self-service API** (`internal/web/me.go`) mounts explicit patterns (`GET /api/me`,
  `POST /api/me/password`, …) behind `handler.api`, which answers 401 without a session, sets `no-store`,
  and gives handlers a `me{cur}` with the caller's session. Errors are `{"error": code, "message": …,
  "field": …}` through `apiError`/`apiFail`; JSON bodies go through `decode` (415 for another content type,
  unknown fields refused).
- **The profile app** (`frontend/projects/profile`) has a Security tab (`security.ts`) with the password
  change and the session list, talking to `/api/me` through `MeApi` (`me-api.ts`). The app's CSP
  (`internal/spa.CSP`) allows scripts and connections only from the idp itself and images also from
  `data:` and `blob:` URLs.
- **Configuration** is `internal/config`: every `IDP_*` setting, validated at start; secrets such as
  `IDP_PASSWORD_PEPPER` are base64, never echoed in messages, and generated once by `development/dev` into
  the untracked `development/.env`.
- **Migrations** go up to `00005_avatars` in `backend/migrations/{sqlite,postgres,mysql}`, written to the
  conventions table in `backend/migrations/README.md` (UUID keys made in Go, UTC microsecond timestamps,
  `*_key` columns for case-insensitive or long unique values, consume-once by conditional `UPDATE`/`DELETE`
  checked through `RowsAffected`).

The shaping proposal (`docs/proposals/idp-core`, § 5) and its split (`changes.html`, change 6) give this
change: tables `totp_secrets`, `recovery_codes`, `passkeys`; `IDP_KEY_ENCRYPTION_KEY` for TOTP seeds,
reused by `oidc` for signing keys; TOTP with a replay guard; ten recovery codes, hashed, single use;
WebAuthn through `go-webauthn`, several named passkeys per user, a discoverable "Sign in with a passkey" on
`/login`; a passkey login counts as multi-factor; `amr`/`acr` on the session. The owner's later decisions
(2026-12-02) place the self-service parts (enrolment, removal) in the profile app's Security tab over
`/api/me/…`; only `/login/mfa` and the passkey sign-in on `/login` stay server-rendered.

Vocabulary used below, each with what it stands for here:

- **Factor.** One kind of proof: something the user knows (the password), has (a phone with the TOTP seed,
  a device holding a passkey) or is (a fingerprint). *Multi-factor* means at least two kinds.
- **Second factor.** In this repo: a confirmed TOTP secret or at least one passkey. A user "has a second
  factor" when either exists. Recovery codes are a fallback for a second factor, not one by themselves.
- **Ceremony.** WebAuthn's word for one exchange: the server issues a random **challenge**, the browser
  asks the authenticator to create a key pair (*registration ceremony*) or sign the challenge
  (*authentication ceremony*), and the server checks the answer against the challenge it issued.
- **Relying party (RP) and RP ID.** The website that passkeys belong to, here the idp. The RP ID is a host
  name; a passkey made for `www.idp.acmealias.org` is offered by the browser only on that host.
- **Discoverable credential** (also *resident key*). A passkey the authenticator can list by itself for an
  RP, so the browser can offer "alice@…" without the user typing a username first. A non-discoverable one
  is only usable when the server names it (after the username is known).
- **User verification (UV).** The authenticator's own check of the person (fingerprint, face, device PIN),
  reported in the signed answer as the `UV` flag. *User presence* (`UP`) is only "someone touched it".
- **Sealed token.** A short string the server encrypts and authenticates with its own key, gives to the
  browser and gets back later; the browser can neither read nor alter it. Used here instead of server-side
  storage for short-lived state (Decision 3, 4).
- **amr / acr.** OpenID Connect claims `oidc` will emit. `amr` (Authentication Methods References, values
  registered in RFC 8176) lists *how* the user signed in: `pwd`, `otp`, `hwk` (proof of a hardware-held
  key), `mfa`. `acr` (Authentication Context Class Reference) is one value naming the *level*; here `pwd`
  or `mfa`.

## Goals / Non-Goals

**Goals:**

- A user can add an authenticator app, passkeys and recovery codes in `/profile/security`, and from then on
  needs one of them after the password.
- A user with a passkey can sign in without a password, and that counts as multi-factor.
- Every session says how it was made (`amr`) and at which level (`acr`), for `oidc`.
- The server-rendered sign-in stays minimal: one embedded script of a few dozen lines, on two pages only,
  and everything still works without it except passkeys.
- No new server-side state beyond the three tables: challenges and the half-finished sign-in travel as
  sealed tokens.
- One key (`IDP_KEY_ENCRYPTION_KEY`) for every secret the idp must be able to read back, now and in `oidc`.

**Non-Goals:**

- **Enforcing MFA** for a user, a group or a folder ("everyone in `admins` must have a second factor"). The
  only demand for a second factor will be a client's `acr_values=mfa` in `oidc`. A policy can come later as
  its own change.
- **An administrator removing a user's factors** (`DELETE /api/users/{id}/mfa`, needs `credentials`):
  `admin-api`, on top of this change's removal functions. Until then a user who lost every factor and every
  recovery code is helped by an operator in the database (Risks).
- **Emails about factor changes** ("a passkey was added to your account"). Useful, but a mail template and
  sending path per event; left for later.
- **Passkey autofill** (*conditional mediation*: passkeys offered in the username field's autocomplete).
  A button is enough and behaves the same in every browser.
- **Attestation** (the authenticator proving its make and model with a vendor certificate) and an
  allow-list of authenticator models.
- **Rotation of `IDP_KEY_ENCRYPTION_KEY`.** The stored format names the key (Decision 2) so that a
  `…_PREVIOUS` setting can be added later without a migration; the setting itself is not added now.
- **Auditing sign-ins.** Sign-ins are not audited today (`login` decided so); using a recovery code is a
  sign-in and is not audited either. Factor *changes* are (Decision 12).

## Decisions

### 1. Where the code lives

```
backend/internal/kek/          the key encryption key: subkeys, AES-256-GCM, sealed tokens (Decision 2)
backend/internal/auth/
  service.go                   Login now returns a session or a pending sign-in (Decision 3)
  pending.go                   the pending sign-in cookie, SecondFactor, the amr/acr rules (Decision 5)
  totp.go                      seed, codes, replay guard, enrolment (Decision 6)
  recovery.go                  issue, use, count (Decision 7)
  passkeys.go                  go-webauthn setup, register, rename, remove, assert (Decision 8)
  throttle.go                  the 15-minute cap for second-factor keys (Decision 10)
backend/internal/web/
  mfa.go                       GET|POST /login/mfa, POST /login/passkey (Decision 9)
  me_mfa.go                    /api/me/mfa/… (Decision 11)
  templates/mfa.html           the second-factor page; login.html gains the passkey form
  static/passkey.js            the one script of the pages
backend/migrations/*/00006_mfa.sql
frontend/projects/profile/src/app/
  mfa.ts                       the Security tab's "Two-step sign-in" section (Decision 13)
  webauthn.ts                  navigator.credentials.create around the JSON helpers
```

Second factors stay in package `auth`: completing a sign-in needs `completeLogin` and the password-hash
re-check, which are `auth`'s, and `auth` already owns every credential table but the user row.
*Rejected:* a package `mfa` beside `auth`. It would need `completeLogin` exported, and the "has a second
factor?" question would be asked across a package boundary on every sign-in, for no gain in separation:
nothing else uses second factors.

### 2. The key encryption key

`IDP_KEY_ENCRYPTION_KEY` is required: base64 (standard or URL alphabet, padded or not, as the pepper)
decoding to **exactly 32 bytes**, generated with `openssl rand -base64 32`. Exactly, not "at least": it is
an AES-256 key's worth of randomness and nothing else, and a longer value would suggest a strength it does
not add. It is never logged or echoed in a validation message.

Package `internal/kek` turns it into one value, `*kek.Keyring`, built in `cmd/idp` and passed to `auth`
(and to `oidc` later). It never uses the configured key directly; it derives one **subkey per purpose**
with HKDF-SHA256 (RFC 5869, in the standard library since Go 1.24 as `crypto/hkdf`; a *key derivation
function* that turns one secret into several independent ones, so that, for example, the key that seals
cookies cannot decrypt TOTP seeds):

| Purpose (HKDF info) | Used for | By |
|---|---|---|
| `idp/totp-seed` | AES-256-GCM encryption of `totp_secrets.secret` | this change |
| `idp/recovery-code` | HMAC-SHA256 key for `recovery_codes.code_hash` | this change |
| `idp/sealed` | AES-256-GCM of sealed tokens (pending sign-in, ceremony state) | this change |
| `idp/signing-key` | AES-256-GCM of the RSA signing keys | `oidc` |

**AES-256-GCM** is authenticated encryption: decrypting fails if a single bit of the ciphertext was
changed. Its *additional authenticated data* (AAD) is a label that is not encrypted but must match on
decryption; it binds a ciphertext to its place. A TOTP seed is encrypted with AAD `totp:<user-id>`, so a
database writer who copies Bob's `secret` into Alice's row gets a decryption error, not Bob's codes for
Alice.

**Stored format**: `<kid>.<base64url(nonce ‖ ciphertext)>`, e.g.
`3f9a01c2.qL0u…`. The *kid* (key id) is the first 4 bytes, in hex, of HMAC-SHA256(key, `"kid"`): it
names the key without revealing it, the way `login`'s pepper id names the pepper. Decrypting a value with an
unknown kid fails with `encrypted under key 3f9a01c2, which is not configured`. With this in place a later
`IDP_KEY_ENCRYPTION_KEY_PREVIOUS` (decrypt with either, re-encrypt with the current one) needs no migration.
*Rejected now:* adding `…_PREVIOUS` in this change. Nothing has ever been encrypted, so nothing could need
it yet; it would be an unused setting.

**Sealed tokens** (`Keyring.Seal(purpose string, v any, ttl) string` / `Open(purpose, token, &v) error`):
JSON of `v` plus an expiry, AES-256-GCM under the `idp/sealed` subkey with the purpose as AAD, as
base64url. A token for one purpose (`mfa-pending`) cannot be opened as another (`passkey-register`).

What happens if the key is lost: TOTP seeds cannot be decrypted and recovery-code hashes cannot be
recomputed, so those factors stop working; passkeys (public keys, not encrypted) and passwords keep
working. `deployment/README.md` says to back it up with the database, like the pepper.

*Rejected:*
- **Reusing `IDP_PASSWORD_PEPPER`.** The pepper has its own rotation story (`…_PREVIOUS`, rehash on
  sign-in); tying seed encryption to it would force decrypt-and-re-encrypt on every pepper rotation, and
  the shaping proposal already names a separate key that `oidc` shares.
- **A key per purpose in configuration** (`IDP_TOTP_KEY`, `IDP_SIGNING_KEY_KEY`, …). More secrets to
  generate and back up, no more security than HKDF subkeys of one.
- **An external KMS or the OS keyring.** A dependency and a deployment requirement for a compact
  single-binary idp.

### 3. The two-step sign-in and the pending sign-in cookie

```
POST /login (password ok)
   │ user has no second factor ──────────────────────────────▶ session (amr "pwd"), 303 → return
   │ user has a second factor
   ▼
Set-Cookie: __Host-idp_mfa=<sealed {user, hash fp, return, exp +5 min}>
303 → /login/mfa
   │
GET /login/mfa   shows: TOTP code │ "Use a passkey" │ "Use a recovery code"   (only those the user has)
   │
POST /login/mfa  method=totp|recovery|passkey, code / state+credential
   │ wrong: 401, same page, pending stays until it expires
   ▼ right
session (amr "pwd otp mfa" / "pwd hwk mfa"), pending cookie cleared, previous session ended, 303 → return
```

`auth.Login` now returns `(Outcome, error)` with `Outcome{Cookie, Pending string}`: exactly one is set.
`Pending` is a sealed token (purpose `mfa-pending`, 5 minutes) holding:

```json
{"user": "0193…", "fp": "b5e1…", "return": "/oauth2/authorize?client_id=wiki", "exp": "2026-12-02T18:09:00Z"}
```

`fp` is the SHA-256 of the password hash that was just verified. `auth.SecondFactor(ctx, pending, method,
input, client, prevCookie)` opens it and passes `fp` on to `completeLogin`, which already re-reads the
stored hash in its transaction; it now compares fingerprints, so a password reset during the five minutes
voids the pending sign-in exactly as it voids a sign-in in flight today. It also refuses an inactive user.

**The fingerprint is optional, and who passes what.** `completeLogin(ctx, user, fp *[32]byte, amr, client,
prevCookie)` checks the stored hash only when `fp` is not nil:

| Caller | `fp` | Why |
|---|---|---|
| `Login` (password, no second factor) | SHA-256 of the hash just verified | as today: a password changed in flight yields no session |
| `SecondFactor` (password + TOTP, recovery code or passkey) | the `fp` from the pending token | a reset during the five minutes voids the pending sign-in |
| `PasskeyLogin` (passkey alone, `hwk mfa`) | `nil`: no check | no password was verified, so there is nothing to compare; the user may have no password at all ("no password set"). A password change does not touch a passkey, so it has no reason to void a passkey sign-in |

*Rejected:* passing `""` (or the fingerprint of an empty hash) for the passkey path, which would refuse every
user who has a password; and reading the hash before the transaction to pass it in, which adds a read and a
race for a check that protects nothing on this path.

**The return target in the token.** It is the value `safeReturn` (`internal/web/returnto.go`) accepted on
`POST /login`, and it is passed through `safeReturn` again when the token is opened, so a token can never
redirect anywhere `safeReturn` would refuse even if the sealing were somehow bypassed. `safeReturn` gains a
length bound: a target longer than **2048 bytes** becomes `/profile/`. The reason is the cookie size: the
token is JSON (≈ 150 bytes besides the target), plus 28 bytes of GCM nonce and tag, then base64url (× 4/3);
a 2048-byte target makes a cookie of about 3 KB, safely under the ~4 KB browsers keep per cookie. Without
a bound a long target (once `oidc` lands, an `/oauth2/authorize?…` with a long `redirect_uri`, `state` and
`nonce`) would make the browser silently drop the cookie, and `GET /login/mfa` would send the user back to
`/login` again and again with no error. *Rejected:* refusing the sign-in with an error when the sealed
cookie would exceed the limit: a message the user cannot act on, for a case no legitimate client reaches at
2048 bytes. `oidc` may revisit the bound if its authorize requests need more.

The cookie is `__Host-idp_mfa` (Secure, HttpOnly, SameSite=Lax, `Path=/`, `Max-Age=300`). It is the only
place the half-finished sign-in exists: nothing is written to the database until the second factor is
right. A wrong code leaves the cookie as it is; the throttle (Decision 10), not the cookie, limits guesses.
`GET /login/mfa` without a valid pending cookie redirects to `/login` (the return target is in the expired
token and is lost; the user starts over).

*Rejected:*
- **A half-session**: a `sessions` row with `amr = ""` or a `pending` flag. Every place that accepts a
  session would have to remember to refuse it; one forgotten check (the profile app's gate, later
  `/oauth2/authorize`) is a second-factor bypass. A sealed cookie cannot be mistaken for a session.
- **An in-memory map of pending sign-ins.** With PostgreSQL or MariaDB the idp may run as several replicas
  behind a load balancer; the second step may land on another replica than the first.
- **The pending state in a hidden form field** instead of a cookie. It would work, but it makes
  `GET /login/mfa` (a reload, the back button) impossible and puts the state in the page's HTML.
- **A table `mfa_challenges`.** Server state, a purge job and a migration for five minutes of data that a
  sealed token carries.

### 4. Ceremony state: challenges without a table

Every WebAuthn ceremony needs the server to remember the challenge it issued until the answer comes back.
`go-webauthn`'s `Begin…` functions return it as a `webauthn.SessionData` struct (challenge, expected user,
allowed credential ids, user-verification requirement). This change seals that struct into a token
(purposes `passkey-login`, `passkey-mfa`, `passkey-register`) and hands it out with the options; the
answer must carry it back. The same is done for a TOTP secret during set-up (`totp-enrol`, Decision 6).

| Ceremony | Token travels in | Bound to |
|---|---|---|
| passkey sign-in on `/login` | hidden field `state` of the passkey form | nothing (no user is known yet) |
| passkey on `/login/mfa` | hidden field `state` | the pending sign-in's user |
| passkey registration | `state` in the JSON of `POST …/options`, sent back in `POST /api/me/mfa/passkeys` | the caller's session id |
| TOTP set-up | `state` in the JSON of `POST /api/me/mfa/totp`, sent back to `…/totp/confirm` | the caller's session id |

All expire after five minutes. *Bound to the session id* means a token issued to one session is refused
from another, even of the same user.

**What a sealed challenge does not stop**, and why that is accepted: a stored challenge would be deleted on
first use, so an intercepted answer could never be replayed. A sealed one could be replayed within its five
minutes by someone who has both the token and the authenticator's signed answer, i.e. who reads the
browser's traffic to the idp inside TLS. That person can already take the session cookie that the very
same response sets, so single-use challenges would protect nothing they could not take anyway. The
signature counter (Decision 8) still catches cloned hardware keys.

### 5. How a session records its sign-in: amr and acr

| How the user signed in | `sessions.amr` | acr |
|---|---|---|
| password, no second factor configured | `pwd` | `pwd` |
| password + TOTP code | `pwd otp mfa` | `mfa` |
| password + recovery code | `pwd otp mfa` | `mfa` |
| password + passkey at `/login/mfa` | `pwd hwk mfa` | `mfa` |
| passkey alone ("Sign in with a passkey") | `hwk mfa` | `mfa` |

- `otp` (RFC 8176: "one-time password") for recovery codes too: they are literally one-time passwords.
  *Rejected:* a custom value such as `rec`: `amr` values are a registry, and relying parties only
  understand registered ones.
- `hwk` ("proof-of-possession of a hardware-secured key") for every passkey, synced (iCloud Keychain,
  Google Password Manager) or device-bound (YubiKey) alike: the idp cannot tell them apart without
  attestation, and the reference idp (`mcg-automation-idp`) does the same.
- A passkey alone is `mfa` because user verification is required (Decision 8): the device (have) plus the
  fingerprint or PIN that unlocked it (are / know). *Rejected:* adding `user`, `pin` or `fpt`: the signed
  answer only says "verified", not how.

`acr` is not stored: `auth.Session.ACR()` returns `mfa` when `amr` contains `mfa`, else `pwd`. A second
column could disagree with the first; a function cannot. The session table is unchanged.

### 6. TOTP

Parameters: a **160-bit random seed** (the size RFC 4226 recommends for HMAC-SHA1), **HMAC-SHA1, 6 digits,
30-second steps**: what every authenticator app implements and what an `otpauth://` URI without extra
parameters means. The code for step `T = floor(unix_time / 30)` is RFC 4226's HOTP of `T`: about 25 lines
on `crypto/hmac`, tested against RFC 6238's published vectors.

**Accepting a code**: steps `T-1`, `T` and `T+1` are tried (a phone clock 30 seconds off still works), each
compared in constant time, and only steps **later than `last_step`**, the last step accepted for that user.
On a match one statement records it:

```sql
UPDATE totp_secrets SET last_step = ? WHERE user_id = ? AND last_step < ?   -- RowsAffected must be 1
```

That is the *replay guard*: a code seen over a shoulder, or entered twice by two concurrent requests, is
accepted at most once, on all three databases (the repo's consume-once pattern). Without it a code would be
valid for its full 90-second window.

**Set-up** (in the profile app, Decision 11):

1. `POST /api/me/mfa/totp` makes a seed and answers
   ```json
   {"secret": "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP",
    "uri": "otpauth://totp/www.idp.acmealias.org:alice?secret=JBSW…&issuer=www.idp.acmealias.org",
    "qr": "data:image/png;base64,iVBORw0…",
    "state": "<sealed {seed, session, exp}>"}
   ```
   Nothing is stored yet. The issuer and label prefix are the **host name of `IDP_PUBLIC_URL` without
   port** (Go's `url.URL.Hostname()`, not `.Host`, which keeps a port), so the app lists
   "www.idp.acmealias.org (alice)"; there is no product-name setting and this is not worth one. A port
   would break the label: in `otpauth://totp/idp.example.com:8443:alice` the colon that separates issuer
   from account appears twice, and apps split it wrongly.
2. The user scans the QR code (or types the secret) and enters the first code; `POST
   /api/me/mfa/totp/confirm {"state", "code"}` checks the code against the sealed seed and only then writes
   the row, encrypted (Decision 2), with `last_step` set to the step just used, so the confirming code
   cannot be replayed at sign-in.

The QR image is made on the server with **`rsc.io/qr`** (Russ Cox's encoder: one module, no dependencies,
PNG output) and sent as a `data:` URL, which the profile app's CSP already allows for images.
*Rejected:*
- `github.com/pquerna/otp`: a library for 25 lines of HMAC, with a QR dependency of its own.
- A QR library in the Angular app: a new frontend dependency, and the secret would still have to reach the
  app (as it does for manual entry), so nothing is gained.
- SHA-256 or 8 digits: several popular apps silently ignore those parameters and show wrong codes.

### 7. Recovery codes

- **Format**: 10 characters of RFC 4648 base32 in lower case (letters `a`–`z` and digits `2`–`7`, so no
  `0`, `1` or `8` to mistake for `o`, `l` or `b`): 50 random bits, shown as two groups, `k3m7p-x2r6q`. On
  entry, case, spaces and hyphens are ignored. *Rejected:* longer codes; 50 bits is far beyond online
  guessing under the throttle (Decision 10), and offline guessing is prevented by the key below.
- **Storage**: one row per code, `code_hash` = hex HMAC-SHA256 under the `idp/recovery-code` subkey of the
  normalised code. A plain SHA-256 of 50 bits could be reversed offline from a stolen database within days
  on a GPU; with the key outside the database it cannot be tried at all. Argon2id per code was considered
  and *rejected*: ten slow hashes per issue and up to ten per attempt, for a secret that is already
  random and keyed.
- **Use**: `DELETE FROM recovery_codes WHERE user_id = ? AND code_hash = ?` with `RowsAffected == 1`: a
  used code is gone (consume-once), and "codes left" is a `COUNT`.
- **Issue**: a set of ten is issued **when a user adds a second factor while having none** (TOTP confirmed
  or first passkey registered), returned once in that response, and **replaced as a whole** by `POST
  /api/me/mfa/recovery-codes`. The shaping proposal issues them with TOTP; issuing them with the first
  passkey too is a refinement, since a user with only passkeys loses them just as easily.
- **Removal**: when the user's last second factor (TOTP and every passkey) is removed, the codes are
  deleted in the same transaction. A user without a second factor is never asked for one, so leftover codes
  would only be confusing, and the next first factor issues a fresh set.

### 8. Passkeys

`go-webauthn` (`github.com/go-webauthn/webauthn`, v0.18) does the protocol: parsing the CBOR-encoded
authenticator data, COSE public keys in every algorithm browsers use, the signature, challenge, origin, RP
ID hash and flag checks. *Rejected:* writing that ourselves. It is several hundred lines of
security-critical parsing, exactly what the shaping proposal chose a library for. Its transitive
dependencies (`fxamacker/cbor`, `go-tpm` for TPM attestation, `golang-jwt` for the metadata service) are the
price; the TPM and metadata code is never called because attestation is not requested.

Configuration (fixed, built from `IDP_PUBLIC_URL` at start):

| Setting | Value | Why |
|---|---|---|
| RP ID | host name of `IDP_PUBLIC_URL` without port (`url.URL.Hostname()`), `www.idp.acmealias.org` | passkeys belong to the base host, where `/login` is. An RP ID is a bare domain; with a port (`u.Host` of `https://idp.example.com:8443`) browsers and `go-webauthn` refuse every ceremony. *Rejected:* the parent `idp.acmealias.org`, which would let every sibling host (`admin.`, `mail.`) ask for them |
| RP origins | `IDP_PUBLIC_URL` exactly, port included | the browser reports the page's origin, which keeps the port (`https://idp.example.com:8443`); any other is refused |
| RP display name | the RP ID | shown by some authenticators; no product-name setting |
| resident key | `required` | every passkey can be used for "Sign in with a passkey". *Rejected:* `preferred`, which would make some passkeys usable only at `/login/mfa` and need a column to tell them apart |
| user verification | `required`, at registration and at every assertion | this is what makes a passkey alone multi-factor (Decision 5). Security keys without a PIN set must get one |
| attestation | `none` | Non-goals |
| user handle | the user's UUID, 16 bytes | WebAuthn's `user.id` must not be personal data; the UUID is stable across username changes |
| exclude credentials | the user's existing passkeys | the same authenticator cannot be registered twice |

Stored per passkey (table `passkeys`, Decision 14): the credential id (base64url) and its SHA-256 as the
unique `credential_key` (credential ids reach 1023 bytes, too long for a unique index on MariaDB), the
COSE public key, the **signature counter**, the transports (`usb`, `internal`, `hybrid`; hints for the
browser), the **backup flags** (`BE`, may be synced; `BS`, is synced), a name, `created_at`,
`last_used_at`. Never a private key; the idp never sees one.

- **Signature counter.** Some authenticators count their signatures; a counter that does not go up
  means the key was cloned. `go-webauthn` flags that (`CloneWarning`) and the idp refuses the assertion.
  Synced passkeys always report 0, which the check allows.
- **Backup flags.** `go-webauthn` refuses an assertion whose `BE` flag differs from the stored one (a
  credential cannot change from device-bound to syncable); `BS` is updated on every use.
- **Limits**: at most 20 passkeys per user (a session cannot fill the table); a name of 1–64 characters
  without control characters, chosen by the user ("MacBook", "YubiKey 5C"); names need not be unique.

**Discoverable sign-in on `/login`**: `BeginDiscoverableLogin` makes a challenge with no allowed
credentials; the browser lists every passkey the user has for the RP ID; the answer carries the
credential id and the *user handle* (the UUID). `ValidatePasskeyLogin` calls our handler with the handle,
which loads the user and their passkeys; the user must be active. Unknown credential, wrong user, inactive
user, bad signature: all one answer, "This passkey could not be used to sign in." A valid answer calls
`completeLogin` with no password fingerprint (Decision 3) and amr `hwk mfa`, and redirects to the return
target the form carried (Decision 9).

### 9. The pages: `/login`, `/login/mfa`, `/login/passkey` and the script

```
/login                                            /login/mfa
┌────────────────────────────────┐                ┌────────────────────────────────┐
│ Sign in                        │                │ Confirm it's you               │
│ Username or email [_________]  │                │ Code from your authenticator   │
│ Password          [_________]  │                │ [______]  (Verify)             │
│ (Sign in)                      │                │ ── or ──                       │
│ ── or ──                       │                │ (Use a passkey)                │
│ (Sign in with a passkey)       │◀ hidden w/o JS │ Use a recovery code ▸          │
│ Forgot your password?          │                │ Cancel                         │
└────────────────────────────────┘                └────────────────────────────────┘
```

- The passkey forms are ordinary `<form method="post">` elements carrying `hidden` and a
  `data-passkey` attribute with the ceremony's request options as JSON (escaped by `html/template`), a
  hidden `state` (Decision 4) and an empty hidden `credential`. `/login`'s posts to `/login/passkey`,
  `/login/mfa`'s to `/login/mfa` with `method=passkey`. `/login`'s passkey form also carries a hidden
  `return`, the same value the password form carries; `POST /login/passkey` passes it through `safeReturn`
  and redirects there. Without it a passkey-only user sent to `/login?return=/profile/security` by the
  sign-in-again button (Decision 11), and later every `/oauth2/authorize` round trip, would land on
  `/profile/`. `/login/mfa`'s form needs none: its return target is in the pending cookie.
- `/static/passkey.js` (embedded, about 30 lines) finds those forms; if the browser has
  `PublicKeyCredential.parseRequestOptionsFromJSON` it removes `hidden`, and on click runs
  `navigator.credentials.get({publicKey: PublicKeyCredential.parseRequestOptionsFromJSON(opts)})`, writes
  `JSON.stringify(credential.toJSON())` into `credential` and submits. A cancelled prompt shows a line of
  text and leaves the page as it is. The JSON helpers (`parse…FromJSON`, `toJSON`) are in every current
  browser since 2025 and spare the base64url ↔ `ArrayBuffer` code; a browser without them simply does not
  see the button. *Rejected:* a fallback with hand-written conversions, for browsers more than a year out
  of date.
- **CSP per template, options per render**: the pages rendered from `login.html` and `mfa.html` get the
  existing policy plus `script-src 'self'`; every other template keeps no `script-src`. The choice is made
  where a template is rendered, not by route and method, because those two templates are also the answer to
  failures: `POST /login` (401 wrong password, 429), `POST /login/passkey` (401) and `POST /login/mfa`
  (401, 429) render them again. For the same reason every render of those templates builds **fresh passkey
  options and a fresh sealed state**: after a wrong password the passkey button still works, and a `/login`
  tab left open past the state's five minutes gets a new challenge on its next failed attempt or reload.
  (A tab left open and used only for the passkey after five minutes still gets "could not be used"; a
  reload fixes it. *Rejected:* fetching options on click, for the reason below.) The options are data in an attribute, not an inline script, so no
  `'unsafe-inline'` or nonce is needed. *Rejected:* a JSON endpoint the script fetches the options from:
  one more endpoint, and `connect-src` on the pages, for data the page can carry.
- `/login/mfa` shows only what the user has: the TOTP form if a secret is set, the passkey form if any
  passkey exists, the recovery-code form (collapsed behind `<details>`, no script needed) if codes remain.
  Input `autocomplete="one-time-code" inputmode="numeric"` for TOTP. Every wrong answer: 401, "That code
  or passkey was not accepted."
- `Cancel` links to `/login`; the pending cookie simply expires.

### 10. Throttling second factors

A password has far more possibilities than a six-digit code: 1,000,000 codes, of which three steps are
accepted at any moment. With `login`'s account cap of one minute an attacker who knows the password gets
~1,440 guesses a day, a 0.4 % daily chance. So:

- **TOTP and recovery codes** at `/login/mfa` are counted on the account key `mfa:<user-id>` and the address
  key. Keys starting with `mfa:` differ from other account keys in two ways, both looked up through one
  helper, `limitsFor(key) (cap, forget time.Duration)`, used by `Attempt` **and** by `sweep`:
  - the delay is **capped at 15 minutes**, like addresses, instead of one minute;
  - the count is **forgotten only on a success, or 24 hours after its last counted attempt**, not 15
    minutes after the delay ran out.

  The second point is what makes the cap mean anything. With the normal forget rule an attacker who knows
  the password guesses 5 codes free plus 10 more over the doubling delays (1 + 2 + … + 512 s ≈ 17 minutes),
  stops, and 15 minutes after the last delay the count is gone: five free guesses again, roughly every 30
  minutes, ~450 guesses a day (about 0.14 % a day at 3 accepted codes in 10⁶, around 40 % within a year).
  Today's `sweep` would be worse still, because it computes every account key's delay with the one-minute
  cap and would drop an `mfa:` count 16 minutes after its last attempt. Under the 24-hour rule the count
  only grows while the attacker keeps going: 15 guesses in the first 17 minutes, then one per 15 minutes,
  **about 110 guesses a day, a 0.033 % daily chance (about 11 % over a year of continuous trying)**, and
  pausing does not help, since a day's pause buys only the 15 cheap guesses back. The pending cookie also
  forces the attacker through the password (and its own throttle) every five minutes, though a correct
  password clears `login:` and costs them nothing; that is why a correct *password* does not clear
  `mfa:<user-id>`. Only a correct factor does.
- **Passkey answers** (`/login/passkey`, passkey at `/login/mfa`) are counted on the address key only: they
  cannot be guessed, but a flood of garbage still costs parsing.
- The trade-off: someone who knows the password can delay the real user's second step by up to 15 minutes
  at a time, for as long as they keep guessing. Accounts are still never locked, and the passkey sign-in on
  `/login` is not affected by `mfa:` counts.
- *Rejected:* no free attempts for `mfa:` keys after the first round (a separate "rounds" field per
  counter). The 24-hour horizon gives the same rate with the counter as it is.
- **Per replica.** The counts are in memory, so with N replicas behind a load balancer that spreads
  requests, the rate above is up to N times higher. Decision 3 rejects in-memory state for the pending
  sign-in because there a miss *breaks* the flow; here a miss only weakens a rate limit, and `login`
  already accepted that for passwords. Recorded in Risks; a shared throttle is not part of this change.
- **Passkey answers** (`/login/passkey`, passkey at `/login/mfa`) are counted on the address key only: they
  cannot be guessed, but a flood of garbage still costs parsing.
- The trade-off: someone who knows the password can delay the real user's second step by up to 15 minutes.
  Accounts are still never locked, and the passkey sign-in on `/login` is not affected by `mfa:` counts.

### 11. The self-service API: `/api/me/mfa/…`

All behind the existing `handler.api` (session cookie, 401, `no-store`, cross-origin refusal), JSON bodies
through `decode`:

| Method and path | Body | Answer |
|---|---|---|
| `GET /api/me/mfa` | – | `{"totp": {"created_at"} \| null, "passkeys": [{"id","name","created_at","last_used_at"}], "recovery_codes": 7}` |
| `POST /api/me/mfa/totp` ᴿ | – | `{"secret","uri","qr","state"}`; 409 `totp_exists` |
| `POST /api/me/mfa/totp/confirm` ᴿ | `{"state","code"}` | `{"recovery_codes": [...]}` (empty when the user already had codes); 400 `wrong_code`, 400 `invalid_state`, 409 `totp_exists` |
| `DELETE /api/me/mfa/totp` ᴿ | – | 204 |
| `POST /api/me/mfa/passkeys/options` ᴿ | – | `{"options": {"publicKey": {…}}, "state"}`; 409 `too_many` |
| `POST /api/me/mfa/passkeys` ᴿ | `{"name","state","credential"}` | 201 `{"passkey": {…}, "recovery_codes": [...]}`; 400 `passkey_failed`, 400 `invalid_state`, 422 `invalid` (`name`), 409 `too_many` |
| `PATCH /api/me/mfa/passkeys/{id}` | `{"name"}` | 200 the passkey; 404 for an id that is not the caller's |
| `DELETE /api/me/mfa/passkeys/{id}` ᴿ | – | 204, also for a foreign or unknown id (as `DELETE /api/me/sessions/{id}`) |
| `POST /api/me/mfa/recovery-codes` ᴿ | – | `{"recovery_codes": [...]}`; 409 `no_second_factor` |

ᴿ = needs a **recent sign-in**: the session's `auth_time` within the last 15 minutes, else
`403 {"error": "reauth_required"}`. A stolen session cookie (a shared computer left signed in) must not be
enough to add the thief's passkey, which would outlive the session, or to remove the victim's TOTP. The
app answers `reauth_required` with "For your security, sign in again to change this." and a button to
`/login?return=/profile/security`; signing in again (with the second factor, if any) makes a new session
with a fresh `auth_time`. Renaming is harmless and exempt.

**A first second factor ends the user's other sessions.** The recent-sign-in check looks at time only.
Without more, this would work: an attacker who phished alice's password signs in at 10:00 (a `pwd` session,
she has no factor yet). At 10:05 alice sets up TOTP. The attacker's session is still recent until 10:15, so
they remove her TOTP, or register their own passkey, or issue new recovery codes and read them. So adding a
second factor while the user has none (TOTP confirm, first passkey registration) deletes every other session
of that user in the same transaction, as `ChangePassword` does; the session that added the factor stays.
After that, a new session needs the second factor. *Rejected:* requiring a session of level `mfa` for every
ᴿ action once the user has a factor. It closes the same hole, but the user who has just set up TOTP in a
`pwd` session would have to sign in again before adding a passkey or a new set of codes in the same
sitting, and the attacker's `pwd` session would survive to do everything else a session can.
*Rejected:* asking for the current password in each request, as the password change does. A user signing
in with a passkey alone may not remember a password, and a passkey or TOTP prompt inside the API would be a
second, different re-authentication flow beside `/login`. A constant, not a setting: nobody will tune it.

### 12. Audit

Factor changes write to `audit_events` through `directory.Service.Record`, in the same transaction, the
user as actor and target, as the password change does:

| Action | Detail |
|---|---|
| `user.mfa.totp.add` / `user.mfa.totp.remove` | – |
| `user.mfa.passkey.add` / `.rename` / `.remove` | `{"passkey": "<id>", "name": "MacBook"}` |
| `user.mfa.recovery.issue` | `{"count": 10}` |

Never a seed, code, hash, credential id or public key.

### 13. The Security tab

```
Security
 Password                         [Change password]
 Two-step sign-in
   Authenticator app   Not set up                          [Set up]
   Passkeys            MacBook · added 2 Dec · used today  [Rename] [Remove]
                       [Add a passkey]
   Recovery codes      7 of 10 left                        [Generate new codes]
 Sessions
   …
```

- **Set up** opens a panel with the QR image, the secret in groups of four for typing, and a code field;
  on success the recovery codes are shown (if issued) in a box with **Copy** and **Download** (a
  `idp-recovery-codes.txt` made from a `Blob`) and "I have saved them", after which they are gone from the
  page for good.
- **Add a passkey** asks for a name (prefilled "Passkey"), then calls `webauthn.ts`:
  `PublicKeyCredential.parseCreationOptionsFromJSON(options.publicKey)` → `navigator.credentials.create`
  → `credential.toJSON()` → `POST /api/me/mfa/passkeys`. Without the JSON helpers the button is disabled
  with "This browser cannot create passkeys."
- **Remove** asks for confirmation; removing the last factor says that the recovery codes go too.
- `reauth_required` shows the sign-in-again message (Decision 11) in the section that was used.

### 14. Storage

```sql
-- sqlite/00006_mfa.sql (postgres: UUID, TIMESTAMPTZ, BYTEA, BOOLEAN; mysql: CHAR(36), DATETIME(6),
-- BLOB, VARCHAR(n), InnoDB utf8mb4_nopad_bin, explicit FOREIGN KEY clauses)
CREATE TABLE totp_secrets (
  user_id     TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
  secret      TEXT     NOT NULL,      -- kek format: <kid>.<base64url(nonce‖AES-GCM(seed))>, AAD totp:<user-id>
  last_step   BIGINT   NOT NULL,      -- highest accepted 30-second step: the replay guard
  created_at  DATETIME NOT NULL
);

CREATE TABLE recovery_codes (
  id          TEXT PRIMARY KEY,
  user_id     TEXT     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  code_hash   TEXT     NOT NULL,      -- hex HMAC-SHA256 under the idp/recovery-code subkey
  created_at  DATETIME NOT NULL
);
CREATE INDEX recovery_codes_user ON recovery_codes (user_id);

CREATE TABLE passkeys (
  id               TEXT PRIMARY KEY,
  user_id          TEXT     NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  name             TEXT     NOT NULL,
  credential_id    TEXT     NOT NULL,          -- base64url, up to 1023 bytes raw
  credential_key   TEXT     NOT NULL UNIQUE,   -- hex SHA-256 of the raw id (MariaDB index length)
  public_key       BLOB     NOT NULL,          -- COSE key
  sign_count       BIGINT   NOT NULL,
  transports       TEXT     NOT NULL,          -- comma-separated, may be empty
  backup_eligible  INTEGER  NOT NULL,
  backup_state     INTEGER  NOT NULL,
  created_at       DATETIME NOT NULL,
  last_used_at     DATETIME                    -- NULL: never used to sign in
);
CREATE INDEX passkeys_user ON passkeys (user_id);
```

**Concurrent factor changes.** Several steps read, then write: "does the user have another factor?" before
deleting the codes with the last one, "is this the first factor?" before issuing codes, "fewer than 20
passkeys?" before inserting. On PostgreSQL (READ COMMITTED) and MariaDB (REPEATABLE READ) two requests can
both read before either writes. Two tabs removing the TOTP and the last passkey at once would each see the
other factor and leave codes with no factor; a first TOTP confirm and a first passkey registration at once
would each issue a set, voiding the codes one of the responses showed. So every factor-changing
transaction (add, remove, issue codes) first locks the user's row: `SELECT … FROM users WHERE id = ? FOR
UPDATE` through GORM's `clause.Locking{Strength: "UPDATE"}`. Changes of one user then run one after the
other; other users are not affected. SQLite has no `FOR UPDATE` (GORM omits it) and serialises writers
anyway. A unique violation that still occurs (a `totp_secrets` primary key, a `credential_key` registered
meanwhile) is answered as the rule it breaks: 409 `totp_exists`, 400 `passkey_failed`, not a 500.
*Rejected:* `SERIALIZABLE` transactions: retries on all three dialects for a rare race the row lock
removes.

`ON DELETE CASCADE` removes everything with the user, as `sessions` and `avatars` do. The "has a second
factor?" question at sign-in is two indexed existence checks. *Rejected:* one `mfa_factors` table with a
`kind` column and a JSON blob: the three have nothing in common but the user id, and the replay guard and
the unique credential key need real columns. *Rejected:* storing `go-webauthn`'s `Credential` struct as
JSON: its fields change between library versions; explicit columns keep the data readable after an
upgrade.

### 15. Fitting the next changes

- **`oidc`** reads `Session.AMR` and `Session.ACR()` for the `amr` and `acr` claims; for
  `acr_values=mfa` with a `pwd` session it sends the browser through `/login` again (a user without a
  second factor cannot meet it; `oidc` decides what the client then gets). It encrypts signing keys with
  `kek` under `idp/signing-key`.
- **`admin-api`** renames `IDP_PUBLIC_URL` to `IDP_BASE_URL`: the RP ID follows the base host, where
  `/login` and `/profile/` stay in both host layouts, so passkeys are unaffected by a separate admin host
  (the admin host signs in through OIDC against the base host). It adds `DELETE /api/users/{id}/mfa`
  calling the same removal functions with the administrator as actor.

## Risks / Trade-offs

- [Changing the base host name invalidates every passkey (the RP ID is the host).] → Documented in
  `deployment/README.md`; users fall back to password plus TOTP or recovery codes and register new ones.
  The dev stack's alias `https://www.idp.localhost` cannot use passkeys at all, for the same reason.
- [A lost `IDP_KEY_ENCRYPTION_KEY` disables every TOTP secret and recovery code.] → Back it up with the
  database (README); passkeys and passwords keep working.
- [A user who loses every factor and every recovery code is locked out of the second step until
  `admin-api` ships the administrator's reset.] → Until then: `DELETE FROM totp_secrets/passkeys/
  recovery_codes WHERE user_id = …`, written down in `deployment/README.md`. Dev and the owner's own use
  only, before `admin-api`.
- [Someone who knows a password can delay that user's second step for up to 15 minutes.] → Accepted
  (Decision 10); the alternative is a far weaker TOTP guess rate. Passkey sign-in is unaffected.
- [The throttle is in memory per replica; N replicas allow up to N times the second-factor guess rate of
  Decision 10.] → Accepted as for passwords; a single replica (the SQLite case and the owner's) is exact.
- [`go-webauthn` brings transitive dependencies (CBOR, TPM, JWT).] → Accepted; attestation paths are never
  used. Pinned in `go.sum` like every module.
- [Browsers older than the WebAuthn JSON helpers see no passkey buttons.] → They still have password, TOTP
  and recovery codes.
- [A sealed challenge can be replayed within five minutes by whoever already sees the TLS traffic.] →
  Accepted (Decision 4): that observer already has the session cookie.

## Migration Plan

- `00006_mfa` adds three empty tables; nothing existing changes. Existing sessions keep `amr = pwd`.
- **Deployments must set `IDP_KEY_ENCRYPTION_KEY` before upgrading** (`openssl rand -base64 32`); the
  binary refuses to start without it and names the variable. `development/dev` generates it on the next
  `up`, like the pepper. Rollback: the previous image ignores the extra tables but refuses a database at a
  newer schema version (by design), so rollback is "restore the backup", as for every migration.

## Open Questions

None.
