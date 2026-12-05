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

This change takes email out of what `/api/me` can change at all, so My profile is no longer a place
where an address changes. It is honest to say how little that alone does against the borrowed-browser
attack above (design, Decision 5, worked through there):

- Everyone who could change their email through `/api/me` held `write` on themselves. Holding any ACL
  entry makes a user an **admin-API caller** (the JSON API under the rest of `/api` behind the admin
  app), and `write` on yourself is such an entry. In the default **one-host layout** (`IDP_ADMIN_URL`
  unset) the admin API accepts the very same idp session cookie as `/api/me`; on a **separate admin
  host** (`IDP_ADMIN_URL` set) opening `/admin` signs in silently through `/oauth2/authorize` with that
  same idp session. So whoever borrows alice's browser can still send
  `PATCH /api/objects/{alice}` `{"email": …}` — the owner decided that an administrator editing their
  own user object stays allowed, and alice-with-`write`-on-herself is, for the admin API, such an
  administrator.
- The one case this change does shut: a session that does **not** meet the default **sign-in policy**
  (the rule set saying which methods a sign-in must use, e.g. password plus a second factor; admin-api
  spec, "Caller") is refused by the admin API but accepted by `/api/me`. Such a session — e.g.
  password only where the default policy demands a second factor — could change the email before and
  cannot now.

What actually closes S1 is the follow-up change **`email-verification`**, which comes right after this
one. It adds an `email_verified` flag to every user, clears it on every email change (by an
administrator, too), and lets the self-service reset mail only verified addresses. With it, changing an
address — through whichever API — no longer redirects the reset link. This change prepares for it by
leaving exactly one API that changes an address, the admin API, so `email-verification` has one caller
to reason about and the profile app no longer suggests that users manage the address themselves.
(Related, also for `email-verification`, not touched here: the ID token's `email_verified` claim is
today always `true`, `backend/internal/oidc/claims.go`.)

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
  administrator can change this." under it at all times; the hint now shows outside edit mode for every
  read-only field, not only while the form is being edited (design, Decision 6).
- **Docs**: the places that tell users they may change their email in My profile with `write` on
  themselves (`docs/users/overview.md`, `caveats-and-faq.md`, `signing-in.md`, `permissions.md`) say
  that My profile never changes it and the address is changed in the admin app; `docs/admin/security.md`
  keeps its warning that `write` on oneself lets a user claim any address, now naming the admin app as
  the way.

**BREAKING** for anyone who granted users `write` on themselves so that they could keep their email
current in My profile: My profile no longer offers it. The entry still lets them change their username
there, and — being an ACL entry — still lets them change their own email in the admin app.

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
- `docs/users/overview.md`, `docs/users/caveats-and-faq.md`, `docs/users/signing-in.md`,
  `docs/users/permissions.md`, `docs/admin/security.md`.
- No migration, no new endpoint, setting, permission or dependency. `access.CanUpdateUser` and
  `selfFields` (`backend/internal/access/check.go`) are unchanged.
