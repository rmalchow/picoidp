Paths are under `backend/` or `frontend/projects/admin/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Backend (design Decisions 1, 2, 4)

- [x] 1.1 `internal/auth/passkeys.go`: `Factors{TOTP bool; Passkeys int}` with `Any()`; `SecondFactors` returns `map[uuid.UUID]Factors` (TOTP user ids; passkeys counted with `GROUP BY user_id`)
- [x] 1.2 `internal/web/admin.go` `objectsJSON`: `second_factor` from `Any()`, `factors` as `{"totp", "passkeys"}` on every user object; `refsJSON`: `factors` on the user references the caller can read
- [x] 1.3 Tests: `internal/auth` (all three databases) `SecondFactors` for a user with TOTP and two passkeys, one with a passkey only, one with none; the existing caller in `internal/auth/admin_test.go` adapted; `internal/web/admin_test.go`: the existing `second_factor` assertion extended with `factors`, `GET /api/objects/{id}`, a children listing and `GET /api/groups/{id}/members` carry `factors` for a reader without `credentials`, an unreadable member reference carries none, and no answer contains a passkey's name or id (TOTP row inserted with raw SQL, as `totpSecret` is unexported; passkeys through `auth.Passkey`)

## 2. Admin app (Decision 5)

- [x] 2.1 `admin-api.ts`: `factors: { totp: boolean; passkeys: number }` required on `UserObj`, optional on `Ref`; typed fixtures (`attr-form.spec.ts`, `object-actions.spec.ts`, others) updated
- [x] 2.2 `rules.ts`: `factorPills(o)`; `factorWords(o)` for the Second factor section's sentence
- [x] 2.3 `object-pane.ts`: factor pills after the 2FA pill; `user-attrs.ts`: pills and sentence in the Second factor section; `object-list.ts`: neutral factor pills in a user row's Status column; `relations.ts`: neutral factor pills in a member row
- [x] 2.4 Tests: `rules.spec.ts` (`factorPills`, `factorWords` for TOTP only, one passkey, TOTP and two passkeys, none, absent); `object-list.spec.ts` (a user row shows TOTP and Passkey ×2); `relations.spec.ts` (a member row shows them)

## 3. Docs

- [x] 3.1 `docs/users/example-setups.md` § 5: the gap replaced by where to look (the group's Members list, the user's page), and that a "Passkey" pill means "registered", not "will meet Require passkey" under every passkey level; `docs/users/admin-app.md`: the Users list description and the Second factor section; `docs/users/concepts.md`: "Password, second factors" row (kinds and count visible, never the factors themselves); `docs/users/permissions.md`: the `read` row; `docs/users/caveats-and-faq.md`: Require passkey on the default — check the marks first

## 4. Checks

- [x] 4.1 `development/dev check` passes
- [x] 4.2 `development/dev test` passes (store tests on all three databases)
- [x] 4.3 `development/dev ui-check` passes
- [x] 4.4 `npx openspec validate user-factor-status --strict` passes
- [ ] 4.5 Owner hand check in the browser (a user with TOTP and passkeys: header, section, Users list, a group's Members list) — deferred to the owner
