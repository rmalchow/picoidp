## Why

Today a new password needs 6 characters and nothing else: `123456`, `alice1`, or the user's own email
address are all accepted. And the rule is only told after the mistake: the reset page says "At least 6
characters." but the sign-up form and My profile say nothing until the server refuses.

The sign-in rework (docs/proposals/rework-sign-in, §6 "Words" and §9 req. 19) settles the rules: at
least 8 characters, and not the name or the email; shown before typing; no list of common passwords.

## What Changes

- **The rule.** A new password is 8 to 1024 characters long (it was 6 to 1024) and must not equal, in
  any mix of case, the user's username, their email, or the email's local part (the part before `@`).
  Examples for alice with the email `Alice.Smith@example.org`:

  | New password | Answer |
  |---|---|
  | `horse12` (7 characters) | refused: "The password must be at least 8 characters long." |
  | `alice.smith` | refused: "The password must not be your name or email." |
  | `ALICE.SMITH@example.org` | refused, same message |
  | `correct horse` | accepted |

  "In any mix of case" means: both sides are brought to Unicode NFC (the composed form, so an `é` typed
  as `e` plus a combining accent equals the single character `é`) and then case-folded, exactly as the
  directory already does for unique usernames (`db.Key`).
- **Every path.** The three places that set a password today all call the same check: the reset /
  set-password link (`/password/reset`), self sign-up (`/signup`), and My profile's password change
  (`POST /api/me/password`). The administrator never sets a password, so the admin API has no path.
- **Before typing.** The reset page, the sign-up form and My profile's password form state the rule as
  one line, "At least 8 characters. Not your name or email.", and the browser's `minlength` is 8.
- **Existing passwords keep working.** Only a new password is checked; signing in compares hashes and
  never applies the rule. A user with a 6-character password signs in as before until they change it.
- **No common-password list** (rejected below).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `authentication`: "Password storage" carries the rule, its scope and "shown before typing".
- `profile`: "Password change" shows the rule beside the new password.

## Impact

- `backend/internal/auth/password.go` (`CheckNew(pw, username, email)`, `MinPasswordLen` 8), its three
  callers (`service.go` `ChangePassword`, `resets.go` `ResetPassword`, `signup.go` `RequestSignUp`).
- Templates `reset.html`, `signup.html`, `static/idp.css` (`.field-hint`), golden `reset.html`.
- `frontend/projects/profile/src/app/security.ts`.
- Docs: `docs/users/signing-in.md`, `docs/users/self-sign-up.md`, `docs/admin/configuration.md`.
