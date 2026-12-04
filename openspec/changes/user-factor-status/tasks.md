Paths are under `backend/` or `frontend/projects/admin/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Backend (design Decisions 1, 2, 4)

- [ ] 1.1 `internal/auth/passkeys.go`: `Factors{TOTP bool; Passkeys int}` with `Any()`; `SecondFactors` returns `map[uuid.UUID]Factors` (TOTP user ids; passkeys counted with `GROUP BY user_id`)
- [ ] 1.2 `internal/web/admin.go` `objectsJSON`: `second_factor` from `Any()`, `factors` as `{"totp", "passkeys"}` on every user object
- [ ] 1.3 Tests: `internal/auth` (all three databases) `SecondFactors` for a user with TOTP and two passkeys, one with a passkey only, one with none; `internal/web/admin_test.go`: `GET /api/objects/{id}` and a children listing carry `factors` for a reader without `credentials`, and the user object has no passkey name or id anywhere

## 2. Admin app (Decision 5)

- [ ] 2.1 `admin-api.ts`: `factors?: { totp: boolean; passkeys: number }` on `UserObj` and on `Ref`
- [ ] 2.2 `rules.ts`: `factorPills(o)`; `factorWords(o)` for the Second factor section's sentence
- [ ] 2.3 `object-pane.ts`: factor pills after the 2FA pill; `user-attrs.ts`: pills and sentence in the Second factor section; `object-list.ts`: muted factor pills in a user row's Status column
- [ ] 2.4 Tests: `rules.spec.ts` (`factorPills`, `factorWords` for TOTP only, one passkey, TOTP and two passkeys, none, absent); `object-list.spec.ts` (a user row shows TOTP and Passkey ×2)

## 3. Docs

- [ ] 3.1 `docs/users/example-setups.md` § 5: the gap replaced by where to look (the Users list or the user's page); `docs/users/admin-app.md`: the Second factor section and the list; `docs/users/concepts.md`: "Password, second factors" row (kinds and count visible, never the factors themselves)

## 4. Checks

- [ ] 4.1 `development/dev check` passes
- [ ] 4.2 `development/dev test` passes (store tests on all three databases)
- [ ] 4.3 `development/dev ui-check` passes
- [ ] 4.4 `npx openspec validate user-factor-status --strict` passes
- [ ] 4.5 Owner hand check in the browser (a user with TOTP and passkeys: header, section, Users list) — deferred to the owner
