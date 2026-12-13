## Why

A **second factor** is what a user proves after the password: an authenticator app (TOTP, a six-digit
code that changes every 30 seconds) or a passkey. In My profile › Security a user adds one in two calls:
a **set-up** (`POST /api/me/mfa/totp/setup` or `…/passkeys/setup`) that hands out a new key or the
browser's registration options, and the **add** that stores it. The set-up is guarded by a **proof**: a
factor proved by this session within the last 5 minutes (`proved_at` on the session row). Signing in
sets that time, so right after signing in no extra proof is asked.

For a user who holds no second factor yet, "signing in" means the password alone. The security review
(finding X-01) walked through what follows:

1. Mallory has bob's password (a reused password from another site's leak), nothing else.
2. Mallory signs in as bob at `https://www.idp.acmealias.org/profile/`. bob holds no factor, so the
   password is the whole sign-in, and `proved_at` is now.
3. Within 5 minutes Mallory opens Security, presses **+** under Authenticator app, scans the QR code with
   their own phone and enters its code. The add ends bob's other sessions and mails bob "Your sign-in
   settings changed".
4. bob's next sign-in asks for the authenticator code, which only Mallory's phone shows. bob's way back
   would be a recovery code, but the ten recovery codes were shown to Mallory, once.

The mail to bob is a warning, not a stop. In the sign-in flow the same step is already closed: adding a
first factor there after a password alone asks a code mailed to the account's address first. My profile
was the one way round it.

## What Changes

- A set-up for a user holding no second factor needs, besides a recent proof, a **mail proof**: a short
  token the server hands out when this session proves a `confirm` code mailed to the account's address
  (`POST /api/me/proof` with `method: mail`), sealed for this session and this user, valid for the proof's
  5 minutes. The set-up takes it as an optional JSON body, `{"mail_proof": "…"}`. Without it: 403
  `proof_required`, as for no proof at all.
- The profile app asks for that mailed code before a first factor even right after a sign-in, with one
  line saying why, in all seven languages.
- A user who already holds a factor is unaffected: their proof is the factor itself.

## Impact

- `backend/internal/auth/profile_factors.go` (`Prove`, `profileAdd`, the two `BeginProfile…`),
  `backend/internal/web/me_mfa.go` (proof answer, set-up bodies); test in `me_mfa_test.go`.
- `frontend/projects/profile/src/app/me-api.ts`, `mfa.ts`, `mfa.spec.ts`; `i18n/*/profile.json`
  (`mfa.first_by_mail`).
- `docs/users/signing-in.md`; spec `profile`, requirements "Proof in My profile" and "Adding a second
  factor in My profile".
- API: the set-ups now accept a body; an old client that sends none still works for users holding a
  factor, and gets 403 `proof_required` for a first factor (the profile app is embedded in the same
  binary, so there is no old client in practice).
