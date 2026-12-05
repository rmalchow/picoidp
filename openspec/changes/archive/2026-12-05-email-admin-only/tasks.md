Paths are under `backend/` or `frontend/projects/profile/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Backend (design Decisions 1-4)

- [x] 1.1 `internal/web/me.go` `patchMe`: after building the `UserPatch` (the `same(...)` step), answer 403 `forbidden` with field `email` and message "only an administrator can change your email" when `p.Email != nil`, before `CanUpdateUser`; nothing else in the handler changes
- [x] 1.2 `internal/web/me.go` `profileOf`: with `write` on themselves, append only `"username"` to `Editable`
- [x] 1.3 `internal/web/me_test.go`: the "email with write" case becomes a refusal (403, `field` `email`, email unchanged in the store, no `user.update` event for it); `GET /api/me` with `write` on herself lists `username` and not `email`; the whole-form round trip with the current email still answers 200; an email differing only in case is refused like any change; the username change with `write` still works
- [x] 1.4 `internal/web/admin_test.go`: a user holding `write` on their own user object changes their own email with `PATCH /api/objects/{id}` using the same session that `/api/me` refuses (200, stored, `user.update` event with them as actor); `access.CanUpdateUser` and its tests stay untouched

## 2. Profile app (Decision 6)

- [x] 2.1 `profile.ts`: drop `editing() &&` from the hint condition, so "Only an administrator can change this." shows under every field not in `editable`, in and out of edit mode (Decision 6); no email-specific code; input still driven by `editable`; the component's doc comment updated
- [x] 2.2 `profile.spec.ts` (new): with `editable` containing `username` but not `email`, in edit mode the username is an input, the email is text with the hint, and no email input exists; outside edit mode the email's hint is shown; with `editable` holding only the names, the username carries the hint as well

## 3. Docs

- [x] 3.1 `docs/users/overview.md` (limits list), `docs/users/caveats-and-faq.md` ("Users hold nothing on themselves" and "Can I change my email address or username?"), `docs/users/signing-in.md` (Profile section: hint now shown at all times), `docs/users/permissions.md` ("A user does not hold `read` or `write` on their own account"): My profile never changes the email; it is changed in the admin app by someone holding `write` on the user, which with `write` on oneself includes the user; `write` on oneself still allows the username in My profile
- [x] 3.2 `docs/admin/security.md` (the `write`-on-self warning and the checklist item): still true, reworded to say the address is claimed through the admin app, and that `email-verification` is what removes the reset risk

## 4. Checks

- [x] 4.1 `development/dev check` passes
- [x] 4.2 `development/dev test` passes (store tests on all three databases)
- [x] 4.3 `development/dev ui-check` passes
- [x] 4.4 `npx openspec validate email-admin-only --strict` passes
- [ ] 4.5 Owner hand check in the browser (My profile as a user holding `write` on herself: email read-only with the hint, username editable) — deferred: archived before this check (2026-12-05); it is done after the fact.
