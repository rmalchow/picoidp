## Context

The sign-in already had a sealed name cookie (`__Host-idp_signin`, identifier-first sign-in), a sealed
second-factor cookie (`__Host-idp_mfa`, 5 minutes) and a sealed verification cookie
(`__Host-idp_verify`). Reset and verification tokens lived in their own tables. This change replaces
those with one flow and one table. Only the decisions follow.

## Decisions

### 1. One flow cookie, no server-side flow table

The flow is the sealed cookie `__Host-idp_signin` (`auth/flow.go`, `flowState`): flow id, padded name,
user, credential stamp, step, code purpose, "asked by Forgot", how the first factor passed, the methods
and level checked so far, when, and the return target. The only server state is the `mail_codes` row
whose primary key is the flow id.

*Rejected:* a `signin_flows` table. It would add writes for every name typed on page 1 (a cheap
amplification target), and a purge. The cookie already exists and is authenticated.

*Size:* the name is padded to a fixed length, and the user field is a zero UUID until a step proved
the user, so the cookie of a flow on the password page or after Forgot has one length for every name.
The Forgot flow does not carry the user id: the code row is found by flow id.

### 2. Credential stamp

`stampOf` hashes the password hash, the email, the TOTP secret's `created_at` and the sorted passkey
`credential_key`s. Every step after the user is known re-reads it (`openFlow`), and every write runs
under the user's row lock with `stampMatches` first (`completeLogin`'s `before` hook). The code row
also stores the stamp: a code mailed before the user's factors changed is void.

Example: carl passes his code, then adds a passkey in another browser; his flow's next post to `/login/password-new` sees a different stamp and ends at `/login`.

*Rejected:* storing only the password hash (as the old `__Host-idp_mfa` did). A new second factor
added meanwhile would then be skipped on the way to a new password.

Recovery codes are left out of the stamp: using one is itself a step of the flow and would otherwise
end the flow it completes.

### 3. Who may receive a `sign-in` code without Forgot

Only an active account with no first factor (`noFirstFactor`: no password, and no passkey that may
sign in alone), and only to: a verified address; an unverified one while `users.code_window_until` is
in the future; or the bootstrap address (`IDP_BOOTSTRAP_ADMIN_EMAIL`, compared case-insensitively). The
window is set to 7 days by `CreateUser`, by an email change, and by "Send sign-in".

*Rejected:* any unverified address. An administrator holding `write` could then set an address of
their own on any password-less account and take it over at any time later; the window limits that to
the moments an administrator acted, which the audit trail records.

### 4. Code storage and use

`mail_codes(id = flow id, user_id, purpose, email, code_hash, stamp, wrong, created_at, expires_at)`.
`code_hash` is HMAC-SHA-256 under the key derived for `idp/mail-code` (renamed from the unused
`idp/email-code`), over flow, user, purpose, address and code. A correct code is used by
`DELETE … WHERE id = ? AND code_hash = ?`; only the request that deleted the row proceeds. A wrong code
increments `wrong`; the fifth deletes the row.

Wrong entries are also counted by the in-memory throttle on the key "name as entered + client address"
(`code:<name>:<addr>`), as an account name is: not on the user and never on the TOTP count, so that
someone guessing codes cannot lock alice out of her second factor.

### 5. Send caps are in memory

`Throttle.RateAll` checks all keys and counts all only when every key admits: `sign-in` 1/minute and
5/day per user and client address, 20/day per user, 10/hour per client address; `confirm` 1/minute
and 10/day per user. A capped send logs "mail code not sent: send limit" (no code) and changes nothing
in the response.

*Rejected:* a table of sends. The caps reset on restart, which a single-binary homelab accepts; a
table would be one more thing to purge for a soft limit.

### 6. `confirm` is used now, not only by C1

The brief kept `confirm` for C1 (email change). Without it, an unverified address of a user who has a
password could never be verified, since the old verification link is gone and Forgot mails verified
addresses only. So the email-verification step uses a `confirm` code: after password (and second
factor), an unverified user lands on "Check your email". A passkey-alone flow is checked against
`passkey_sign_in` *before* the code is used, so a refused attempt does not burn the code.

### 7. Forgot is a POST

"Forgot your password?" is a form button posting to `/login/forgot` with the flow cookie, not a link:
a GET must not mail anyone. It is counted per client address (`stepPasswordReset`), recorded as
`user.password.reset.request {"via":"forgot"}` (kept for continuity of the audit trail) and mails in
the background so timing does not reveal the name.

### 8. The held factor comes before the write

After a `sign-in` code, a user with a second factor goes to `/login/mfa` with the flow marked
`via code`; a correct factor leads to `/login/password-new` instead of a session. The password is
written only in the same transaction that creates the session (`writePassword` inside
`completeLogin`'s `before`). The session's methods are those of the factors: `pwd` after a code alone,
`pwd otp mfa` after a code and a TOTP code.

*Rejected:* treating the mail code as a second factor (`amr` `otp`). A mailbox is not a factor the
user holds; the code only stands in for the password.

### 9. Mails without secrets

`welcome` (new user, bootstrap, "Send sign-in") names `/login` only; `signin-changed` follows every
password write; `code` carries the code in its body, never the subject (subjects show on lock screens).
No mail carries a link with a secret.

*Rejected:* one mail per send with "email me a link" as an option on the same form; masking the address
on the code page (`c***@example.org`) — it would confirm that the name exists.

### 10. Audit and statistics

New actions `signin.code.send {"purpose"}` (anonymous actor for `sign-in`, the user for `confirm`) and
`user.signin.mail {"username"}` (the administrator). A wrong code is `signin.failure` with step `code`;
the statistics metric `email_code` is renamed `code`. Old events keep `email_code`.

### 11. "Send sign-in" on the create page

The admin create page's mail toggle now calls `sign-in-mail` when the caller holds `credentials` on
the new user, as it did for the reset.

## Risks

- Reset and verification links mailed before the upgrade stop working (the upgrade note says so).
- The send caps reset on restart.
- Tests were written but not run (fast mode); golden pages for `code` and `password-new` were written
  by hand and need `-update`.
