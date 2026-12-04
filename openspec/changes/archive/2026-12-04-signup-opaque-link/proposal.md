## Why

The sign-up verification link is far too long. A sign-up from the dev stack's wiki produced this mail
(token shortened here):

```
https://www.idp.acmealias.org/signup/verify?token=eyJ…(≈850 characters)…
```

The whole link is **894 characters**. The cause is that the token *is* the sign-up. Self-signup's design
(Decision 7, archived in `openspec/changes/archive/2026-12-04-self-signup/design.md`) made the link
*stateless*: `RequestSignUp` in `backend/internal/auth/signup.go` serialises a `signupState` (username,
email, display name, password hash, return target, future user id) to JSON, then *seals* it.
`kek.Seal` encrypts and authenticates it under the key encryption key `IDP_KEY_ENCRYPTION_KEY`, with
purpose `signup` and a 24-hour expiry, and base64url-encodes the result. The Argon2id hash alone is
about 100 characters, and the return target of an OIDC authorize request (`/oauth2/authorize?client_id=…
&redirect_uri=…&state=…&nonce=…&code_challenge=…`) easily adds several hundred. The design already
accepted the cost under "Long links": tokens above 1 800 characters drop the return target, and
pathological values still reach about 2 700 characters, "which some mail clients do not linkify".

The owner decided to reverse that decision: **an opaque token and a staging table**. The link carries
only a random token (43 characters, as the password-reset link does), and the sign-up waits in a table
until it is confirmed or expires.

## What Changes

- New table `pending_signups`. One row per emailed sign-up holds what the sealed token held, plus the
  SHA-256 of the token and an expiry. It is migrated in all three dialects.
- The link becomes `/signup/verify?token=<43 characters>`, 93 characters in all for the dev stack. The token is 256
  random bits, made by the same `newToken()` as session cookies and password-reset tokens. Only its hash is
  stored.
- `POST /signup` stores the row only in the background job that sends the mail, after that job wins a slot of
  the 30-per-minute mail cap. Rows are therefore bounded by the mail cap (per process), not by form posts.
- `GET`/`POST /signup/verify` look the token up by hash instead of opening a seal. Every check after
  that (pepper, replay through the `user.create` audit event, closed, taken, approval) is unchanged.
- The return target is always kept: the 1 800-character rule and its "dropped return target" fallback
  are removed.
- The periodic purge (`PurgeExpired`) also deletes expired pending sign-ups.
- The key encryption key no longer protects sign-up links: purpose `signup` goes away, and the "Key
  rotated" scenario becomes "Unknown token".
- **BREAKING (in flight only):** links mailed before the upgrade stop working ("invalid or has
  expired"); the user signs up again. Links live 24 hours.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `signup`: "Sign-up form" (stores a pending sign-up when the mail is sent, instead of storing nothing),
  "Sign-up email" (no echoed values at all, since the token holds none), "Sign-up link" (opaque token,
  pending sign-up, purge; no length rule), "Account creation" (looked up by token hash; no key-rotation
  case).
- `theming`: "Theme of a page": a sign-up link's pages take the theme of the return target its
  pending sign-up holds (wording only: the link no longer carries it).

## Impact

- `backend/migrations/{sqlite,postgres,mysql}/00017_pending_signups.sql` (new).
- `backend/internal/auth/signup.go` (seal/open replaced by insert/lookup), `model.go` (row type),
  `purge.go`; `backend/internal/web/signup.go` only if it relies on the dropped return target.
- Tests: `backend/internal/auth` sign-up tests, the store tests on all three dialects
  (`development/dev test`), web sign-up tests.
- Docs: `docs/admin/keys-and-secrets.md` (sign-up links no longer under the KEK; one more table holding
  personal data for 24 hours), `docs/admin/configuration.md` if it mentions the length rule.
- No API, configuration, frontend or dependency changes.
