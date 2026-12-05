## Why

The backend review of 2026-12-05 (`findings/performance-visibility.html`, finding **P4**, filed as
medium, corrected by the verifier to **low**) found that `GET /api/folders/{id}/children` is the one
list endpoint of the admin API that is not paged. Every other listing — search with a `kind`, a group's
members, a user's memberships, the audit trail — answers one page at a time and hands back a cursor;
this one answers the whole folder in one response.

A worked example of what that costs, measured by the verifier through the real handler on SQLite:

1. An administrator opens the folder that self-signup puts new users into. It holds 5,000 users —
   the **sign-up folder** is the one folder that grows without an administrator doing anything, because
   every self-service registration lands there.
2. The admin app's folder page (`frontend/projects/admin/src/app/folder-attrs.ts`) calls
   `AdminApi.children(id)`, which requests `GET /api/folders/{id}/children` with no parameters.
3. The handler `web.handler.children` (`backend/internal/web/admin_objects.go:89`) calls
   `directory.Service.List` (`backend/internal/directory/browse.go:54`), which runs four unbounded
   `SELECT *` — the folder's sub-folders, users, groups and clients — and loads all 5,000 user rows.
4. The handler then passes all of them to `readable(…, 0)` — "0" meaning "no limit" — which asks the
   access service for the caller's **effective permissions** (the set of permissions the caller's ACL
   entries give on each object) on 5,000 paths, in 10 chunks of 500, then loads avatar digests and
   second-factor flags for 5,000 ids, and drops every object the caller cannot read.
5. The answer is a 2.74 MiB JSON array, built in about 130 ms with 24 statements. The admin app then
   shows 25 of those 5,000 objects: the folder page already pages, but it does so in the browser,
   cutting pages out of the whole listing (`pageOf` in `folder-attrs.ts`).

That is linear in the folder's size and has no upper bound. It is not a cliff at the sizes this product
targets — hence "low" — but it is the one listing that the next user sign-up makes slower, and the
admin app throws away 99.5 % of what it fetched.

The behaviour is exactly what the spec says today: the admin-api requirement "Browsing" states that the
endpoint "SHALL list the folder's readable child folders, users, groups and clients", with no cursor.
Paging it is therefore a spec change, not a patch. The verifier also noted that the review's interim
idea — a hard cap with a `truncated` flag — changes the contract just as much, so it is no shortcut.

The owner decided on 2026-12-05: `GET /api/folders/{id}/children` becomes paged in the same way as the
other admin list endpoints, the admin app's folder view pages through the children with the same
pattern and components as the other admin lists, and the ordering stays stable and documented.

## What Changes

- **`GET /api/folders/{id}/children` takes `after` and `limit` and answers `{items, next, total}`**,
  the shape and the rules of the existing **listing cursor** (admin-api requirement "Listing cursor":
  `next` is the id of the page's last entry when more follow, `null` otherwise; passing it back as
  `after` continues after that entry; `total` counts every entry of the listing; `limit` is 50 by
  default and at most 200; an `after` naming no entry of the listing is refused with 400 naming
  `after`). `limit` is 1 to 200, as for members and memberships; 0 is refused.
- **The order is fixed and written into the spec**: folders first, then users, groups and clients;
  within a kind by name under the directory's case folding (a user by username, a client by its client
  id), ties by id. That is today's order (`directory.List` already sorts so), with the id added as the
  tie-breaker a cursor needs. One cursor runs across the kinds: a page may end among the folders and
  the next one continue into the users.
- **Only readable objects are counted and listed, filtered in SQL.** Today the handler loads everything
  and drops what the caller cannot read afterwards, which would leave pages short and `total` wrong
  once the listing is paged. The listing reuses the **scope** filter that search already uses: the
  caller's ACL entries for `read`, turned into SQL conditions on paths and ids
  (`directory.Scope`, `access.Service.Scope`).
- **Users of every state are listed**, as today: disabled, expired and awaiting-approval users are in
  their folder's listing (search hides them unless asked, the folder listing never did). Now written
  into the spec.
- **The directory gains a "direct children of a folder" filter on its paged finder**
  (`directory.FindQuery`), and `directory.Service.List` is replaced by `directory.Service.Children`,
  which walks the four kinds in order with one cursor. No table, index or migration changes.
- **Admin app, folder page**: `FolderAttrs` fetches each page from the API through the shared `Paging`
  class and `idp-pager` component, exactly as Users, Groups, Clients, members and memberships do;
  the in-browser `pageOf` slicing goes away.
- **Admin app, folder tree** (the picker's "Browse" tree, `TreeStore`): it shows only folders, and
  folders come first in the listing, so it requests pages until a page holds something other than a
  folder or no page follows — normally one request. It keeps showing every readable sub-folder.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-api`: requirement "Browsing" — the children listing is paged by the listing cursor, ordered
  as above, counts and lists only readable objects, and lists users of every state.
- `admin-ui`: requirement "Paged lists" — a paged list requests from the admin API only the page it
  shows; requirement "Search and object picking" — the folder tree shows every readable folder of an
  opened folder, however many other objects that folder holds.

## Impact

- **API contract**: `GET /api/folders/{id}/children` without parameters now answers the first 50
  children plus `next` and `total`, where it answered all of them. The admin app is the only client
  the project ships; a script that read `items` alone and expected the whole folder must follow
  `next`. Noted in the upgrade notes of `deployment/README.md`.
- **Backend**: `internal/directory/search.go` (`FindQuery.Parent`, `filtered`),
  `internal/directory/browse.go` (`Children` replaces `List`), `internal/directory/folders.go` (the
  older, unpaged `Children` used only by the dev seed renamed `SubFolders`, design Decision 4;
  `scripts/seed/plan.go` follows), `internal/web/admin_objects.go`
  (`children`), `internal/web/admin_members.go` (the `after`/`limit` parsing shared with
  `memberQuery`), `internal/web/admin.go` (`readable()`, whose only caller was the children
  handler, removed), their tests, and `internal/access/store_test.go`, whose read-upwards test and
  `consistent` helper walk folders with `List`.
- **Admin app**: `admin-api.ts` (`children` returns a `Page`), `folder-attrs.ts`, `tree-store.ts`,
  their specs and the mocks in `picker.spec.ts`, `folder-field.spec.ts`, `create-page.spec.ts`,
  `tree-store.spec.ts`.
- **No** schema change, setting, dependency or new endpoint. The profile app and the sign-in pages are
  not touched.
