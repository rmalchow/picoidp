Paths are under `frontend/projects/` unless written out. UI only.

## 1. Renew in place

- [x] 1.1 `admin/src/app/relations.ts`: Renew form in an edit row below its row (one at a time), focus on open, Cancel/Escape/done return the focus to the row's Renew button or the filter field, row errors inside the edit row

## 2. Docs and spec

- [x] 2.1 `docs/users/admin-app.md`: where Renew opens
- [x] 2.2 Spec delta `admin-ui`; `npx openspec validate inline-renew --strict`

## 3. Checks

- [ ] 3.1 `development/dev ui-check` — deferred to the round's final combined checks (2026-12-05)
- [ ] 3.2 By the owner, in the browser: Renew on a member and on a membership opens below the row, switching rows, Escape/Cancel/Renew return the focus, renew under "Expiring only" — deferred: archived before this check (2026-12-05)
