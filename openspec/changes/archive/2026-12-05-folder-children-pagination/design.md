## Context

### The listing today

`GET /api/folders/{id}/children` is registered in `web.handler.mountAdminAPI`
(`backend/internal/web/admin.go:97`) and answered by `handler.children`
(`backend/internal/web/admin_objects.go:89`):

```go
obj, _, ok := h.target(w, r, a, "id", directory.KindFolder)   // 404 unless the caller reads the folder
items, err := h.dir.List(r.Context(), obj.ID)                 // everything in the folder
out, err := h.readable(r.Context(), a, items, 0)              // drop the unreadable, render the rest ("0": no limit)
writeJSON(w, http.StatusOK, map[string]any{"items": out})
```

`directory.Service.List` (`backend/internal/directory/browse.go:54`) runs four queries without a
`LIMIT`, one per kind, each sorted by that kind's **name key** — the case-folded, NFC-normalised copy of
a name the directory compares and sorts by (`folders.name_key`, `users.username_key`,
`user_groups.name_key`; a client sorts by `clients.slug`, its `client_id`, which is already lower-case):

```
folders      WHERE parent_id = ?                      ORDER BY name_key
users        WHERE folder_id = ?                      ORDER BY username_key
user_groups  WHERE folder_id = ?                      ORDER BY name_key
clients      WHERE folder_id = ? AND id <> <admin>    ORDER BY slug
```

and `items()` concatenates them, folders first. `<admin>` is `directory.AdminClientID`, the reserved
row of the built-in admin client, which no listing shows.

`handler.readable` (`backend/internal/web/admin.go:310`) then calls `access.Service.Effective` for the
paths of all items — the caller's full permission set on each object, decided by the same rule as every
permission check — keeps the items carrying `read`, and renders them with `objectsJSON`, which adds the
permissions, a user's avatar URL (`AvatarDigests`) and second-factor flags (`auth.SecondFactors`).

Why the filter is needed at all: holding `read` on a folder does not mean reading everything in it.
**Read extends upwards** (archived change `read-upwards`): a caller whose entries sit on
`staff/engineering` may read `staff` and the root folder — only to find the way down — but not the other
objects in them. The spec scenario "Folder above, only the way down" pins it: bob, with entries only on
`staff/engineering`, lists `staff` and gets `engineering` alone.

### The other listings, and the machinery they share

Every other admin listing is paged with the **listing cursor** (admin-api requirement "Listing cursor"):
the answer is `{items, next, total}`; `next` is the id of the page's last entry when more entries
follow and `null` otherwise; the client passes it back as `after`; `limit` is 50 by default and at most
200; `total` counts all matching entries; an `after` naming no entry the same request would list is
refused with 400 naming `after`. This is a **keyset cursor**: the next page is "the entries sorting
after this one", not "skip the first N", so an insert or delete on an earlier page does not shift later
pages.

Search with a `kind` (`GET /api/search?kind=user…`) is implemented by `directory.Service.Find`
(`backend/internal/directory/search.go`): one kind, a `FindQuery` of filters, `filtered()` turning them
into SQL, a `COUNT(*)` for `total`, then `ORDER BY <name key>, id LIMIT limit+1` with the cursor as
`(name_key > k OR (name_key = k AND id > id))`. The one extra row tells whether a next page exists.

The readability filter there is in SQL, not afterwards: `access.Service.Scope(ctx, user, access.Read)`
(`backend/internal/access/admin.go:116`) turns the caller's ACL entries into a `directory.Scope` —
`Prefixes` (paths of folders carrying a recursive entry: everything below matches by
`path LIKE 'prefix%'`), `IDs` (targets of non-recursive entries) and `Up` (the folders above every
target, readable for finding the way down) — and `inScope()` makes that a `WHERE` condition. The
search handler renders the page with `listJSON` without dropping anything ("all readable: the listing's
scope saw to that", `admin.go:358`).

The finding says it plainly: "`Find` with `Kind` and a 'direct children of' condition is nearly this
endpoint already."

### The admin app

The folder page's Attributes section, `FolderAttrs` (`frontend/projects/admin/src/app/folder-attrs.ts`),
already shows the children through the shared `Paging<T>` class (`paging.ts`) and the `idp-pager`
component (`pager.ts`), like every other list of the app. But its fetch function is

```ts
let all: Promise<DirObject[]> | null = null;
this.paging.load(async (cursor, limit) => pageOf(await (all ??= this.api.children(id)), cursor, limit));
```

— it fetches the whole folder once and cuts pages from it in the browser, the "cursor" being an offset
(`pageOf`, exported for its spec).

The second consumer is `TreeStore` (`tree-store.ts`), the state of the picker's folder tree (the tree
shown by "Browse" in a folder picker and in the Move dialog, `tree.ts`). `TreeStore.load(id)` caches
`api.children(id)` per folder; `Tree` shows only the folders among them (`folders()` filters on
`kind === 'folder'`).

