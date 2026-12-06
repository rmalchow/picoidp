## Why

Today the admin API lists directory objects through several separate paths, and it decides "may the
caller see / do this?" through several separate implementations of one rule. Both have grown apart.

**Listings.** A *directory object* is one of the four things the directory holds: a folder, a user, a
group or a client (an OIDC application). The admin API lists them in five ways:

| Request | Handler → repository | How it pages |
|---|---|---|
| `GET /api/search?q=ali` (no `kind`) | `web.search` → `directory.Service.Search` | not at all: one query per kind, merged and ranked in Go, cut at 50 |
| `GET /api/search?kind=user&q=ali` | `web.search` → `directory.Service.Find` | a keyset cursor within one kind |
| `GET /api/folders/{id}/children` | `web.children` → `directory.Service.Children` | one cursor across kinds, stitched together in Go from four `Find` calls |
| `GET /api/groups/{id}/members`, `GET /api/principals/{id}/memberships` | `web.relations` → `directory.relationPage` | a keyset cursor by the related object's name |
| `GET /api/objects/{wiki}` (a client) | `web.objectOf` → `directory.Service.ClientPrincipals` | not at all: the whole principal list is embedded in the client |

A *keyset cursor* means: the response's `next` is the id of the page's last entry, and the next request
passes it back as `after`; the server continues "after that entry in the sort order" instead of
skipping N rows. Each path has its own filter code, and the filters cannot be combined: there is no way
to ask "the members of `wiki-editors` who sit in `staff/engineering`".

**Access decisions.** *Reach* is the set of objects on which a caller holds a given permission. Today
it is computed in Go by `access.Service.Reach` into `directory.Reach{Prefixes, IDs, Up}` (the folder
paths of the caller's recursive entries, the targets of the non-recursive ones, and for `read` the
folders above every target), which `directory.inReach` turns back into SQL. The per-object check
`access.Service.Can` uses another implementation (`access.holds`), and `access.Service.Effective` (all
permissions per object, used to render every object in every response) a third. If they drift, the
admin API lists an object it then refuses to open, or opens one it would never list.

**Names of unreadable objects.** The members and memberships listings and the embedded client
principals today name related objects the caller cannot read by id, kind **and name**, and the
members listing's text filter matches those names.

**Storage.** The four kinds live in four unrelated tables. Nothing in the schema says that an id names
exactly one object, so every reference to "some object" has no foreign key: an ACL entry's target and
principal (`acl_entries.target_id`, `principal_id`) and a client's principals
(`client_principals.principal_id`) point at nothing, and the code deletes them by hand when an object
goes (`unadmit` in `directory/clients.go`, the `deleted` hook in `access/grant.go`). Each entry also
keeps a copy of its target's path (`target_path`), rewritten by hand on every move. Finding out what an
id is (`directory.Locate`) takes up to four queries. A cross-kind listing has no common column to sort
or index on, which is what sank the earlier drafts of this change: a `UNION ALL` view measured 127 ms
against 0.3 ms on MariaDB, and the per-kind union builder that replaced it worked but carried four
copies of every moving part.

The owner decided on 2026-12-06:

1. **One common table `directory_objects`, the list record**, one row per folder, user, group and
   client, holding everything needed to search, rank and display a list: `id`, `kind`, `parent_id`,
   `path` (the full path, the object's own id included, for every kind), `name` (folder name, username,
   group name, client slug), `display_name`, `description`, `address` (a user's email, a client's
   launch URL), the folded keys of the searchable ones, a user's state and a client's logo. The kind
   tables keep only what a single object's page needs; their `id` becomes a foreign key to the common
   row (class-table inheritance: one table for what all kinds share, one per kind for the rest, joined
   by the primary key). A list reads the common table alone; a single object is its common row plus its
   kind row.
2. **Real foreign keys** from `acl_entries` and `client_principals` to the common table, with
   `ON DELETE CASCADE` where the code cleans up by hand today; the audit events those cleanups write are
   still written, read before the delete.
3. **A fresh migration baseline**, released as **0.3.0**: the migrations restart at `00001`, one file
   per dialect building the whole schema. There are no production deployments, so there is no upgrade
   path and no downgrade; the binary refuses a database of the old series and says to recreate it.
4. Every listing of directory objects goes through `GET /api/search`, backed by **one repository query
   object** (`directory.ObjectQuery`, the renamed `directory.FindQuery`): one SELECT on the common
   table, no join.
5. **All filters are mixable**: `kind` (multi-valued), `q`, `under`, `permission`, user state, an `id`
   filter, and the relation filters `parent`, `member_of`, `member`, `principal_of`, in any combination.
