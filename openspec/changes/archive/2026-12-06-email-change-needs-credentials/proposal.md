## Why

A user's email address is where the idp sends everything that can open the account: today the password
reset link, and, with the later changes of the sign-in rework (docs/proposals/rework-sign-in, §9
req. 18), the sign-in codes. Today changing another user's email needs only `write` on that user.

`write` and `credentials` are two of the eight ACL permissions (access-control). `write` is meant for
the everyday attributes (display name, expiry, enabling); `credentials` is the permission for the
things that touch how a user signs in (send a password reset, remove second factors). A delegate who
holds only `write` therefore cannot send dave a reset link, but can do the same thing in two steps:

| Step | Request | Allowed today? |
|---|---|---|
| 1 | dora, `write` on dave: `PATCH /api/objects/{dave}` `{"email": "dora@example.org"}` | yes |
| 2 | dora on the sign-in page: "Forgot your password?" for `dave` | the link goes to dora once she verifies the address |

So the line between `write` and `credentials` is not where it looks. This change puts the email on the
`credentials` side for every user but oneself, and tells the old address, so that dave learns of it even
when the change was allowed.

## What Changes

- Changing **another** user's email through the admin API needs `credentials` on that user, on top of
  `write` (which `delete` and `admin` imply as before). A user changing their own email through the
  admin API still needs only `write` on themselves. Creating a user with an email needs `create` on the
  folder, as before: a new user has no mail to redirect.
- After a successful email change, the **old** address gets a short notice ("the email address of your
  account "dave" on … was changed. This address no longer receives its mail."). The new address is
  not named in it. A refused change sends nothing.
- The admin app shows another user's email read-only, with the hint "Changing the email needs
  credentials on the user.", when the user's permissions lack `credentials`.
- Docs: `docs/users/permissions.md` and `docs/users/admin-app.md` say so.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `access-control`: the self-service rule names the extra `credentials` for another user's email.
- `admin-api`: the operation table gains the row.
- `admin-ui`: the email field without `credentials`.
- `authentication`: the notice to the old address (new requirement beside email delivery).

## Impact

- `backend/internal/access/check.go` (`CanUpdateUser`), `backend/internal/web/admin_objects.go`
  (`patchObject` sends the notice), `backend/internal/auth/signup.go` (`SendEmailChanged`),
  `backend/internal/mail` (template `email-changed`).
- `frontend/projects/admin/src/app/user-attrs.ts`.
- No migration, no setting, no new endpoint.