## Goals / Non-Goals

**Goals:**

- The children listing costs a bounded amount per request, whatever the folder holds.
- The same contract as every other paged admin listing: `after`, `limit`, `{items, next, total}`.
- A fixed, documented order across the four kinds, stable while paging.
- Pages are full and `total` is right for a delegated administrator, who reads only part of a folder.
- The folder page pages through the API with the same `Paging`/`idp-pager` as the other lists; the
  folder tree keeps showing every readable sub-folder.

**Non-Goals:**

- No text filter (`q`) or kind filter on the children listing. Finding objects by name is search's job
  (`/api/search?kind=…&under=…` already exists, and the folder page has no filter field).
- No change to the shape of a listed object. `path` (the folders above) stays absent from children:
  they all sit in the folder being listed, and the folder page shows children with `showPath` false.
- No change to search, members, memberships or the audit trail.
- The other review findings (P5's N+1 in `ClientPrincipals`, P11's discarded counts) are not touched.

## Decisions

### 1. The listing-cursor contract, unchanged; `limit` 1 to 200

`GET /api/folders/{id}/children?after=<id>&limit=<n>` answers

```json
{ "items": [ … ], "next": "0193…-…", "total": 5003 }
```

with every rule of the existing "Listing cursor" requirement: `limit` 50 by default, at most 200;
`next` `null` on the last page; `total` the number of all entries the listing holds for this caller;
an `after` that names no entry of this listing — a malformed id, an id of nothing, an object in another
folder, an object the caller cannot read, an object deleted or moved since the previous page — is 400
naming `after`, exactly as "Cursor outside the delegation" and "Stale cursor" already require.

`limit` accepts 1 to 200, as `memberQuery` (`admin_members.go`) does for members and memberships.
**Rejected: `limit=0` returning only `total`**, as search allows. Search needs it (the app asks "does
the caller hold `acl` anywhere?" with `limit=0`); nothing asks for the size of a folder alone, and a
mode no client uses is one more branch to test.

The `after`/`limit` parsing moves out of `memberQuery` into a small `pageParams(w, r)` that both
`memberQuery` and `children` call, so the two cannot drift. Search keeps its own parsing, because it
allows `limit=0` and refuses `after` without `kind`.

### 2. Order: folders, users, groups, clients; within a kind by name, then id; one cursor across kinds

The order is today's order, made total and written down:

| rank | kind | sort key | table |
|---|---|---|---|
| 1 | folder | `name_key`, `id` | `folders` |
| 2 | user | `username_key`, `id` | `users` |
| 3 | group | `name_key`, `id` | `user_groups` |
| 4 | client | `slug`, `id` | `clients` |

The `id` tie-breaker is what `Find` already sorts by; names are unique within their scope in the
directory, so ties do not occur today, but a cursor must never depend on that.

"By name" means by the folded key, compared by the database: byte order on SQLite and on MariaDB
(whose tables use `utf8mb4_nopad_bin`), the database's collation on PostgreSQL. The order of two
names with punctuation may therefore differ between dialects, exactly as it already does for search
with a `kind`. Paging is stable regardless, because the `ORDER BY` and the keyset condition
`name_key > k` are evaluated by the same database with the same comparison; nothing is sorted or
merged in Go. (A Go-side merge, as the kind-less search does, would be the place where the two
comparisons could disagree; the per-kind walk below avoids one.) The spec therefore says "by the
folded name", not which collation.

One `after` runs across the kinds. Worked example: `staff` holds the folders `engineering` and `sales`,
the users `alice`, `bob`, `carol` and the group `staff-all`; an administrator reading all of it pages
with `limit=2`:

| request | items | next | total |
|---|---|---|---|
| `…/children?limit=2` | `engineering`, `sales` | id of `sales` | 6 |
| `…/children?limit=2&after={sales}` | `alice`, `bob` | id of `bob` | 6 |
| `…/children?limit=2&after={bob}` | `carol`, `staff-all` | `null` | 6 |

The third page ends exactly at the listing's end; `next` is `null` because no client follows (the same
"exactly full last page" rule the audit trail has).

