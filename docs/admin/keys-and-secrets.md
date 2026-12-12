---
title: Keys and secrets
description: What the password pepper, the key encryption key and the signing keys protect, how to generate and rotate them, and what breaks when one is lost.
order: 5
---

## Overview

| Secret | Where it lives | Protects | Rotation | If lost |
|---|---|---|---|---|
| `IDP_PASSWORD_PEPPER` | environment | every password hash | supported, gradual (`IDP_PASSWORD_PEPPER_PREVIOUS`) | no password verifies; users set a new one by mailed code |
| `IDP_KEY_ENCRYPTION_KEY` | environment | TOTP secrets, signing keys, recovery-code hashes, sealed tokens | **not supported in place** | TOTP and recovery codes stop working; signing keys must be deleted |
| Signing keys | database, encrypted under the key encryption key | ID and access tokens | automatic, every 30 days | covered by the key encryption key |
| Client secrets | database, SHA-256 hash only | confidential clients | per client in the admin app | rotate the client's secret |
| Sign-up link tokens | database (`pending_signups`), SHA-256 hash only | pending sign-ups, 24 hours | not needed: each link has its own random token | none beyond the 24 hours |
| Database and SMTP passwords | inside `IDP_DATABASE_URL`, `IDP_SMTP_URL` | your database and mail relay | change at the server, then restart | ordinary credential reset |

Nothing secret is ever written to the log: not passwords, codes, tokens, links carrying tokens,
keys, cookies, or the passwords inside connection URLs. Validation messages name the variable and
not its value.

## The password pepper

A user's password is stored as Argon2id (m=19456 KiB, t=2, p=1) over HMAC-SHA256 of the password
keyed with the pepper, in a PHC string that names the pepper by an 8-character id:

```text
$argon2id$v=19$m=19456,t=2,p=1,pid=3f9a1c22$<salt>$<hash>
```

The pepper means a stolen database alone does not allow offline guessing of passwords: the attacker
also needs the environment.

**Generate:** `openssl rand -base64 32` (at least 32 bytes; standard or URL-safe base64, padded or
not).

