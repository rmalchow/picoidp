## Why

The owner asked on 2026-12-04: add "TOTP" / "Passkey" status in the user.

Today the admin app knows one bit about a user's **second factors** (the things a user proves besides
the password: an authenticator app generating **TOTP** codes — time-based one-time passwords, the
six-digit codes that change every 30 seconds — and **passkeys**, WebAuthn credentials held by a phone,
a laptop or a security key). The admin API returns `"second_factor": true` when the user has either
(`backend/internal/web/admin.go`, `objectsJSON`), and the user's page shows a "2FA" pill beside the
name and "A second factor is enrolled: an authenticator app (TOTP) or passkeys." in the Second factor
section (`frontend/projects/admin/src/app/object-pane.ts`, `user-attrs.ts`).

That one bit is not enough since the `sign-in-policy` change: a client may **require a passkey**
(design of that change: an authenticator app no longer satisfies it). Before an administrator switches
that on for `finance-tool`, they must know whether walter and xena have passkeys, and the docs say so
plainly as a gap (`docs/users/example-setups.md`, § 5): "The admin app shows a "2FA" mark for users with
any second factor, but it does not distinguish passkeys from authenticator apps; ask them."

## What Changes

- **Admin API**: a user object carries `"factors": {"totp": true, "passkeys": 2}` beside the existing
  `second_factor`: whether the user has a TOTP secret, and how many passkeys. Wherever a user object
  is returned (object, children, search, write answers, session roots), and on user references the
  caller can read (a group's members), to whoever may read the user — the same audience that already
  sees `second_factor` and the user's audit trail, which records factor changes. No passkey names, ids,
  dates or public keys; no recovery-code count (design Decisions 2 and 3).
- **Admin app, user page**: beside the existing "2FA"/"No 2FA" pill, one pill per factor kind:
  "TOTP", "Passkey" or "Passkey ×2". The Second factor section states the same in words ("Authenticator
  app (TOTP) and 2 passkeys.") instead of "an authenticator app (TOTP) or passkeys".
- **Admin app, lists**: the same pills, neutral, in the Users list's Status column (the data is already
  in the list answer) and in a group's Members list, which is where an administrator checks the
  members of the group a client admits before requiring passkeys.
- Docs: the gap in `docs/users/example-setups.md` closed; `docs/users/admin-app.md` and
  `docs/users/concepts.md` describe what an administrator sees.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-api`: "Browsing" — a user is returned with whether it has a TOTP secret and how many passkeys;
  "Memberships over the API" — a readable member carries the same.
- `admin-ui`: "Attribute display" — the second factor shown per kind; "Object lists" — the Users list
  shows a user's factors; "Members and memberships" — a member shows them.

## Impact

- `backend/internal/auth/passkeys.go` (`SecondFactors` returns per-kind counts),
  `backend/internal/web/admin.go` (`objectsJSON`), tests in `internal/auth` and `internal/web`.
- `frontend/projects/admin/src/app/admin-api.ts`, `rules.ts` (one helper naming the pills),
  `object-pane.ts`, `user-attrs.ts`, `object-list.ts`, `relations.ts`, and their specs.
- `docs/users/example-setups.md`, `docs/users/admin-app.md`, `docs/users/concepts.md`,
  `docs/users/permissions.md`, `docs/users/caveats-and-faq.md`.
- No migration, no new endpoint, no new permission, no new dependency. Object pages: still two factor
  queries per page (the passkey one becomes a `GROUP BY`); reference answers (`refsJSON`): two more.