6. **One access shape**: a condition built in Go from the caller's entries (path ranges for recursive
   entries, ids for the others, for `read` also the folders above each target; a recursive entry on the
   root means no condition). Listings and counts use it; a check is "`id = X` and the condition". The
   ACL table is joined once per request, to read the entries with their targets' paths, not once per
   row: the third review measured the per-row `EXISTS` of the previous draft at 15–35 µs per row, 290–470
   ms for a root administrator's count, against 5–37 ms for the condition. The `EXISTS` form survives
   only as a second oracle in the equivalence test.
7. **Relation listings return mapping rows**, not the related objects: the members, memberships and
   (new) client principals listings return the rows of `memberships` and `client_principals`, naming the
   related object by id and kind only; the admin app resolves them through the search's `id` filter.
8. `GET /api/folders/{id}/children` is removed; a client no longer embeds its principals.
9. **Use the structure everywhere it simplifies**: what the common table, full paths and real keys make
   redundant goes in this change where the code is touched anyway; the rest is listed as named
   follow-up changes (design.md Decision 22).

## What Changes

- **`directory_objects`**, the common table and list record, with indexes for the listing order
  (`(parent_id, kind, name_key)`, `(kind, name_key, id)`) and the path (`path`, compared in binary
  order). Uniqueness moves with the columns: usernames, group names and slugs through one unique index
  on a generated column (MariaDB has no partial indexes), emails through `address_key` (filled for users
  only), folder siblings through `(parent_id, kind, name_key)`. The kind tables lose every moved column,
  `folder_id` included; nothing is stored twice. Every create, rename, move and delete writes the rows
  it changes in one transaction; single objects are assembled by `directory`'s loaders (the exported
  `User`, `Group`, `Client`, `Folder` types fail loudly when used as GORM models); `Locate` becomes one
  lookup; a folder move rewrites every path below it in one statement.
- **Foreign keys** on `acl_entries.target_id`, `acl_entries.principal_id` and
  `client_principals.principal_id`, cascading on delete. `acl_entries.target_path` and the
  `principal_kind` columns go (the common row has the path and the kind); the `moved` hook goes; the
  hand-written deletes of entries and admissions become counts and audit events recorded before the
  delete.
- **Migrations restart** at `00001_baseline.sql` in SQLite, PostgreSQL and MariaDB; the Go migrations
  (`flatten.go`, `codewindow.go`) go. A database of the old series (applied migrations, no
  `directory_objects`) is refused at start, unchanged, with a message to recreate it.
- **`directory.ObjectQuery`** replaces `FindQuery`, `Service.Find`'s per-kind code, `Service.Search`,
  `Service.Children` and `Service.ClientPrincipals`: one statement on the common table, one `ORDER BY`,
  one cursor, one count, no join. Every fragment is bracketed by the builder; the access condition is
  required (an explicit `Unrestricted()` value for trusted callers instead of a boolean).
- **One access condition, built by `internal/access`** from the caller's entries, parameterised by
  permission and by "held recursively", with a root short-cut. `Can`, `CanRecursively`, `CanMove`,
  `Effective` (one statement, one column per permission), the search's reach and the grant/revoke checks
  use it. `access.Reach`, `access.holds`, `directory.Reach` and `directory.inReach` go away; `Entries`
  keeps an indexed lookup. **No access decision changes**: a new store test compares three answers —
  the condition, an `EXISTS` predicate written from the spec's rule, and the old decision logic — for
  every caller, permission and object of hand-built and generated directories (several seeds, moves
  after grants, filter combinations), on all three databases, first on today's schema and then on the
  new one, before the old code is deleted.
- **A performance gate**: a generated directory of 20,000 users on all three databases, with a
  per-statement budget for every listing, count, check and write this change touches, measured on
  today's code first, run before the callers switch and again at the end.
- **One "current membership" condition** for every reader of current memberships; `membership-history`
  extends exactly this one place.
- **`GET /api/search`** gains `id` (repeatable, at most 100), `parent`, `member_of`, `member`, `principal_of`; `kind`
  becomes repeatable; every request is paged the same way (`{items, next, total}`, `limit` 0–200, default
  50); the unpaged "no kind, at most 50" mode and its 2-character minimum go. `awaiting=1` no longer
  requires `kind=user`: like `inactive`, it filters user rows only.
- **Relation listings as mapping rows**, newest first: `GET /api/groups/{id}/members` and
  `GET /api/principals/{id}/memberships` return membership rows (`id`, `group_id`, `member_user_id`,
  `expires_at`, `note`, `created_at`); **new** `GET /api/clients/{id}/principals` returns client
  principal rows (`client_id`, `principal_id`, `principal_kind`, `created_at`). Their text filter matches
  readable related objects only.
- **Behaviour change: names of objects the caller cannot read are no longer exposed** by these
  listings (today: id, kind and name, admin-ux Decision 9; and the members filter matched them). They
  appear as id and kind; the admin app shows them as unreadable references, still removable. Not
  affected: the ACL entry listings (shown to holders of `acl`) and the audit trail keep naming
  unreadable principals, targets and actors by id, kind and name, as today.
