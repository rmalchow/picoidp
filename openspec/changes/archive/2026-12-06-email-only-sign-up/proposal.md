## Why

Self sign-up (`/signup`, open when the sign-in setting's `allow_signup` is on and a sign-up folder
exists) asked for the password **twice**: once on the form, where it was hashed and stored in the
*pending sign-up* (the row in `pending_signups` that waits for the emailed link), and once more on
`/signup/verify`, where the person who opened the link had to type it again before the account was
created. The second entry was there so that someone who only intercepted the link could not finish
the sign-up.

Since the earlier changes of this series, the sign-in flow (the pages under `/login`, carried by the
sealed cookie `__Host-idp_signin`) is the one place where a password is chosen and where whatever the
*bar* requires is enrolled. The bar is the server-wide sign-in setting `Password`, `+ Second factor` or
`Passkey`: what every session must have proved. A sign-up that sets a password on its own form is a
second, older password path next to that, with its own rules, its own throttle and its own stored
hash. It also could not enrol a second factor, so under the built-in bar (`+ Second factor`) the new
user's first sign-in sent them straight back into enrolment anyway.

## What Changes

- The sign-up form asks for the **username, the email address and an optional display name**. No
  password field, no "repeat password".
- The pending sign-up stores no password hash; column `pending_signups.password_hash` is dropped
  (migration 00027 in all three dialects).
- The 24-hour link still opens `/signup/verify?token=…`, which shows one button, "Create account". The
  `POST` creates the user (enabled, email verified, **no password**) and, without approval, hands the
  browser a sign-in flow that starts on the new-password page. From there it is the normal flow:
  choose a password, then enrol what the bar requires, then the session and the return target.
- With `require_approval` on, the user is created awaiting approval and nothing more happens. Once
  approved, they sign in with their name and an emailed sign-in code (the path every account without
  a password already takes) and choose their password there.
- The password checks of the confirmation go: no second password, no throttle for it, no
  `signup_confirm` statistics series, no "unknown pepper" case for a pending sign-up.

Worked example, built-in bar, no approval: nina posts `nina`, `nina@example.org`, `Nina N.` to
`/signup?return=/oauth2/authorize?client_id=crm…`. She gets the mail, opens the link and presses
"Create account". The user `nina` now exists in `signups`, with her email verified and no password. The
browser lands on `/login/password-new`. She picks a password and lands on `/login/enrol`, where she
adds an authenticator app (the bar wants a second factor). She saves her recovery codes, the session
is created at the level `second-factor`, and she arrives at crm's authorize request. The audit log
shows `user.create` and `user.email.verified {"via":"signup"}` at the button, then
`user.password.set {"via":"signup"}` when she chooses the password.

### Rejected

- **Sign-up creates the session directly, password on the form, as before.** This keeps a second
  password path and leaves the new user below the bar. It is the reason for this change.
- **Drop the link: create the account at the form and mail a sign-in code.** The account would exist
  before the address is proved, and someone could hold usernames hostage with addresses that are not
  theirs. The link also carries the return target over 24 hours, which a 15-minute code would not.
  "Keep the link" was decided while shaping.
- **Open the flow on `GET /signup/verify`.** Mail scanners fetch links. The `POST` button stays so that
  a scanner never creates an account.

## Capabilities

### New Capabilities

### Modified Capabilities

- `signup`: the form, the pending sign-up and account creation lose the password; creation leads into
  the sign-in flow.
- `authentication`: the sign-in throttle no longer counts the password checks of a sign-up
  confirmation.

## Impact

- Backend: `auth/signup.go` (`CompleteSignUp(ctx, token)` returns a sealed flow), `auth/signin.go`
  (`user.password.set` names `signup` for a flow started by a sign-up link), `auth/flow.go`
  (`viaSignup`), `web/signup.go`, templates `signup.html`, `signup-confirm.html`, mails
  `signup-verify.txt`, `signup-approved.txt`; `stats` loses `signup_confirm`.
- Migration 00027 drops `pending_signups.password_hash`. Pending sign-ups made before the upgrade
  still work: their link now leads to the new-password page.
- Docs: `docs/users/self-sign-up.md` (and its SVG), `docs/users/signing-in.md`,
  `docs/admin/{example-deployments,security,operations}.md`.