**If it is lost:** no stored password verifies any more. Users are told their password is wrong,
and the failure is logged as an error naming the user (`password hash names an unknown pepper`).
Every user whose address is verified can recover through "Forgot your password?" on the password
page, as long as mail works. A user whose address is not verified cannot: mark the address verified
in SQL (see [Troubleshooting](/docs/admin/troubleshooting/#locked-out-of-the-admin-app)) once you
are sure it is theirs. Passkey sign-in keeps working. Pending sign-ups hold a hash under the old pepper and their links are answered as invalid.

**Pending sign-ups are personal data.** `pending_signups` holds the username, address, display name and
password hash of every emailed sign-up until its link expires (24 hours; the hourly purge deletes
it). The address is whatever was typed into the form, so it may belong to someone who never asked.
Database backups keep these rows past the 24 hours.

### Rotating the pepper

1. Generate a new pepper.
2. Set the new value as `IDP_PASSWORD_PEPPER` and the old one as `IDP_PASSWORD_PEPPER_PREVIOUS`;
   restart (every replica).
3. Each user who signs in with a password is re-hashed under the new pepper (audited as
   `user.password.set`).
4. After a while, check how many hashes still name the old pepper. The id of a pepper is the first
   8 hex characters of HMAC-SHA256 with the pepper as key and `idp pepper id` as message. If your
   pepper is standard base64:

   ```sh
   printf '%s' 'idp pepper id' \
     | openssl dgst -sha256 -mac HMAC -macopt "hexkey:$(printf '%s' "$OLD_PEPPER" | base64 -d | od -An -tx1 | tr -d ' \n')" \
     | awk '{print substr($NF,1,8)}'
   ```

   ```sql
   SELECT count(*) FROM users WHERE password_hash LIKE '%pid=<old id>$%';
   ```

   Simpler: set a password for a test user after the rotation and read the new `pid=` from its hash;
   everything else is old.
5. Remove `IDP_PASSWORD_PEPPER_PREVIOUS` and restart. The users left behind set a new password with
   "Forgot your password?" (a mailed code; verified addresses only).

Rotate when the pepper may have leaked (an environment dump, a leaked `.env`, a former operator), not
on a timer: the rotation is cheap for you but costs a forgotten-password round for every user who does not sign
in during the overlap.

## The key encryption key

`IDP_KEY_ENCRYPTION_KEY` (32 bytes) is never used directly. For each purpose the idp derives a
subkey with HKDF-SHA256 and uses it with AES-256-GCM, bound to the record it belongs to (so a TOTP
secret copied into another user's row does not decrypt). Every encrypted value starts with an
8-character id of the key it was made under, which is how the idp can say "encrypted under key
`a1b2c3d4`, which is not configured" without revealing anything.

It protects:

| What | Stored where | Lifetime |
|---|---|---|
| TOTP secrets | `totp_secrets.secret` | until removed |
| Signing keys (private part) | `signing_keys.private_key` | about 38 days each |
| Recovery codes (as HMAC under a derived key) | `recovery_codes` | until used or replaced |
| Pending sign-in flow (name, steps passed, credential stamp) | cookie `__Host-idp_signin` | 15 minutes from its last step |
| Mail codes (as HMAC under a derived key) | `mail_codes.code_hash` | 10 minutes |
| Passkey ceremony state, TOTP enrolment state, admin sign-in flow state | cookies / form fields | minutes |

It does **not** protect passwords (that is the pepper), passkeys (only public keys are stored),
sessions, refresh tokens, sign-up link tokens and client secrets (stored as
SHA-256 hashes, nothing to decrypt).

**Generate:** `openssl rand -base64 32`. It must decode to exactly 32 bytes.

**Every replica needs the same key.** A replica started with another key fails its signing-key check
and refuses to start; fix that replica's setting. Never delete data because of it.

### There is no in-place rotation

There is no `IDP_KEY_ENCRYPTION_KEY_PREVIOUS`. Replacing the key has the same effect as losing it.
Do it only when the key is compromised, and plan for the consequences below.

### If the key is lost or replaced

1. **The start stops** with `cannot prepare the signing keys` and
   `signing key <id> does not decrypt: encrypted under key <kid>, which is not configured`.
   Delete the signing keys and start again:

   ```sql
   DELETE FROM signing_keys;
   ```

   The idp generates a new key. Clients fetch the new JWKS when they meet its unknown key id.
   Tokens signed by the old key stop verifying at clients; refresh tokens keep working (they are
   stored as hashes), so clients mostly recover on their own at the next refresh.
2. **TOTP stops working.** A user with a TOTP secret who enters a code at `/login/mfa` gets
   "Something went wrong" (logged as `request failed` with `totp secret of user <id>: encrypted
   under key …`). Users who also have a passkey can use it instead. For the others, an
   administrator holding `credentials` on them removes their second factors in the admin app
   (`DELETE /api/users/{id}/mfa`, audited), and the users enrol again at their next sign-in that asks for a second factor. To do it for
   everyone at once (not audited, and it leaves those users with password-only sign-in until they
   re-enrol):

   ```sql
   DELETE FROM totp_secrets;
   DELETE FROM recovery_codes;
   ```

3. **Mail codes already sent** stop working (their sign-in flow cookie no longer opens and their
   hash no longer matches); signing in again sends a new code.
4. **Recovery codes stop matching.** They are simply refused as wrong. Users issue a new set in My
   profile once signed in.
5. **In-flight tokens expire harmlessly:** pending sign-in flows (sign in again), admin
   sign-in flows (restarted once by themselves). Sign-up links are not sealed and keep working.
6. Passwords, passkeys, sessions, refresh tokens and client secrets are unaffected.

## Signing keys

ID tokens and access tokens are JWTs signed RS256 with an RSA-2048 key. The keys rotate on their
own:

![Signing-key rotation: three consecutive 30-day windows, in which key N-1, key N and key N+1 sign in turn; key N+1 is created and published 7 days before window N ends, and key N-1 stays published 1 day after its window, then is deleted](./keys-and-secrets-rotation.svg)

- The windows are a fixed 30-day grid counted from the Unix epoch, so every replica computes the
  same schedule from its clock alone; concurrent creation yields one key per window.
- A background job checks every hour; the start also makes sure a current key exists.
- `/oauth2/jwks` publishes every key from 7 days before its window until 1 day after it.
- There is nothing to configure and no manual rotation. Emergency rotation (a suspected leak of the
  database **and** the key encryption key) is `DELETE FROM signing_keys;` followed by a restart of
  every replica, with the client effects described above.

## Client secrets

A confidential client's secret is 256 random bits, shown once when the client is created or its
secret rotated, and stored only as a SHA-256 hash. Rotation in the admin app replaces it at once (no
overlap), so update the application right after rotating. Public clients have no secret and rely on
PKCE.

## Backing up secrets

- Back up the pepper and the key encryption key **separately** from the database backups, e.g. in a
  password manager or secret store that two people can reach. Whoever holds both a database backup
  and these two values holds everything.
- A restore needs the values that were current when the backup was taken. After a pepper rotation,
  keep the old pepper as long as you keep backups made before it.
- On Kubernetes the two values sit in a Secret (`secret.existingSecret` of the Helm chart). A cluster
  backup that holds the Secret does not count: losing the cluster would lose both. Keep the values
  outside the cluster as well.
- See [Operations](/docs/admin/operations/#backups) for the database side.
