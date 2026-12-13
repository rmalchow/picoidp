## Why

`GET /api/policy`, the sign-in setting, may be read by anyone holding `read` on the root folder. Every
member of a group holds that: membership gives `read` on the group, and reading an object includes
reading the folders above it, the root among them (access-control "Member reads its group"). The answer
also carried `enrolment`, how many enabled users hold an authenticator app, a passkey, both or neither.

Those counts are statistics about the user base, and the sign-in statistics (`/api/statistics`) are for
instance administrators only (`admin` held recursively on the root folder). The security review
(finding X-05) called the combination inconsistent: a plain member who enters the admin app learns how
many accounts have no second factor at all.

## What Changes

- `enrolment` is given only to a caller who may read the sign-in statistics; to anyone else it is `null`.
- The rest of the answer stays readable as before: whether a second factor and the mail code are on can
  be seen by anyone who signs in.

The admin app needs no change. It uses the counts only for the note "N users would need to add another
factor" while the sign-in setting is edited, and shows nothing when there is nothing to count. Editing
needs `write` on the root, not `admin`, so an editor holding `write` but not `admin` now edits without
that note; the note is a courtesy, and the counts behind it are exactly what this change keeps to
administrators.

## Impact

- `backend/internal/web/admin_policy.go`, test in `admin_policy_test.go`; the TS type in
  `frontend/projects/admin/src/app/admin-api.ts`.
- Spec `admin-api`, requirement "Sign-in policy administration".
