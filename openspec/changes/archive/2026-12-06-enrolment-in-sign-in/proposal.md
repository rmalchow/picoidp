## Why

Until now a second factor was added in **My profile**, with any session. So whoever had alice's
password, and nothing else, could sign in to My profile and register *his own* passkey on alice's
account; from then on he held "two factors". The shaping proposal (docs/proposals/rework-sign-in, §2
steps 3 to 5, §9 req. 7 and 15) moves enrolment into the sign-in flow and puts it **after** the user
proved everything they already hold. This change carries that step. My profile keeps enrolling until
the next change (profile-show-remove) takes it away; nothing here touches it.

## What Changes

**The flow gains a fourth step.** The pending sign-in flow (the sealed cookie `__Host-idp_signin`
that sign-in-by-code introduced) went: name → password, or a mail code → the factor you hold
(`/login/mfa`) → a new password where the flow asked for one → session. Now, before the session:

```
name ─▶ password ─▶ what you hold ─▶ [confirm code] ─▶ Add what is required ─▶ [recovery codes] ─▶ back to the app
          or code        (step 3)       (*)              (step 4, /login/enrol)
```

**What step 4 adds** is decided from the flow's return target and the user's factors, called the
*enrolment plan*:

| Return target needs | User has | Step 4 offers |
|---|---|---|
| `second-factor` (the bar, or `acr_values=mfa`) | password only | "Add a second factor": authenticator app or passkey |
| `passkey` | password and TOTP | "Add a passkey" only |
| `second-factor` | password and TOTP | nothing: session |
| anything | used a recovery code at step 3 | a replacement, with "Not now" when the level suffices |
| an enrolment link `?enrol=totp` | anything | an authenticator app |

"Needs" is the level a target needs as one-sign-in-setting defined it: the bar (raised to
`second-factor` by `acr_values=mfa`) for an authorization request and, without `IDP_ADMIN_URL`, for the
admin app; nothing for My profile. A password is enrolled first where one is due (an enrolment link
`?enrol=password`, or a user without one when passkeys may not sign in alone); that is the existing
`/login/password-new` page, which now continues to step 4 instead of ending the flow.

**The confirm code (\*).** Before step 4, and before the session of an unverified address, the flow
mails a `confirm` code (sign-in-by-code's second purpose) and waits at `/login/code`:

| Flow so far | Confirm code? | Why |
|---|---|---|
| alice: password, no factor yet, adding her first | yes | a password alone must not be enough to add a factor |
| alice: password + recovery code | yes | password + one recovery code could otherwise replace every factor |
| bob: unverified address | yes | as before: the code verifies the address |
| carl: sign-in code → new password → first factor | no | the flow already used a code |
| alice: password + TOTP, adding a passkey | no | she proved everything she holds |

**Recovery codes** are shown once, on a page of their own ("Save your recovery codes", "I saved
them"), right after the first second factor is added; the session already exists when the page shows.

**Lost factor.** A recovery code passes step 3; the confirm code follows; step 4 offers a replacement.
An authenticator is one secret, so a new authenticator *replaces* the old one (audited as a removal
with `{"replaced":true}` and an addition). A lost passkey is never removed automatically: the user
removes it in My profile.

**Enrolment links.** `GET /login?enrol=password|totp|passkey|second-factor&return=…` shows the first
page; with a session the name is the session's, shown with "Cancel" instead of a field, and only that
user can complete the flow (another user's right password is a wrong password). The GET changes
nothing; the POST starts the flow, which asks steps 2 and 3 as always, then adds what the link names,
then replaces the session as a sign-in does. The "requires two-step sign-in" pages of an application
and of the admin app now link to such a link (back to the request) instead of to My profile.

**PIN hint.** A passkey added in the flow whose answer lacked user verification (a security key
touched, no PIN) shows "Added as a second factor. To sign in with this key alone, give it a PIN.",
only while `passkey_sign_in` is on.

**`proved_at`.** A new column `sessions.proved_at` (migration 00025, all three dialects): when the
sign-in last proved a factor the user holds (TOTP, passkey, recovery code, a passkey alone) or enrolled
one, and when a step-up did; NULL for a sign-in by password alone or by code and new password. Nothing
reads it yet: profile-show-remove (removal within 5 minutes of a proof) and admin-session (admin entry)
will.

**Every factor added ends the rest.** Adding or replacing a factor in the flow ends every session of
the user (the new one is created after), revokes every `offline_access` sign-in, ends the user's mail
codes, and mails "Your sign-in settings changed".

## Capabilities

### Modified Capabilities

- `authentication`: new requirements Enrolment step, Confirm code before enrolment, Enrolment links;
  Sessions (`proved_at`), Second-factor step, New password step, Recovery codes, Password writes
  audited, Password set ends other sign-ins.
- `oidc`: Sign-in for authorization (the no-factor page links to an enrolment link).
- `admin-ui`: Admin app (the same, for the admin app on one host).

## Impact

- backend `auth`: `enrol.go` (plan, chooser, TOTP and passkey enrolment, "Not now"), `flow.go` (wish,
  lock, code used, recovery used, proof time), `signin.go` (`finish`, `SetNewPassword`,
  `StartEnrolment`), `pending.go`, `passkeys.go` (registration split for the flow), `totp.go`,
  `service.go` (`Need` hook, `Login` takes the flow), `stepup.go`, `model.go`.
- backend `web`: `enrol.go`, templates `enrol`, `enrol-totp`, `enrol-passkey`, `recovery`; `login`,
  `login-password`; `passkey.js` registers; `oidc.go`, `policy.go` link to enrolment.
- backend `oidc`: the no-factor result carries the request.
- migrations 00025; docs: signing-in, sign-in policy, troubleshooting, operations.
