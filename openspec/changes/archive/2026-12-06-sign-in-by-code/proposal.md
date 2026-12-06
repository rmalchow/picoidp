## Why

Before this change the idp mailed **links carrying secrets** in three places:

| Mail | Link | Secret behind it |
|---|---|---|
| "Reset your password" (from `/password/forgot`) | `/password/reset?token=…` | a 256-bit token, 30 minutes |
| "Set your password" (administrator's reset button, bootstrap) | the same | the same |
| "Verify your email" (after a sign-in with an unverified address) | `/login/email/verify?token=…` plus a six-digit code | a token and a code, 30 minutes |

A link is a bearer credential that leaves the browser that asked for it: mail gateways fetch it, it
sits in mail archives, and whoever opens it first wins. It also opens a page outside the sign-in flow,
so the second factor was never asked before a password was overwritten: someone who controlled alice's
mailbox could reset her password without her authenticator app. The shaping proposal
(docs/proposals/rework-sign-in, §3 and §9) replaces all of this with one mechanism: a short **mail
code** typed into the same browser that asked for it, inside one **pending sign-in flow**.

## What Changes

**Mail code.** Six digits, valid 10 minutes, typed on a new page `/login/code` ("Check your email").
A code is *bound to the flow*: the browser that asked for it holds a sealed cookie naming the flow, and
the code is stored (as an HMAC, never in plain text) under that flow's id. The same six digits typed
in another browser are useless. Each code has a **purpose**:

- `sign-in`: proves control of the address to an account that has no password yet, or to someone who
  chose "Forgot your password?";
- `confirm`: proves the address of a user who already passed their password (and second factor), the
  replacement of the old "Verify your email" step.

A `sign-in` code is never accepted where a `confirm` code is expected, or the other way round.

**Pending sign-in flow.** The cookie `__Host-idp_signin`, until now holding only the name typed on
page 1, now carries the whole sign-in: which step it waits for (password, code, second factor, new
password), the return target and, once a step proved who the user is, the user's *credential stamp*: a
SHA-256 digest over the password hash, the email address, the TOTP secret's creation time and the
passkey ids. If alice adds a passkey or changes her email in another browser while a flow of hers is
half way, the stamp no longer matches and the flow ends. The cookie lives 15 minutes from its last step.
The old `__Host-idp_mfa` (second-factor step) and `__Host-idp_verify` (email verification step) cookies
are folded into it.

**Page 2's exception.** `POST /login` with a name now looks the name up. For an active account with
**no first factor** (no password, and no passkey allowed to sign in alone) whose address may receive
`sign-in` codes, it goes straight to "Check your email". Worked example:

| Name typed | Account | Answer |
|---|---|---|
| `carl` | created by an administrator yesterday, no password, unverified | "Check your email", code mailed |
| `carl` | the same, created 10 days ago, never sent a sign-in | password page (as `nobody`) |
| `admin` | the bootstrap administrator, no password yet | "Check your email" |
| `alice` | has a password | password page |
| `nobody` | none | password page |

Every name that is not the exception gets the same password page, the same cookie size and the same
timing. An address *may receive sign-in codes* when it is verified, when it is unverified but an
administrator created the user, changed the address or pressed "Send sign-in" within the last 7 days
(the **code window**, a new column `users.code_window_until`), or when it is the bootstrap address.

**Forgot your password?** becomes a button on the password page (`POST /login/forgot`). Every name gets
the same "Check your email"; only an active user's verified address gets a mail. After the code, a user
with a second factor passes `/login/mfa` **before** anything is written, then chooses a password on
`/login/password-new` (with the password rule line), and is signed in. The correct code verifies the
address.

**No first factor.** carl: name → code → (his second factor, if he has one) → choose a password →
signed in. His session's `amr` is `["pwd"]`.

**Email verification by code.** `/login/email` and `/login/email/verify` are gone. A sign-in of a user
with an unverified address ends at "Check your email" with a `confirm` code.

**Administration.** `POST /api/users/{id}/password-reset` and its button are replaced by "Send sign-in"
(`POST /api/users/{id}/sign-in-mail`): it opens the user's code window and mails where to sign in, with
no secret. The welcome mail of a new user and the bootstrap mail carry no secret either.

**Every password set** (a change in My profile, or a password chosen after a code) ends the user's
other sessions and `offline_access` sign-ins, ends the user's mail codes, and mails "Your sign-in
settings changed".

**Retired:** `/password/forgot`, `/password/reset`, `/login/email`, `/login/email/verify`, the tables
`password_resets` and `email_verifications`, the mail templates `reset`, `set-password` and
`verify-email`.

## Capabilities

### Modified Capabilities
- `authentication`: sign-in, second-factor step, passkey sign-in, throttle, audit; new mail code,
  pending flow, code step, Forgot, new password, verification by code, code window, password-set rule;
  password reset and the three email-verification requirements removed.
- `admin-api`: "Send sign-in" replaces the password reset.
- `admin-ui`: the button, the create page's mail and the notices follow.
- `profile`: a password change ends mail codes and sends the settings-changed mail.
- `oidc`: the refresh-token revocation names the password chosen after a code instead of a reset.
- `theming`: the code and new-password pages take the flow's client theme.

`signup` is unchanged: its link-based verification stays until C3.

## Impact

- Migration 00024 in sqlite, postgres and mysql: `mail_codes` table, `users.code_window_until`,
  `password_resets` and `email_verifications` dropped. Reset links and verification links already in
  mailboxes stop working.
- Backend: `internal/auth` (flow, codes, signin, welcome, pending, service, passkeys), `internal/web`
  (code pages, routes), `internal/mail` templates, `internal/directory` (code window), `internal/kek`.
- Admin app: "Send sign-in" button and create-page mail.
- Docs: users' signing-in, FAQ, admin mail, security, troubleshooting, operations (upgrade note).
