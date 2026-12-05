Paths are under `backend/` or `frontend/projects/` unless written out. Store tests run on SQLite,
PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Directory (design Decisions 2, 4, 5)

- [x] 1.1 `internal/directory/search.go`: `FindQuery.Parent *uuid.UUID` ("direct children of"), applied in `filtered()`: `parent_id = ?` for folders, `folder_id = ?` for the other kinds; doc comment updated
- [x] 1.2 `internal/directory/browse.go`: `Service.Children(ctx, folderID, q FindQuery) (Page, error)` replacing `List`: sets `Parent` and `Inactive`; locates the cursor's kind (`Locate`; not found or the admin client → `ErrUnknownCursor`); walks `kinds` with `Find` as in Decision 4 (counted only before the cursor's kind and once the page is full; `After` only for the cursor's kind); `next` the last item's id when more follow; `List` removed; the older unpaged `Children` (folders.go, dev seed only) renamed `SubFolders` (Decision 4)
- [x] 1.3 `internal/directory/browse_test.go`: the root listing through `Children` (unscoped); paging with `limit=2` across folders, users and a group (the Decision 2 table: items, `next`, `total` 6 on every page); exactly full last page has `next` nil; a disabled and an awaiting user are listed; `After` naming an object of another folder, a deleted object, the admin client → `ErrUnknownCursor`; a scope holding one sub-folder of a folder with other children lists that one with total 1; an insert before the cursor between pages shifts nothing
- [x] 1.4 `internal/access/store_test.go`, the other callers of `List`: the read-upwards test ("Folder contents stay filtered") lists root, `staff` and `staff/eng` through `Children` with dora's `Scope(…, Read)` and asserts the same readable set (`staff`, `staff/eng`, `eng-admins`) and that Effective gives each `read` (the Scope/Effective guard of Decision 3); the `consistent` helper walks the tree with `Children` unscoped (`Unscoped: true`, `Limit: 200`, following `Next`)

## 2. Admin API (Decisions 1, 3, 6)

- [x] 2.1 `internal/web/admin_members.go`: `pageParams(w, r) (*uuid.UUID, int, bool)` parsing `after` (uuid) and `limit` (1–200, default `searchLimit`), 400 naming the parameter; `memberQuery` uses it
- [x] 2.2 `internal/web/admin_objects.go` `children`: `pageParams`, `h.access.Scope(…, access.Read)`, `h.dir.Children`; `ErrUnknownCursor` → 400 naming `after`; render with `Effective` on the page's paths and `objectsJSON` (no second filter); answer `{items, next, total}`; `readable()` in `internal/web/admin.go`, left without a caller, removed
- [x] 2.3 `internal/web/admin_test.go`: existing children assertions adapted to the new answer; carol's `apps` and bob's `staff` (300 unreadable users added) give one entry or none with `next` null and the right `total`; `limit=2` paging; `limit=0`, `limit=201`, `limit=x`, `after=x` → 400 naming the parameter; `after` naming an unreadable object or an object in another folder → 400 naming `after`; default page of 50 with `next` and total 60 for a folder of 60 users; a disabled and an awaiting user are listed; the existing children assertions at `admin_test.go` (carol on `staff/engineering`, `apps`, the per-folder table, the secret-free and `email_verified` checks) read `items` from the new answer

## 3. Admin app (Decisions 7, 8)

- [x] 3.1 `admin/src/app/admin-api.ts`: `children(id, after?, limit?)` returns `Page<DirObject>` (params like `members`)
- [x] 3.2 `admin/src/app/folder-attrs.ts`: the `Paging` fetch calls `api.children(id, cursor, limit)`; `pageOf` removed; `folder-attrs.spec.ts`: `pageOf` test removed, the children list test feeds a `Page`, a second page is fetched with the first page's `next`
- [x] 3.3 `admin/src/app/tree-store.ts` `load`: requests pages until one holds a non-folder or `next` is null, caches the folders only; `tree-store.spec.ts`: one request when the first page ends in a user, a second request when the first page is all folders with a `next`, users never cached
- [x] 3.4 Mocks of `children` in `picker.spec.ts`, `folder-field.spec.ts` and `create-page.spec.ts` return a `Page` (`{ items: [], next: null, total: 0 }`)
- [x] 3.5 `folder-attrs.spec.ts`: the Large folder scenario: the first request carries `limit` 25 and no `after`, and the foot shows "1–25 of 60" from the server's `total`; `tree-store.spec.ts`: the Many sub-folders scenario (a page of 50 folders with `next`, then 10 folders and 40 users) caches 60 folders after two requests

## 4. Docs

- [x] 4.1 `deployment/README.md`, upgrade notes (after "Upgrading to email verification"): "Upgrading to paged folder listings" (no migration): `GET /api/folders/{id}/children` answers 50 children with `next` and `total` by default; a script reading the whole folder must follow `next`
- [x] 4.2 `docs/users/admin-app.md`: check the folder page text still holds (it pages as before); no change expected — checked, "Lists come in pages of 10, 25 (default), 50 or 100" still holds, unchanged

## 5. Checks

- [x] 5.1 `development/dev check` passes
- [x] 5.2 `development/dev test` passes (store tests on all three databases)
- [x] 5.3 `development/dev ui-check` passes
- [x] 5.4 `npx openspec validate folder-children-pagination --strict` passes
- [ ] 5.5 Owner hand check in the browser: a folder with more than 25 children pages forward and back; the folder tree in the Move dialog shows every sub-folder of a large folder — deferred: archived before this check (2026-12-05); it is done after the fact.