- **Removed:** `GET /api/folders/{id}/children`; the `principals` array of a client object.
- **Listed objects carry their list record**: search items have the common row's attributes, the
  caller's permissions, the folder line, and a user's avatar and factors; a client's OIDC settings and a
  user's given and family names come from `GET /api/objects/{id}`.
- **Simplifications that fall out** (design.md Decision 22): one `Locate` query, the emptiness check, the
  move code, the key back-fill (`FillSearchKeys`), `expand`, `Holders`, the seed's lookups, and — forced
  by the search-item shape — one renderer for listed objects and references and one list-row type in the
  admin app; follow-ups named for the rest (`oidc-common-rows`, `path-names`, `audit-one-lookup`,
  `kind-scoped-checks`, `session-batching`, `fk-tree-lock-scope`, `picker-one-search`, optionally
  `purge-batch`).
- **Admin app:** the folder page and the folder tree (and so the Move dialog's picker) list through
  `search?parent=…`; the members, memberships and "Who may sign in" lists page through mapping rows and
  resolve each page with one `search?id=…`; "Who may sign in" becomes paged and filterable.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-api`: Admin API conventions (scenario), Visibility (relation listings name unreadable objects by
  id and kind only), Operation permissions, Browsing, Memberships over the API (mapping rows), Client
  administration (the principals listing), Search.
- `admin-ui`: Client editor, Members and memberships, Paged lists.
- `access-control`: Effective permissions (listings filtered by a permission agree with the check; the
  rule itself is unchanged).
- `platform`: Schema migrations (a database of an earlier migration series is refused and left
  unchanged).

`directory` keeps its text: what "a membership that has not expired" means is already stated there,
and its Delete requirement (entries and admissions removed with the object, in the same transaction,
audited) holds unchanged with cascades; the common table and the query object are implementation.

## Impact

- **A fresh database is required (0.3.0, no upgrade, no downgrade).** `backend/migrations/{sqlite,postgres,mysql}/`
  are replaced by one `00001_baseline.sql` each; `migrations/flatten.go`, `codewindow.go` and their tests
  go; `internal/db.Migrate` refuses old-series databases. Every 0.2.x database (production: none;
  development: `development/dev reset`) must be recreated.
- `backend/internal/directory`: `model.go` (unexported row models, the exported types assembled by
  loaders), `folders.go`, `users.go`, `groups.go`, `clients.go`, `avatar.go`, `bootstrap.go`,
  `policy.go`, `service.go` (the rows each write changes, `Locate` as one lookup, `deleteObject` with
  its row lock, the `moved` hook removed, `deleting` counts), `search.go` (rewritten around
  `ObjectQuery` and the mapping listings; `FillSearchKeys` removed), `browse.go` (`Children` removed),
  `memberships.go` (the current-membership condition), tests, `perf_test.go`.
- `backend/internal/access`: `access.go` (entries without `target_path`/`principal_kind`), `check.go`,
  `admin.go`, `grant.go`, `holders.go`, `principals.go`, new `condition.go`; `Reach` and `holds`
  removed; the principal-set cache stays; `equivalence_test.go`, `oracle_test.go`, `exists_test.go`.
- `backend/internal/auth`: user reads through `directory`'s loaders; writes of `password_hash`,
  `code_window_until` and `email_verified` through `directory` functions; `purge.go`'s state subquery on
  the common table.
- `backend/internal/oidc`: the gate and claims read users through the loaders and a principal's kind
  from the common row.
- `backend/internal/db`: the old-series check; `dbtest` gains the consistency check after each test.
- `backend/cmd/idp`: the `FillSearchKeys` call goes.
- `backend/internal/web`: `admin_objects.go` (`children` removed, `search` rewritten),
  `admin.go` (routes, one renderer for listed objects and references, client
  serialisation), `admin_members.go` (mapping rows), `admin_creds.go` (the principals listing);
  tests.
- `backend/scripts/seed`: lookups on the common table; the `ClientPrincipals` caller.
- `frontend/projects/admin/src/app`: `admin-api.ts` (one list-row type), `folder-attrs.ts`,
  `tree-store.ts`, `relations.ts`, `client-editor.ts`, `search.ts`, `live-search.ts`, and `kind` →
  `kinds` in their callers; specs and mocks.
- Docs: `backend/migrations/README.md`, `docs/development.md`, `docs/users/admin-app.md`,
  `docs/users/applications.md`, `CHANGELOG.md`, `docs/admin/operations.md` (upgrade notes).
- One new table, which replaces columns rather than adding data (`folders` and `user_groups` shrink to
  their id; the moved columns, two `principal_kind` columns and `target_path` go). No new dependency or
  setting; one endpoint removed, one added (`GET /api/clients/{id}/principals`, the read side of the two
  routes that already exist on that path).
- The admin API has no external consumers, so the removals need no deprecation period.