Stability while paging, the keyset property: if `dave` is created in `staff` between the second and the
third request, the third page is `carol`, `dave` and its `next` leads to `staff-all` — nothing is shown
twice and nothing earlier is skipped. If `bob` is deleted or moved out of `staff` between them, the
third request is 400 naming `after`, and `Paging` (`paging.ts`) already starts over at page 1 on exactly
that answer.

**Rejected: a separate cursor per kind** (`after_folder`, `after_user`, …) or per-kind sections each
with its own pager. The decision is "the same way as the other list endpoints", which have one `after`;
and the folder page shows one mixed list (admin-ui "Directory browser": "its readable children of every
kind in one paged list").

**Rejected: a `kind` parameter** making the listing one kind at a time, which would have let the folder
tree ask for folders alone (Decision 7). It adds a parameter, its validation and its scenarios to the
contract, and the order above already puts the folders first, which is all the tree needs.

**Rejected: offset paging** (`offset=50`), which `pageOf` imitates in the browser today. It is not how
any other listing pages, an insert on an earlier page shifts every later one, and the database still
reads and discards the skipped rows.

### 3. Readability in SQL, through the read scope

Once the listing is paged, the after-the-fact filter of `readable()` breaks it. Worked example with bob,
whose entries are recursive ones on `staff/engineering`, listing `staff`, which holds `engineering` and
then 300 users in `staff` itself that bob cannot read:

- filter afterwards, `limit=50`: the database returns `engineering` and 49 users; `readable` drops the
  49; bob gets a page of 1 with a `next` cursor, `total` 301 — then six more requests of empty pages
  before `next` is `null`;
- filter in SQL: the database returns `engineering` alone, `next` `null`, `total` 1 — the answer the
  spec scenario "Folder above, only the way down" expects.

So the handler asks `h.access.Scope(ctx, a.id(), access.Read)` once, as search does, and the directory
applies it with `inScope()` to every kind's query, count included. `Up` is what keeps `engineering`
visible inside `staff` for bob: `staff` and the root folder are readable to him only as the way down,
and `Up` lists exactly those folder ids (`inScope` adds `Up` for the folder kind only).

`Scope` and `Effective` are two forms of the same rule (archived change `admin-ux`, its design's
Decision 5); search has relied on their agreement since. The children handler therefore renders the
page without filtering it again. **Rejected: keeping `readable()` as a second filter** "to be safe":
if the two ever disagreed it would silently shorten pages and hide the bug; a test in the access
package that compares them is the right guard, and exists for search.

### 4. In the directory: `FindQuery.Parent` and `Service.Children`

`FindQuery` gains one field:

```go
// Parent, when set, keeps only the direct children of that folder: folders whose parent_id it is,
// other kinds whose folder_id it is.
Parent *uuid.UUID
```

applied in `filtered()` next to `Under` (`parent_id = ?` for the folder table, `folder_id = ?` for the
others). `Under` is not reused: it means "anywhere below", so `staff/engineering/qa` would appear among
the children of `staff`.

`directory.Service.Children(ctx, folderID, q FindQuery) (Page, error)` replaces `List` (its only
caller is the handler). It takes the caller's `Scope` (or `Unscoped`, for tests), `After` and `Limit`
from `q`, sets `Parent`, and `Inactive: true` (Decision 5), and walks the four kinds in the order of
Decision 2 with `Find`:

```
ci := 0                                   // the kind the cursor is in
if q.After != nil:
    o := Locate(after)                    // ErrNotFound (or the admin client) → ErrUnknownCursor
    ci = index of o.Kind
need, more := q.Limit, false
for i, kind := range kinds:
    kq := q with Kind = kind, After = nil
    switch:
    case i < ci:   kq.Limit = 0           // before the cursor: counted only
    case need == 0: kq.Limit = 0          // page full: counted; any row here means more follow
    default:       kq.Limit = need; if i == ci { kq.After = q.After }   // Find refuses an After outside the listing
    p := Find(kq)
    total += p.Total; items += p.Items; need -= len(p.Items)
    more = more || p.Next != nil || (i > ci && kq.Limit == 0 && p.Total > 0)
next := id of the last item if more
```

**A name clash found while implementing.** `directory.Service` already had a method `Children(ctx,
folderID) ([]Folder, error)` in `backend/internal/directory/folders.go`: the folders directly below a
folder, unpaged and unscoped, whose only caller is the dev seed (`backend/scripts/seed/plan.go`, which
looks up an existing folder by name before creating it). Go has no overloading, so one of the two
had to change its name. Chosen: the old one becomes **`SubFolders`**, which says what it returns, and
the paged listing keeps the name `Children` that the tasks, the handler and the endpoint
(`…/children`) use. **Rejected: removing the old method and having the seed page through the new
`Children` with `Unscoped: true`**, which would make the seed loop over pages and filter kinds for
what one query does today; the seed is a trusted, unpaged tool, and the old method costs four lines.
**Rejected: naming the new method `ChildPage`** (as `MemberPage`), which would leave two near-synonyms
`Children`/`ChildPage` with different contracts side by side.

`Find` validates the cursor itself — it looks the `after` row up under the same filters and answers
`ErrUnknownCursor` when it is not there — so an object of the right kind but in another folder or out
of the caller's scope is refused just as search refuses it. The handler maps `ErrUnknownCursor` to 400
naming `after`, as `search` and `relations` do.

**The cursor check and timing.** A cursor that names nothing is refused after `Locate`'s primary-key
probes; one that names an object outside the listing (another folder, or one the caller cannot read)
after `Locate`, the counts of the kinds before it and `Find`'s re-check. Both answers are the same 400
naming `after`, but the second takes a few statements longer, so the timing tells whether an id exists.
That is no new oracle: `target` (`backend/internal/web/admin.go:201`), which every `/api/objects/{id}`
route goes through, already answers an unknown id after `Locate` and an unreadable one after
`Locate` plus `Effective`, both 404. Ids are random UUIDs, so a caller learns only about an id it
already holds. **Rejected: padding the unknown-id path** to the same work, which would be the first
such padding in the admin API and buys nothing while `target` does not do it.

Cost of one page, independent of the folder's size: four `COUNT(*)` (one per kind, each needed for
`total`), at most four `SELECT … LIMIT n+1`, the cursor lookup (`Locate`, one to four primary-key
probes, plus `Find`'s re-check of that row), and the folder-path lookups `load()` does; then
`Effective`, avatar digests and second factors for at most 200 objects. For the verifier's folder of
5,000 users that replaces 5,000 rows and 2.74 MiB with 50 rows and a few dozen KiB.

**Rejected: one `UNION ALL` query over the four tables** with a computed kind rank, sorted and limited
once. Fewer round trips, but the four tables share no columns beyond `id` and a name, `load()` would
need a second query per kind anyway to get full rows, and the query would be built by hand for three
SQL dialects. Four `Find` calls reuse code that is already tested on SQLite, PostgreSQL and MariaDB.

**Rejected: an index change.** Every condition the walk adds is already indexed on all three
dialects: `users_folder`, `user_groups_folder` (migration `00002_directory.sql`) and `clients_folder`
(`00007_oidc.sql`) index `folder_id`, and folders have `UNIQUE (parent_id, name_key)` (`00002`), which
serves both `parent_id = ?` and the order. (A foreign key alone would not be enough: PostgreSQL and
SQLite do not index foreign-key columns by themselves; MariaDB does.) For users, groups and clients
the database still sorts the folder's matching rows by name before taking `limit + 1`: for the
verifier's 5,000-user folder that is a sort of 5,000 short keys inside the database instead of 5,000
rows rendered and sent, bounded by the folder and not by the response. A composite index
`(folder_id, username_key)` would avoid that sort; it is rejected as a migration in three dialects for
a cost nobody has measured as a problem.

### 5. Users of every state

A folder's listing shows disabled, expired and awaiting-approval users, as `List` does today (it has
no state filter). `Find` hides inactive users unless `Inactive` is set, so `Children` sets it. The rule
is now in the spec (admin-api "Browsing"), because the reuse of `Find` makes it easy to lose: a folder
page that hid users awaiting approval would leave the administrator who has to approve them nowhere to
find them by browsing.

