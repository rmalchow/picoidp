Written after the fact: implemented and tested in the working tree on `main` (after `9f2a9eb`),
uncommitted.

## 1. Store (design Decision 2)

- [x] 1.1 `backend/internal/directory/browse.go`: `AuditQuery{Object, Before, Since, Until, Limit}`; `occurred_at >= since` and `occurred_at < until` in UTC, each when set
- [x] 1.2 `backend/internal/directory/browse_test.go` on all three dialects: since inclusive, until exclusive, a range after the last event empty, unknown `before` still an error

## 2. Handler (Decisions 1, 3)

- [x] 2.1 `backend/internal/web/admin_objects.go` `audit`: `since`/`until` parsed as RFC 3339, 400 naming the parameter when malformed; `limit + 1` fetched, `next` only when more events follow
- [x] 2.2 `backend/internal/web/admin_test.go`: a future `since` lists nothing, `until=yesterday` is 400, a page exactly as long as the trail has `next: null`

## 3. Client

- [x] 3.1 `frontend/projects/admin/src/app/admin-api.ts`: `audit` sends `since`/`until` (the UI is `admin-ui-lists-and-forms`)

## 4. Verification

- [x] 4.1 `development/dev check` and `development/dev test` (SQLite, PostgreSQL, MariaDB) pass
- [x] 4.2 `npx openspec validate audit-time-range --strict` passes
- [ ] 4.3 Owner hand check in the browser — deferred: the owner had the change archived before this check (2026-12-04); it is done after the fact.
