## Why

Until this change, **My profile** (the profile app at `/profile/`, with its self-service API under
`/api/me/`) could add an authenticator app, register a passkey and change the password with nothing
more than a session that had signed in within the last 15 minutes. A session is what a browser holds
after any sign-in, including one with a password alone. So whoever had alice's password, and nothing
else, could sign in to My profile and register *his own* passkey on alice's account.

The previous change, enrolment-in-sign-in, moved enrolment into the sign-in flow (the sequence of
pages under `/login` that a sealed cookie `__Host-idp_signin` carries from the name to the session)
and put it **after** the user proved every factor they already hold. It also added *enrolment links*,
`/login?enrol=password|totp|passkey|second-factor`, which run that flow for the signed-in user. What
was left is to take enrolment out of My profile: the shaping proposal's §4 ("My profile shows and
removes") and §9 requirement 16 ("The self-service API enrols nothing and changes no password.
Removing a factor or issuing recovery codes needs a held second factor (or a recovery code plus
confirm) used within 5 minutes.").

## What Changes

**My profile › Security lists what you hold, one line each, with a chip saying what it counts as.**
For alice with an authenticator app, a MacBook passkey she unlocked with her fingerprint, and a
YubiKey she only ever touched, while passkeys may sign in on their own:

```
How you sign in
  Password            [set]             Change password
  Authenticator app   [second factor]   Replace   Remove
  MacBook             [two factors]     Rename    Remove
  YubiKey 5           [second factor]   Rename    Remove
     To sign in with this key alone, give it a PIN.
  Recovery codes      [8 left]          New set
  Add a passkey
```

"Two factors" means the passkey answered with *user verification* (its PIN, fingerprint or face):
such a passkey alone counts as something you have plus something you know or are. The server did not
remember this until now, so a new column `passkeys.user_verified` (migration 00026) records it at
registration and whenever a later answer carries it.

**Every addition and the password change are links into the sign-in flow.** "Change password" is
`/login?enrol=password&return=/profile/security`, "Add a passkey" is `…?enrol=passkey…`, "Add an
authenticator app" (or "Replace" on its line) is `…?enrol=totp…`. The flow asks the password and the
held factor first, so a password alone no longer adds anything. The self-service endpoints that
enrolled or changed the password are gone:

| Endpoint | Before | After |
|---|---|---|
| `POST /api/me/password` | change the password with the current one | gone (`/login?enrol=password`) |
| `POST /api/me/mfa/totp`, `…/totp/confirm` | set up TOTP | gone (`/login?enrol=totp`) |
| `POST /api/me/mfa/passkeys/options`, `POST /api/me/mfa/passkeys` | register a passkey | gone (`/login?enrol=passkey`) |
| `DELETE /api/me/mfa/totp`, `DELETE /api/me/mfa/passkeys/{id}`, `POST /api/me/mfa/recovery-codes` | any sign-in within 15 minutes | a held factor proved within **5 minutes** |
| `PATCH /api/me/mfa/passkeys/{id}` (rename) | always | always |

**Removal needs a recent proof.** A *proof* is the moment the session's sign-in (or its last
step-up, or an enrolment) checked a factor the user holds: a TOTP code, a passkey, or a recovery code
followed by the mailed `confirm` code. Enrolment-in-sign-in already stores it as `sessions.proved_at`.
A removal or a new set of recovery codes is refused with 403 `proof_required` when it is older than
5 minutes or absent (a sign-in with a password alone records none). The app then shows "Confirm it's
you first: your passkey or authenticator code." with a **Confirm it's you** link,
`/login?enrol=proof&return=/profile/security`: a fifth enrolment wish that adds nothing and only
proves the held factor again. Example: alice signed in this morning with her password and her app;
at 14:00 she wants to remove the lost YubiKey. Remove → "Confirm it's you" → her password, her app's
code → back on Security at 14:01 with `proved_until` 14:06 → Remove passes.

**What the bar requires is said at the button.** The *bar* is the server-wide sign-in setting
(`password`, `second-factor`, `passkey`). When alice's authenticator app is her only second factor
and the bar is `second-factor`, the removal's confirmation says "Your next sign-in asks you to add
one." Nothing stops her: the next sign-in's enrolment step will ask.

**Every removal ends the rest** (rework-sign-in §9 req. 15, which enrolment-in-sign-in left open for
My profile): the user's other sessions end, every application sign-in made with `offline_access` is
revoked (including those of the current session), the user's mail codes end, the current session
stays, and the user gets "Your sign-in settings changed".

**My profile accepts any session.** A sign-in below the bar to `/profile/` still gets a session
(decided here: "My profile accepts any session that has a level"); every session has a level, since a
touch-only passkey alone never makes one. Since My profile enrols nothing, this opens nothing.

**Statistics lose `password_change/throttled`**: the current-password check it counted is gone.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `profile`: the self-service API enrols nothing and changes no password; the overview lists chips
  and links into the flow; removal and new recovery codes need a recent proof and end other sign-ins;
  "Password change", "Recent authentication" and "TOTP set-up" are removed.
- `authentication`: the enrolment link `proof`; passkeys remember user verification; My profile's
  removal ends other sign-ins; the password-change throttle key is gone.
- `oidc`: offline sign-ins end on every password write and factor change; the "Profile below the bar"
  scenario links into the flow.

## Impact

- Backend: `auth` (`totp.go`, `passkeys.go`, `recovery.go`, `service.go`, `flow.go`, `signin.go`,
  `events.go`, new `testsupport.go`), `web` (`me.go`, `me_mfa.go`, `enrol.go`), `stats`.
- Migration 00026 in sqlite, postgres and mysql: `passkeys.user_verified`.
- Profile app: `me-api.ts`, `mfa.ts`, `security.ts`, `styles.scss`; `webauthn.ts` deleted. Admin app:
  the statistics labels.
- Docs: `docs/users/signing-in.md`, `sign-in-policy.md`, `caveats-and-faq.md`, `admin-app.md`,
  `audit-log.md`; `docs/admin/security.md`, `configuration.md`, `operations.md`.
