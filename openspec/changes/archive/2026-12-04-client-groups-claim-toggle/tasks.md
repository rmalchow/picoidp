Written after the fact: implemented and tested in the working tree on `main` (after `9f2a9eb`),
uncommitted. Archive after `admin-ui-lists-and-forms` (both modify admin-ui "Client editor").

## 1. Migration (design Decision 3)

- [x] 1.1 `backend/migrations/{sqlite,postgres,mysql}/00013_send_groups.sql`: add `send_groups` (boolean, not null, default true), drop `groups_claim`; MariaDB with `IF [NOT] EXISTS`

## 2. Store and claim (Decisions 1, 2)

- [x] 2.1 `backend/internal/directory/clients.go`: `SendGroups` in model, `ClientInput` (`*bool`, nil true), `ClientPatch`, column list and audit attributes; the `groups_claim` validation removed; a change recorded in the audit event
- [x] 2.2 `backend/internal/oidc/claims.go`: the `groups` claim only with the scope and `SendGroups`, always the listed groups; `oidc.go` admin client with `SendGroups: true`
- [x] 2.3 Tests: `internal/directory/store_test.go` (default on), `internal/oidc/store_test.go` (path format with listed groups only, no claim when off, on again)

## 3. Admin API

- [x] 3.1 `backend/internal/web/admin_objects.go` and `admin.go`: `send_groups` in client JSON on GET, POST, PATCH

## 4. Admin app (Decision 4)

- [x] 4.1 `frontend/projects/admin/src/app/admin-api.ts`: `send_groups: boolean`
- [x] 4.2 `attr-form.ts`: `pair`/`paired` (a select beside a toggle in one cell), `disabled` per form state; `fields.ts`: "Groups claim" with the toggle "Send" and the format beside it, disabled while off
- [x] 4.3 Vitest: `attr-form.spec.ts` (one cell, format disabled then enabled by the toggle), `client-editor.spec.ts` fixture

## 5. Docs

- [x] 5.1 `deployment/README.md`: upgrade note for migration 00013 (clients that had `all` get only their listed groups)

## 6. Verification

- [x] 6.1 `development/dev check`, `development/dev test` (SQLite, PostgreSQL, MariaDB) and `development/dev ui-check` pass
- [x] 6.2 `npx openspec validate client-groups-claim-toggle --strict` passes
- [ ] 6.3 Owner hand check in the browser — deferred: the owner had the change archived before this check (2026-12-04); it is done after the fact.
