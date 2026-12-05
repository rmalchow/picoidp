## Why

Release-blocking bug, reported by the owner on 2026-12-05 against the local stack
(`https://www.idp.acmealias.org`, one host: the admin app lives at `/admin` on the same host).

**Symptom (a).** Signing in to the client `wiki` with only a passkey ends back on the `/login` form,
without any message. Choosing "Sign in with a passkey" again ends there again, as often as one tries.

**Symptom (b).** Signed in to My profile (with that same passkey), opening `/admin` starts a complete
new sign-in, which again ends on `/login`.

The dev log at 18:14:58Z shows one round of (a):

```
POST /login/passkey        303   → the passkey answer was accepted, a session was created
GET  /oauth2/authorize     303   → the session was judged insufficient for wiki
GET  /login                200   → the same sign-in page, no message
```

The setup in which it happened:

| what | value |
|---|---|
| user | `admin`, one passkey: a hardware security key, `backup_eligible = 0` |
| the session the passkey created | `amr = "hwk"`, `passkeys = "key"` (no user verification in the answer) |
| default sign-in policy | `require_mfa = 1`, `passkey_key = sign-in`, `passkey_key_uv = sign-in` |
| wiki's policy | `require_mfa = 1`, `require_passkey = 1`, `passkey_key = sign-in`, `passkey_key_uv = sign-in` |
| after password + the same key | `amr = "pwd hwk mfa"`: wiki and admin worked |

Vocabulary used below (each explained once more where it matters in `design.md`):

- A **passkey answer** is what the browser returns after the authenticator signs the idp's challenge
  (WebAuthn assertion). Its signed flags say whether **user verification** (UV) happened: the PIN of a
  security key, a fingerprint, a face. A touch alone is *user presence*, not verification.
- The **kind** of an answer (passkey-matrix change) is one of `key-uv`, `key`, `synced-uv`, `synced`:
  security key or synced passkey, with or without UV. The **passkey uses** of a sign-in policy give each
  kind a use: `sign-in` (may sign in alone), `second-factor` (only after the password) or `none`.
- A passkey used **alone** counts as **two factors with UV** (something you have + something you know or
  are) and as **one factor without** (`auth.proofs`, passkey-matrix Decision 9).
- A policy with `require_mfa` (or `require_passkey`, which implies it) **demands a second factor**: the
  session must count two factors. `acr_values=mfa` on an authorization request demands the same.

**What actually goes wrong** (verified in code, details in `design.md` › Context):

1. The passwordless ceremony on `/login` asks only "may this kind of answer sign in at all?" and never
   "can an answer of this kind *meet what the return target demands*?". For wiki, `passkey_key` is
   `sign-in`, so a key answer without UV is acceptable; the options therefore request UV only as
   `preferred` (`auth.verification`), the key answers without a PIN, and `auth.PasskeyLogin` accepts the
   answer and creates a session `hwk` / `key` — one factor.
2. `/oauth2/authorize` then correctly finds that a one-factor session does not meet wiki's
   `require_mfa`, and because the session holds no password (so cannot be stepped up), sends the
   browser to `/login` — correctly, per the `oidc` spec — but without saying why. The only thing the
   user can do there is the same passkey sign-in, which produces the same one-factor session. That is
   the loop.
3. (b) is the same defect behind another door: the profile app deliberately accepts a one-factor
   session (it is exempt from Require MFA so users can enrol), and the same-host admin gate, judged by
   the default's `require_mfa`, sends it to `/login?return=/admin/`, whose passkey ceremony again
   accepts a one-factor answer.

The owner's first hypothesis placed half of the fault in `oidc/authorize.go`. The authorization
endpoint's decision is right and stays; what is wrong is that `/login` hands out a session that cannot
satisfy the very target it was opened for, and says nothing when a session falls short.

## What Changes

- **The passwordless sign-in judges the answer against the return target's demand, not only its
  passkey uses.** Where the target demands a second factor (its governing policy requires MFA or a
  passkey, or the request carries `acr_values=mfa`), the options request user verification as
  `required`, so a security key with a PIN asks for it and the session counts two factors. On arrival
  the idp accepts the answer only when the session it would create **meets** that demand, decided with
  the policy in force at that moment — so a key that cannot or did not verify the user is refused even
  if the options were issued earlier with `preferred`.
- **A refusal says why.** For a target that demands a second factor, the refusal page (one text for
  every refusal of that target, so nothing about the answer leaks) says the application requires
  two-step sign-in and that a passkey with its PIN or biometric, or the password, meets it. The same
  text appears when the browser reports that no passkey answered (a key without a PIN typically fails
  in the browser once UV is required).
- **`/login` explains a session that falls short.** Opened with a valid passkey-only session that does
  not meet the return target's demand, the page says so above the form ("This application requires
  two-step sign-in, and you signed in with a passkey without its PIN or biometric …"). Computed from the
  session and the target, no new parameter, nothing stored.
- **The profile sign-in is unchanged.** My profile demands nothing beyond a first factor, so its
  passwordless sign-in keeps requesting `preferred` and still accepts a key without UV. Going from there
  to the admin app with such a session leads to `/login` *with* the explanation, and a passkey sign-in
  there requires UV: no loop, one explained step.
- **No change** to `/oauth2/authorize`, the factor model (`proofs`, `Meets`), the step-up or the admin
  gate's decisions; no new endpoint, table, setting or dependency.
- Small: the step-up page and the new texts name "The administration" (not "This application") for the
  built-in admin client's request on the separate admin host, as they already do for `/admin` on one host.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: *Passkey sign-in* (the answer must meet the target's demand; refusal text),
  *Passkey use* (UV `required` for passwordless where a second factor is demanded), *Step-up* (scenario
  for a passkey-only session); new requirement *Sign-in page for a session that falls short*.
- `oidc`: *Sign-in for authorization* (scenarios: no loop, key with PIN gets the code).
- `admin-ui`: *Admin app* (scenarios: one-host admin after a profile sign-in, with and without UV).

## Impact

- Code: `backend/internal/auth/passkeys.go` (`verification`, `LoginPasskeyOptions`, `PasskeyLogin`),
  `backend/internal/auth/stepup.go` (`Demand` helper), `backend/internal/web/policy.go`
  (`passkeyDemand`, the notice), `web/pages.go`, `web/mfa.go` (`requirer`), `web/templates/login.html`,
  `web/static/passkey.js`.
- Tests: `auth` (options and acceptance under a demand, with and without UV), `web` (no loop for a
  client and for the admin app on one host; two-host admin; step-up redirect; prompt=login without
  notice).
- Docs: `docs/users/signing-in.md`, `docs/users/sign-in-policy.md`.
- Behaviour visible to users: where a second factor is demanded, a security key without a PIN can no
  longer sign in alone (it never could reach the application anyway; it now fails at once, with a
  reason). Owners of such keys sign in with the password and the key, or set a PIN on the key.
