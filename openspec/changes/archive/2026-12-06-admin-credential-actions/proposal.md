## Why

Until now an administrator who learnt that alice's password had leaked had two tools, both blunt:
**disable** the account (alice is locked out too) or press **Send sign-in** (which mails alice where to
sign in but leaves the leaked password working). Nothing removed the password itself. And the one
credential action that did exist, **Remove second factors** (`DELETE /api/users/{id}/mfa`), deleted
alice's authenticator app and passkeys but left every session and application sign-in running, so a
thief who was already signed in stayed signed in, and alice was never told.

The shaping proposal (docs/proposals/rework-sign-in, §4 "Other people", §9 req. 15 and 18) settles both:
an administrator holding `credentials` on a user can delete that user's password, remove their second
factors and send them a sign-in, and every such change of a credential ends the user's sessions and
offline sign-ins and mails the user.

## What Changes

**Delete password.** A new endpoint `DELETE /api/users/{id}/password`:

| Who | Target | Answer |
|---|---|---|
| carol, `credentials` on alice | alice, who has a password | 204; alice's password is gone |
| dora, only `write` on alice | alice | 403 |
| admin | admin (herself) | 409 `own_password` |
| carol | alice again, now without a password | 409 `no_password` |

After the 204, in the same transaction: every session of alice ends (there is no "keep" session, the
caller is someone else), every application sign-in alice made with `offline_access` is revoked (its
refresh token answers `invalid_grant`), alice's pending mail codes end, and alice's **code window** opens
for 7 days. The code window (introduced by sign-in-by-code) is `users.code_window_until`: until then an
*unverified* address may receive sign-in codes. So when alice types her name next time and has no
passkey that may sign in alone, she gets "Check your email", takes the code and chooses a new password
(sign-in-by-code's path). The event is `user.password.remove`, with carol as actor. After the commit
alice is mailed "Your sign-in settings changed".

Never one's own password: an administrator who deletes her own password ends her own session and may
be unable to get back in. Self-deletion is a non-goal of the proposal.

**Remove second factors** keeps its endpoint and its audit (one removal event per factor, the
administrator as actor), and now also ends the user's sessions and offline sign-ins and mails the user.
A user without any factor is left alone: no mail.

**Send sign-in** stays as sign-in-by-code built it: `credentials`, opens the 7-day window, mails the
welcome text. It changes no credential, so it ends nothing and sends no second "settings changed" mail
(see design.md).

**Admin user page.** The old "Second factor" section and the "Sign-in" section merge into one Sign-in
section, one row each, after the proposal's sketch:

```
Sign-in
  Email            dave@example.org  [unverified]  codes until 12-13
  Password         [set]                                  Delete password…
  Second factors   [TOTP] [Passkey]  Authenticator app (TOTP) and 1 passkey.   Remove…
  Send sign-in     "Sign in at …", no code; reopens the 7-day window.          Send
```

"Delete password…" is a short inline confirmation ("Delete the password of dave? Their sessions end and
they are told by mail."), offered only with `credentials`, only when a password is set, never on the
caller's own user. To show the rows, the admin API's user object gains `has_password` and
`code_window_until`.

## Capabilities

### Modified Capabilities

- `admin-api`: User credentials over the API (password deletion; removal ends sessions), Operation
  permissions (the row for deleting a password).
- `admin-ui`: Permission-driven actions and Attribute display (the Sign-in section).
- `authentication`: Password set ends other sign-ins becomes "Credential changes end other sign-ins";
  Password writes audited covers the removal.

## Impact

- backend: `auth/admin.go` (new: `DeletePassword`, `RemoveSecondFactors` moved and extended,
  `WithPassword`), `auth/signin.go` (`endOthers` split out of `writePassword`), `web/admin_creds.go`,
  `web/admin.go` (route, `has_password`, `code_window_until`).
- admin app: `user-attrs.ts`, `admin-api.ts`.
- docs: `docs/users/admin-app.md`, `docs/users/audit-log.md`.
- No migration, no setting.
