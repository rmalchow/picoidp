## Why

The owner decided on 2026-12-05, after the security review in `findings/security.html`: a user may no
longer change their own email address in My profile; only an administrator changes it, in the admin
app.

The reason is finding **S1** of that review, "write on a user is account takeover: change the email,
then use the public reset". Two pieces of PicoIDP combine into it:

- The **self-service password reset** (`/password/forgot`, authentication spec "Password reset"): anyone
  may type a username or an email on the sign-in page, and the idp mails a link to `/password/reset` to
  the address stored for that user *now*. Whoever reads that mailbox can set a new password.
- The **email is an ordinary attribute**. Changing it needs `write` on the user — `write` being the ACL
  permission (an **ACL entry** is a row granting a principal — a user, a group or a folder — one
  permission on an object) that covers a user's attributes, as opposed to `credentials`, which covers
  sending a reset and removing second factors.

So whoever can change alice's email can redirect her reset link to themselves. The review found two
paths to that:

1. **The administrator path**: a delegate holding `write` on alice (e.g. a helpdesk role meant for
   fixing names) patches `PATCH /api/objects/{alice}` with `{"email": "mallory@evil.example"}`, then
   asks for a reset for `alice`.
2. **The self-service path**: a user who holds `write` on themselves — and every administrator whose
   entry covers their own user object does — can change their own email through `PATCH /api/me`
   (`backend/internal/web/me.go`, `patchMe`) with nothing but the **session cookie**: no current
   password, no **recent authentication** (the check, `recent()`, that the self-service API already
   demands before TOTP or passkeys change: a sign-in within the last 15 minutes, `recentAuth` in `me_mfa.go`). Changing the
   *password* in the same API demands the current password. So someone who borrows a signed-in browser
   for a minute changes the email, walks away, and later resets the password from anywhere: a borrowed
   session becomes a permanent takeover.

This change closes the second path's cheapest form — the self-service API, which is what a sign-in
session cookie alone reaches — by taking email out of what `/api/me` can change at all. It does not try
to close the first path: that is the follow-up change **`email-verification`**, which comes right after
this one. It adds an `email_verified` flag to every user, clears it on every email change (by an
administrator, too), and lets the self-service reset mail only verified addresses. Only with both
changes landed is S1 closed; after this one alone, an administrator's own session can still reach the
admin API and change the administrator's own email there (design, Decision 5).

## What Changes

- **Self-service API**: `PATCH /api/me` refuses with 403 (`forbidden`, field `email`) any request
  that would change the caller's email, whatever the caller holds — including `write` on themselves.
  A request carrying the current email unchanged stays harmless, as it is for every field today.
  `GET /api/me` never lists `email` among the caller's changeable fields (`editable`). Username is
  untouched: with `write` on themselves a user can still change it there.
- **Admin API**: unchanged. An administrator with `write` on a user changes that user's email through
  `PATCH /api/objects/{id}` as before, their own user object included; that is an administrator
  action, recorded in the audit log under their name as today.
- **Profile app** (`/profile/profile`): the email is always shown as text, with the hint "Only an
  administrator can change this." under it, not only while the form is being edited.
- **Docs**: the places that tell users they may change their email with `write` on themselves
  (`docs/users/overview.md`, `caveats-and-faq.md`, `signing-in.md`) say that only an administrator
  changes it.

**BREAKING** for anyone who granted users `write` on themselves so that they could keep their email
current in My profile: those users now ask an administrator. The entry still lets them change their
username.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `profile`: "Own profile" — email is never changeable through `/api/me` and never listed as
  changeable; new "Email in the profile app" — shown read-only with a hint.
- `access-control`: "Self-service profile" — a user's email is changed only through the admin API,
  under the `write` rule, the user's own included.

## Impact

- `backend/internal/web/me.go` (`patchMe`, `profileOf`), `backend/internal/web/me_test.go`,
  `backend/internal/web/admin_test.go` (an administrator changing their own email still works).
- `frontend/projects/profile/src/app/profile.ts`, a new `profile.spec.ts` beside it.
- `docs/users/overview.md`, `docs/users/caveats-and-faq.md`, `docs/users/signing-in.md`.
- No migration, no new endpoint, setting, permission or dependency. `access.CanUpdateUser` and
  `selfFields` (`backend/internal/access/check.go`) are unchanged.
