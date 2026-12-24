# Only admins change a username

A user's **username** is the name they sign in with (`alice`). Until now a user who holds `write` on their own account
could change it from My profile: the profile app showed the username as an input, `GET /api/me` listed it among the
fields the caller may change, and `PATCH /api/me` accepted it. The owner wants the username fixed for the user and
changed only by an administrator.

## What changes, with a worked example

Take `alice`, who signs in as `alice`, holds nothing on herself beyond the default `write` every user has on their own
account, and has no `admin` grant (`admin` is the permission that lets a holder change everything on an object, see
access-control).

| Who acts | Action today | After this change |
| --- | --- | --- |
| `alice` on My profile | username is an input; `PATCH /api/me` with a new username succeeds | username is text; the same `PATCH` is refused with 403 |
| `alice` through `GET /api/me` | `editable` lists `username` | `editable` does not list `username` |
| an admin on `alice` in the admin app (`admin` on `alice`) | username is an input | unchanged: an input, and the change is allowed |
| `dora`, `write` but no `admin`, on `alice` in the admin app | username is an input; the change succeeds | username is text; a changed username is refused |

Her display name, given name, family name, email (admin API only, as before) and picture keep their rules.

## Decision: `admin` decides, not `write`

- The check is `admin` on the user, not `write`. Every user holds `write` on their own account by default, so a `write`
  check would keep the self-service change this proposal removes.
- `admin` is already the permission that the access model reserves for the broadest rights on an object (it includes
  `write`, `credentials` and `acl`), so "only admins" maps onto a permission the system already has. No new permission
  and no new table.

## Rejected

- **A new "change username" permission.** It would add a permission, a grant and a UI for one field. The owner asked for
  admins only, which an existing permission already expresses.
- **Keeping the username editable for `write` holders and only hiding it on My profile.** The API would still accept
  the change from My profile through a user's own token. The rule belongs in the access check, so the profile app and
  the API agree.
- **Making the username immutable everywhere (no admin change).** Not asked for: admins still need to correct a
  mistyped name, which the admin app already allows.

## Affected components

- `backend/internal/access/check.go`: `CanUpdateUser` requires `admin` on the user when the patch carries a username.
- `backend/internal/web/me.go`: `profileOf` no longer lists `username` as editable for a caller with only `write`.
- `frontend/projects/profile`: no code change; the username is absent from `editable`, so the page shows it as text with
  the existing "Only an administrator can change this." hint.
- `frontend/projects/admin`: the object's Details show the username as an input only with `admin` on the object.

## Deployments

None: the change ships with the next build of the binary. Existing data is unchanged.