### 6. The handler and the answer

```go
func (h *handler) children(w http.ResponseWriter, r *http.Request, a adm) {
    obj, _, ok := h.target(w, r, a, "id", directory.KindFolder)
    after, limit, ok := pageParams(w, r)              // 400 naming after or limit
    scope, err := h.access.Scope(ctx, a.id(), access.Read)
    page, err := h.dir.Children(ctx, obj.ID, directory.FindQuery{Scope: scope, After: after, Limit: limit})
    // ErrUnknownCursor → 400 naming after
    // render page.Items: Effective on their paths, then objectsJSON
    writeJSON(w, 200, map[string]any{"items": out, "next": page.Next, "total": page.Total})
}
```

Items keep their current shape. The rendering calls `Effective` on the page's paths and `objectsJSON`
directly — what `readable()` does minus the filter. `children` is `readable()`'s only caller
(`admin_objects.go:99`; search, members and the object view render through `listJSON` or
`objectsJSON`), so `readable()` is removed rather than left unused. **Rejected: rendering with
`listJSON`**, which search uses: it adds `path`, the readable folders above each object, and asks
`Effective` for those ancestors too — work and a field the children listing never had (Non-Goals).

### 7. The folder tree: pages until the first non-folder

`TreeStore.load(id)` needs the sub-folders of `id`, all of them, and nothing else. With Decision 2's
order the folders are a prefix of the listing, so it requests pages with the default `limit` and stops
as soon as a page holds an object that is not a folder, or `next` is `null`, keeping only the folders:

