Paths are under `backend/` or `frontend/projects/` unless written out. Store tests run on SQLite,
PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Directory (design Decisions 2, 4, 5)

- [ ] 1.1 `internal/directory/search.go`: `FindQuery.Parent *uuid.UUID` ("direct children of"), applied in `filtered()`: `parent_id = ?` for folders, `folder_id = ?` for the other kinds; doc comment updated
- [ ] 1.2 `internal/directory/browse.go`: `Service.Children(ctx, folderID, q FindQuery) (Page, error)` replacing `List`: sets `Parent` and `Inactive`; locates the cursor's kind (`Locate`; not found or the admin client → `ErrUnknownCursor`); walks `kinds` with `Find` as in Decision 4 (counted only before the cursor's kind and once the page is full; `After` only for the cursor's kind); `next` the last item's id when more follow; `List` removed
- [ ] 1.3 `internal/directory/browse_test.go`: the root listing through `Children` (unscoped); paging with `limit=2` across folders, users and a group (the Decision 2 table: items, `next`, `total` 6 on every page); exactly full last page has `next` nil; a disabled and an awaiting user are listed; `After` naming an object of another folder, a deleted object, the admin client → `ErrUnknownCursor`; a scope holding one sub-folder of a folder with other children lists that one with total 1; an insert before the cursor between pages shifts nothing

## 2. Admin API (Decisions 1, 3, 6)

- [ ] 2.1 `internal/web/admin_members.go`: `pageParams(w, r) (*uuid.UUID, int, bool)` parsing `after` (uuid) and `limit` (1–200, default `searchLimit`), 400 naming the parameter; `memberQuery` uses it
- [ ] 2.2 `internal/web/admin_objects.go` `children`: `pageParams`, `h.access.Scope(…, access.Read)`, `h.dir.Children`; `ErrUnknownCursor` → 400 naming `after`; render with `Effective` on the page's paths and `objectsJSON` (no second filter); answer `{items, next, total}`
- [ ] 2.3 `internal/web/admin_test.go`: existing children assertions adapted to the new answer; carol's `apps` and bob's `staff` (300 unreadable users added) give one entry or none with `next` null and the right `total`; `limit=2` paging; `limit=0`, `limit=201`, `limit=x`, `after=x` → 400 naming the parameter; `after` naming an unreadable object or an object in another folder → 400 naming `after`; default page of 50 with `next` for a folder of 60 users

## 3. Admin app (Decisions 7, 8)

- [ ] 3.1 `admin/src/app/admin-api.ts`: `children(id, after?, limit?)` returns `Page<DirObject>` (params like `members`)
- [ ] 3.2 `admin/src/app/folder-attrs.ts`: the `Paging` fetch calls `api.children(id, cursor, limit)`; `pageOf` removed; `folder-attrs.spec.ts`: `pageOf` test removed, the children list test feeds a `Page`, a second page is fetched with the first page's `next`
- [ ] 3.3 `admin/src/app/tree-store.ts` `load`: requests pages until one holds a non-folder or `next` is null, caches the folders only; `tree-store.spec.ts`: one request when the first page ends in a user, a second request when the first page is all folders with a `next`, users never cached
- [ ] 3.4 Mocks of `children` in `picker.spec.ts` and `folder-field.spec.ts` return a `Page`

## 4. Docs

- [ ] 4.1 `deployment/README.md`, upgrade notes (after "Upgrading to email verification"): "Upgrading to paged folder listings" (no migration): `GET /api/folders/{id}/children` answers 50 children with `next` and `total` by default; a script reading the whole folder must follow `next`
- [ ] 4.2 `docs/users/admin-app.md`: check the folder page text still holds (it pages as before); no change expected

## 5. Checks

- [ ] 5.1 `development/dev check` passes
- [ ] 5.2 `development/dev test` passes (store tests on all three databases)
- [ ] 5.3 `development/dev ui-check` passes
- [ ] 5.4 `npx openspec validate folder-children-pagination --strict` passes
- [ ] 5.5 Owner hand check in the browser: a folder with more than 25 children pages forward and back; the folder tree in the Move dialog shows every sub-folder of a large folder