| folder holds | requests | rows rendered by the server |
|---|---|---|
| 3 folders, 5,000 users | 1 | 50 |
| 3 folders, nothing else | 1 | 3 |
| 120 folders, 5,000 users | 3 | 150 |
| 60 folders, 100 users (the spec scenario) | 2 | 100 |

`TreeStore.children` then caches folders only (the tree never showed anything else). The tree spec
gains the rule that it shows every readable sub-folder, so a later change cannot quietly turn this into
"the first page".

**Rejected: the first page of 200 only.** One request always, but a folder with more than 200
sub-folders would lose some from the tree without a word.

**Rejected: `GET /api/search?kind=folder&under={id}`.** `under` means "anywhere below", so it returns
grand-children too, and it would need a "direct only" flag — a new parameter on another endpoint.

### 8. The folder page

`FolderAttrs` fetches each page from the API:

```ts
this.paging.load((cursor, limit) => this.api.children(id, cursor, limit));
```

`AdminApi.children(id, after?, limit?)` returns `Page<DirObject>`, like `search`, `members` and
`memberships`. `pageOf` and its spec go. Everything visible stays as it is: the same pager, the same
"1–25 of N" foot (now with `total` from the server), the same "This folder is empty." state, and a
stale cursor starting over at page 1 is `Paging`'s existing behaviour.

## Risks / Trade-offs

- **The API contract changes for any outside client** that read `items` and expected the whole folder:
  it now gets 50. Mitigation: `next` and `total` say so; the change is named in the upgrade notes of `deployment/README.md`. The
  admin app is the only client the project ships.
- **More statements for a small folder.** A folder of three objects used to cost four `SELECT`s; it now
  costs four `COUNT`s and four `SELECT`s plus the scope. Measured in microseconds on these sizes; the
  bound for large folders is the point.
- **`Scope` and `Effective` must agree** (Decision 3). They already must for search; the change adds a
  second listing that depends on it, not a new dependency. The guards are `TestScope` in
  `backend/internal/access/scope_test.go` (Find with the read scope against Effective, every kind) and,
  added by this change, the read-upwards test in `access/store_test.go`, which lists dora's folders
  through `Children` with her scope and compares with Effective (tasks 1.4).
- **An entry revoked between `Scope` and `Effective`** within one request: the object is listed (the
  scope still held it) with empty permissions. The window is one request long, the object was readable
  a moment earlier, and search has the same window since `admin-ux`; it is accepted.
- **A page may straddle kinds**, so an administrator paging through a folder sees the last folders and
  the first users on one page. That is today's single list, only cut on the server.

## Migration Plan

No schema or data migration. Backend and admin app ship in the one binary, so the app and the API change
together. Rollback is the previous image; nothing persisted depends on the change.

## Open Questions

None. The owner's decision fixes the contract; the details left open (`limit` range, tie-breaker, how
the tree gets its folders, no `kind`/`q` filter) are settled above with their rejected alternatives.
