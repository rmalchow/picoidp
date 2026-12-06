## Context

This change is about three things that turn out to be one: where the directory **stores** what every
object has in common, how the admin API **lists** directory objects, and how it **decides** what a
caller may see and do. After it, the four kinds of object share one table, and listing and deciding
are read by the same SQL against it.

### The words, on one small directory

```
/  (root folder, id R)
├── staff              (S)
│   ├── engineering    (E)   users alice, bob · group eng-admins
│   ├── sales          (L)
│   ├── hr             (H)   user uma
│   └── group wiki-editors, group oncall
├── apps               (A)   clients wiki, crm
│   └── tools          (T)
├── finance            (F)
└── contractors        (C)   user zoe
```

- A **directory object** is a folder, a user, a group or a client (an OIDC application). Today each
  kind has its own table, `folders`, `users`, `user_groups`, `clients`, and nothing but convention
  says that an id names exactly one of them. Ids are UUIDs (UUIDv7, so they sort by creation time).
- A **materialized path** names an object by the ids from the root down to it, each followed by `/`
  (`backend/internal/directory/path.go`). Every segment is a fixed-width UUID followed by `/`
  (37 characters, `pathSegment`), so `/R/S/` is a prefix of `/R/S/E/` and no path can be mistaken for a
  sibling's prefix. Today a folder's path is stored in `folders.path` (`/R/S/E/`); a user's, group's or
  client's path is its folder's path plus its own id (`/R/S/E/<alice>/`), computed by
  `directory.LeafPath` and stored nowhere.
- An **ACL entry** (`acl_entries`, `backend/internal/access/access.go`) grants one **permission** to one
  **principal** (a user, group or folder) on one **target** object, either on the target alone or, for
  a folder, **recursively** (`inherit = true`): on the folder and everything below it. Today each entry
  stores `target_id`, a copy of the target's path in `target_path` (rewritten by the `moved` hook when
  the target or a folder above it moves, `access/grant.go`) and the principal's kind in
  `principal_kind`. Neither `target_id` nor `principal_id` has a foreign key: deleting an object
  removes its entries by hand (the `deleted` hook).
- **Permissions imply each other** (`access/permission.go`): `write`, `members`, `create`,
  `credentials`, `acl` imply `read`; `delete` implies `write`; `admin` implies all. `implying(write)` is
  the list of permissions that give `write`: `write`, `delete`, `admin`.
- The **principal set** of a user is who the user "counts as" when entries are matched
  (`access/principals.go`, `expand`): the user itself, every group it is currently a member of, and
  every folder on the path of the user and of each of those groups. For alice, member of `eng-admins`
  and `wiki-editors` (her `oncall` membership expired yesterday): `{alice, eng-admins, wiki-editors, R,
  S, E}`. It is cached per user for 5 seconds (`principalCache`); the spec allows that ("Changes to
  memberships or to the tree SHALL affect decisions within 5 seconds").
- **Upward read**: whoever holds any permission on an object (everything implies `read`) also holds
  `read` on every folder above it, so that the admin app can show the way down to it. bob, whose only
  entry is a recursive `write` on `staff/engineering`, holds `read` on `staff` and on `/`, and nothing
  on `staff/sales`.
- **Reach** is "the objects on which a caller holds permission p", as a set that SQL can filter on.
- A **mapping** (or relation row) is a row that links two objects: a `memberships` row links a group
  and a user (with an expiry and a note), a `client_principals` row links a client and a user, group or
  folder it admits.
- A **migration** is one numbered file in `backend/migrations/<dialect>/` that goose (the migration
  library) applies once at start, recording its number in the table `goose_db_version`. Today there are
  27 SQL files per dialect (`00001` to `00028`, no `00010`) and two Go migrations (`flatten.go` as 10,
  `codewindow.go` as 29).

### Listing today

| Request | Code path | Paging |
|---|---|---|
| `GET /api/search?q=ali` | `web.search` → `Service.Search`: `Find` once per kind (four queries + four counts), merged in Go by rank, name, kind, cut at 50 | none, `after`/`limit` refused |
| `GET /api/search?kind=user&q=ali&after=…` | `web.search` → `Service.Find` (`directory/search.go`) on one table | keyset within one kind |
| `GET /api/folders/{E}/children?after=…` | `web.children` → `Service.Children` (`directory/browse.go`): locates the cursor's kind, then calls `Find` per kind | one cursor across kinds, stitched in Go |
| `GET /api/groups/{id}/members`, `GET /api/principals/{id}/memberships` | `web.relations` → `relationPage` (`search.go`): memberships joined to users or groups, by name | keyset by name |
| `GET /api/objects/{wiki}` (a client) | `web.objectOf` → `Service.ClientPrincipals` (`clients.go`): one `Locate` per principal | none, embedded |

A **keyset cursor** means: the response's `next` is the id of the page's last entry, and the next
request passes it back as `after`; the server continues "after that entry in the sort order" instead
of skipping N rows. `Find`'s filters live in `Service.filtered`, written per kind through a small table
(`kindSpec`); `Children` and `Search` re-implement "across kinds" twice, differently, and no filter
combines with a relation. `Locate(id)` (which kind is this id, and what is its path?) tries the four
tables one after another: up to four queries.

The members and memberships listings today return every related object, readable or not; an
unreadable one is named by id, kind **and name** (admin-ux Decision 9), and `q` matches its name
(`relationPage` with `ReadReach`). The embedded client principals do the same through `refsOf`.

### Deciding today

| Function | Question | How |
|---|---|---|
| `access.Can(user, p, id)` | does user hold p on id? | `Locate(id)` (up to 4 queries), then `holds`: entries of the principal set implying p whose `target_path` is the path, or an ancestor's path with `inherit`, or for `read` any path below it |
| `access.CanRecursively` | p held through recursive entries only | `holds(…, recursiveOnly)` |
| `access.Effective(user, paths)` | every permission per path | entries at those paths and their ancestors, combined in Go; a second query for upward read |
| `access.Reach(user, p)` | where does user hold p, for SQL | Go: entries → `directory.Reach{Prefixes, IDs, Up}`; `directory.inReach` turns it into `path LIKE … OR folder_id IN (SELECT … LIKE …) OR id IN (…)` |
| `access.Grant` / `Revoke` | the granting rule | `mayWrite` = `holds(acl)` ∧ `holds(p)`, recursively where needed, on an uncached principal set inside the transaction |
| `access.Entries(id)` | entries applying to an object | `target_path = path OR (inherit AND target_path IN ancestors)`, served by the index `acl_entries_path` |
| `access.Holders(p, id)` | active users holding p (sign-up approvers) | `Entries`, then each principal expanded to users |

Three of these (`holds`, `Effective`'s Go combination, `Reach`+`inReach`) are independent
implementations of the access-control "Permission check" requirement. `access/reach_test.go` checks
that `Reach`+`Find` agree with `Effective` on one fixture; nothing checks `holds` against either.

### How this design got here (short)

The first draft put a `UNION ALL` **view** named `directory_objects` over the four tables; the review
measured it and the owner dropped it. The second draft had the query builder write the union itself,
one SELECT per kind (a **per-kind UNION builder**). The third made `directory_objects` a **real common
table**, with a fresh migration baseline, but kept most list columns in the kind tables and decided
access with an `EXISTS` predicate behind a Go-built pre-filter. The third review measured that on all
three databases: the schema held, the access shape did not (Decision 11). On 2026-12-06 the owner made
the common table **the list record** (everything a list searches, ranks and shows) and the Go-built
condition **the one access shape**. The earlier designs are recorded under Rejected alternatives with
their measurements; the decisions below are written for the current one only.

## Goals / Non-Goals

**Goals**

- One table holding every directory object's list record: what lists search, rank, filter and show.
- Real foreign keys for every reference to a directory object, cascades where code cleans up by hand
  today, the audit trail unchanged.
- A fresh migration baseline, and a clear refusal of databases from the old series.
- One query object, one access condition, one order and one cursor across kinds.
- All object filters combinable; relation filters `parent`, `member_of`, `member`, `principal_of`;
  an `id` filter to resolve objects by id.
- Relation listings (members, memberships, client principals) as paged **mapping rows**, complete,
  naming related objects by id and kind only.
- One access shape for listing, per-object checks, effective permissions and the granting rule;
  every access decision unchanged, proven by a test.
- One "current membership" condition for every reader of current memberships.
- `GET /api/folders/{id}/children` and the embedded `principals` gone.
- No slower than today on a directory of 20,000 users, on all three databases.

**Non-Goals**

- An upgrade path from 0.2.x databases. There are no production deployments; the binary refuses an
  old database and says to recreate it (Decision 8).
- Membership history (`removed_at`): the change `membership-history`, after this one.
- Any change to what a caller **may do**. One change to what a caller **may see** is intended:
  relation listings no longer reveal the names of related objects the caller cannot read (Decision 17).
- Moving the principal-set expansion into SQL (Decision 12).
- A new filter on ACL entries (Decision 19).
- Side optimisations the review called optional: batching `GET /api/session`'s roots and the audit's
  targets, the picker's single cross-kind request.

## Decisions

### 1. One common table, `directory_objects`: the list record

Every folder, user, group and client gets one row in a new table, and that row is **everything a list
needs**: what it is searched by, ranked by, and shown with. The four kind tables keep what only a
single object's page needs, and their `id` becomes a foreign key to the common row. This layout is
called **class-table inheritance**: one table for the common "class", one per "subclass", joined by the
primary key. The owner's rule decides the split: *a list reads `directory_objects` alone; a single
object is its common row plus its kind row.*

```sql
-- postgres, in 00001_baseline.sql
CREATE TABLE directory_objects (
  id               UUID        PRIMARY KEY,
  kind             SMALLINT    NOT NULL,          -- 0 folder, 1 user, 2 group, 3 client
  parent_id        UUID,                          -- the folder it sits in; NULL for the root only
  path             TEXT COLLATE "C" NOT NULL,     -- "/<root>/…/<own id>/", for every kind
  name             TEXT        NOT NULL,          -- folder name, username, group name, client slug
  name_key         TEXT        NOT NULL,          -- db.Key(name)
  display_name     TEXT,                          -- user's display name, client's name
  display_key      TEXT,
  description      TEXT,                          -- group's description
  description_key  TEXT,
  address          TEXT,                          -- user's email, client's launch URL
  address_key      TEXT,                          -- db.Key(email); NULL for clients (Decision 3)
  enabled          BOOLEAN,                       -- users only, as are the next three
  approved_at      TIMESTAMPTZ,                   -- NULL: awaiting approval
  expires_at       TIMESTAMPTZ,
  email_verified   BOOLEAN,
  logo             TEXT,                          -- clients only: "", a built-in name, or an upload's digest
  name_unique      TEXT GENERATED ALWAYS AS (CASE WHEN kind = 0 THEN NULL ELSE name_key END) STORED,
  created_at       TIMESTAMPTZ NOT NULL,
  updated_at       TIMESTAMPTZ NOT NULL
);
-- after folders exists (Decision 8):
ALTER TABLE directory_objects ADD CONSTRAINT directory_objects_parent_id_fk
  FOREIGN KEY (parent_id) REFERENCES folders (id);
```

Four rows of the fixture (ids shortened, `NULL` as `–`):

| id | kind | name | display_name | description | address | enabled | path |
|---|---|---|---|---|---|---|---|
| E | 0 | `engineering` | – | – | – | – | `/R/S/E/` |
| alice | 1 | `alice` | `Alice Liddell` | – | `alice@example.org` | true | `/R/S/E/alice/` |
| eng-admins | 2 | `eng-admins` | – | `Engineering admins` | – | – | `/R/S/E/eng-admins/` |
| wiki | 3 | `wiki` | `Team wiki` | – | `https://wiki.example.org/` | – | `/R/A/wiki/` |

**What a list row shows today, and where it comes from after.** The admin app's list rows
(`object-list.ts`), chips (`chip.ts`), pickers and the live search show: the name; a user's display name
and email; a group's description; a client's display name and logo; the folder line; the state marks
(Disabled, Awaiting approval, Expired, Expires — `marksOf`); the "unverified" pill; a user's avatar and
second-factor pills; the caller's permissions.

| Shown in a list | Column or source after |
|---|---|
| name, display name, description, email | `name`, `display_name`, `description`, `address` |
| state marks; the `inactive`/`awaiting` filters | `enabled`, `approved_at`, `expires_at` (**in the common row**: lists filter on them, so leaving them in `users` would put a join into every user listing and count) |
| "unverified" pill | `email_verified` |
| client logo | `logo` (moved from `clients`) |
| folder line | `path` (its segments) and one batched read of those folders' names |
| user avatar | `avatars.digest`, read per page by id, as today: the digest is the avatar row's ETag, written with its bytes |
| second-factor and password pills | `auth`'s tables, read per page by id, as today: credentials are `auth`'s, and a copy in the directory would make every enrolment write the directory's table and could show an administrator a factor that is gone |
| permissions | the access condition (Decision 11) |

The two per-page reads are lookups by id in tables that are not kind tables; no search, rank, filter or
count touches them.

**What lives where.**

| Table | Keeps | Moves to the common row |
|---|---|---|
| `folders` | `id` only: the foreign-key target that means "this object is a folder" | `parent_id`, `path`, `name`, `name_key`, times |
| `users` | `id`, `given_name`, `family_name`, `password_hash`, `code_window_until` | `folder_id` (as `parent_id`), `username`/`username_key` (as `name`), `display_name`/`display_name_key`, `email`/`email_key` (as `address`), `enabled`, `approved_at`, `expires_at`, `email_verified`, times |
| `user_groups` | `id` only | `folder_id`, `name`/`name_key`, `description`/`description_key`, times |
| `clients` | `id`, `confidential`, `secret_hash`, `redirect_uris`, `post_logout_uris`, `grant_types`, `send_groups`, `groups_format`, the four TTLs | `folder_id`, `slug` (as `name`), `name`/`name_key` (as `display_name`), `launch_url` (as `address`), `logo`, times |

Nothing is kept twice: the round-4 design's copies (`folder_id` and the name keys in the kind tables,
held equal by a composite foreign key and by hand) go, and with them the composite keys and the
`(id, parent_id)` index.

- **`kind` is a small integer**, numbered in the listing order (folders, users, groups, clients). A
  text kind (`'client' < 'folder' < 'group' < 'user'`) would sort wrongly and force a `CASE` into every
  `ORDER BY`. Go maps it to the existing `KindFolder`… strings, which the audit trail and the API keep.
- **Kind-only columns are `NULL` for other kinds** (`enabled` for a folder, `logo` for a user). They are
  typed columns, so a filter on them is well-typed in every dialect; filters on them are kind-guarded
  (Decision 9).
- **Times** live in the common row only; every write of an object, common or kind columns, sets
  `updated_at` there.
- **The built-in admin client** (the reserved `clients` row `…0002`, the anchor of the admin app's
  sign-ins in `grants.client_id`) gets a common row (kind 3, in the root, name `idp-admin`), and the query
  builder excludes its id from every query, as `Locate`, `Kind` and today's client source do.

**GORM mapping: unexported row models, assembled objects, a loud trap for stray reads.**

- The GORM models are unexported and per table: `objectRow` (`directory_objects`), `folderRow`,
  `userRow`, `groupRow`, `clientRow`. GORM's embedded structs map to the *same* table and its
  associations write implicitly through hooks, so neither expresses class-table inheritance.
- `Folder`, `User`, `Group`, `Client` stay the exported Go types other packages use, with every field
  they have today, but they are **assembled** by `directory`'s loaders: `loadUsers(tx, cond)` and its
  siblings run one `SELECT` of the common row joined with the kind row (`kind = 1` included) and fill the
  struct. `User(ctx, id)`, `UserByLogin`, `Users(ids)`, `GroupsOfTx` and the other existing read
  functions keep their signatures and go through them.
- **Stray reads fail loudly.** Today 42 sites in `directory`, `auth`, `access`, `oidc`, `web` and the
  seed read users through GORM with `directory.User` as the model (`tx.First(&u, …)`,
  `Model(&directory.User{})`); after the split such a read of `users` alone would fill the moved fields
  with zero values, silently — a zero `FolderID` or `Enabled` feeds access and sign-in. So the four
  exported types implement `TableName()` with a name that is not a table
  (`"use directory loaders: User"`): any GORM query or write through them fails with "no such table" in
  every store test, on every dialect. Each of the 42 sites is ported to a loader or to an explicit column
  read (`auth`'s `password_hash`, `code_window_until` reads and writes go through two small `directory`
  functions, as `email_verified` writes do). A source test in `directory` lists the remaining GORM
  model types and fails if one of the four appears.
- `Object` (today `Locate`'s result) becomes a plain read of one common row, so `Locate` and `kind` are
  **one primary-key lookup** instead of up to four queries.

### 2. Every object stores its full path, leaves included

The owner asked to decide whether a user's, group's or client's own path is stored. **Decided: yes.**
`path` is `/<root>/…/<folder>/<own id>/` for every kind.

What it buys: the prefix test is the same for every kind. "Is o at or below folder X?" is
`o.path` starts with `X.path`, for folders and leaves alike. Without it, the access rules need a second column
for that (the per-kind builder called it `scope_path`: a folder's own path, a leaf's folder's path) and
`LeafPath` in Go at every place a leaf's path is shown, compared or stored (`acl_entries.target_path`
holds leaf paths). With the full path stored:

- `under=S` is a range on one index: `o.path >= '/R/S/' AND o.path < '/R/S0' AND o.id <> 'S'`;
- "the folders above o" are the segments of `o.path` minus the last, in Go (`PathIDs`), for every kind;
- `acl_entries.target_path` has nothing left to copy (Decision 6), and with it the `moved` hook goes.

What it costs: a folder move rewrites the path of **every** object below it, leaves included. Today
it rewrites the moved subtree's folders one statement each (`moveFolder`) and the entries' copies with
one `LIKE` update. After: one statement for everything,

```sql
UPDATE directory_objects SET path = REPLACE(path, '/R/S/E/', '/R/A/E/')
WHERE path >= '/R/S/E/' AND path < '/R/S/E0'
```

`REPLACE` has the same meaning in all three dialects (every occurrence, case-sensitive) and the
README's conventions do not exclude it (they exclude `||`/`CONCAT`, `ILIKE`, upserts, `RETURNING`). It
replaces only the prefix: the old prefix starts with the root's id, which occurs nowhere but at the
start of a path. No transient collision on the unique `path` index is possible: no row has the new
prefix before the move (the destination does not contain the moved folder). Moving `engineering` with
5,000 users below it rewrites 5,000 rows in one statement; the performance gate budgets it (Decision
14). Folder moves are rare administrative acts; listing and checking, which the prefix serves, happen
on every request.

**Rejected: the folder's path in the common row for leaves too** (`scope_path`). It keeps folder moves
cheap, but every prefix test, every rendering of a leaf's path and the access condition would again need
"folder or leaf?" branches, and the upward-read branch would need the target's own path from
somewhere else.

**Paths compare in binary order.** The range form (`>= prefix AND < prefix-with-last-'/'-as-'0'`)
relies on `/` (0x2F) sorting directly before `0` (0x30), which holds under a binary collation:
MariaDB's tables are `utf8mb4_nopad_bin` already, SQLite compares `BINARY` by default, and PostgreSQL
gets `COLLATE "C"` on the column. A B-tree serves `>=`/`<` under any collation; what a locale
collation breaks is the range's **meaning**: it compares punctuation at a later level than letters and
digits, so `/R/S/E/…` need not sort between `/R/S/` and `/R/S0`, and the range would miss or include the
wrong rows. Under `C`, comparison is by bytes, the order the range assumes. (The third review saw index
range scans on `directory_objects_path` in all three dialects.)

The longest path is 16 folders plus a leaf: 1 + 17 × 37 = 630 characters (`VARCHAR(640)` on MariaDB,
2,560 bytes in `utf8mb4`, inside InnoDB's 3,072-byte index limit; today's `folders.path` is
`VARCHAR(600)`).

### 3. Uniqueness, in one table and three dialects

Today's unique keys, and where each lives after:

| Rule today | Column today | After |
|---|---|---|
| a username is unique among users | `users.username_key UNIQUE` | `UNIQUE (kind, name_unique)` |
| a group name is unique among groups | `user_groups.name_key UNIQUE` | the same index |
| a slug (client id) is unique among clients | `clients.slug UNIQUE` | the same index |
| a folder's name is unique among its siblings | `folders UNIQUE (parent_id, name_key)` | `UNIQUE (parent_id, kind, name_key)` |
| an email address is unique among users | `users.email_key UNIQUE` | `UNIQUE (address_key)` |

**Names.** Leaves are unique per kind across the whole directory, folders per parent. In one table that
is a partial unique index (`UNIQUE (name_key) WHERE kind = 1`), which MariaDB lacks. Instead a
**generated column** carries the key only where the global rule applies: `name_unique` is `name_key` for
users, groups and clients and `NULL` for folders, and `UNIQUE (kind, name_unique)` enforces the three
global rules at once. Unique indexes treat `NULL`s as distinct in all three databases, so folders are
not constrained by it; their sibling rule is `UNIQUE (parent_id, kind, name_key)`, which the leaves
satisfy anyway (globally unique implies unique per folder) and which is also the `parent=` listing's
index. The database computes the column (`GENERATED ALWAYS AS (…) STORED` on PostgreSQL and SQLite
≥ 3.31, `AS (…) PERSISTENT` on MariaDB, each indexable); no Go code writes it and no model maps it, so it
cannot drift.

**Email.** Emails are unique, launch URLs are not, and both are an `address`. `address_key` is filled
for users only: it is what the search's prefix match and the uniqueness need, and a client's launch URL
is neither searched today (the Search requirement's `q` lists email, not launch URL) nor case-insensitive
(a URL's path is case-sensitive, so folding it would be wrong). With `address_key` `NULL` for every
client, a plain `UNIQUE (address_key)` is exactly "unique among users" — no generated column needed.
Considered: `UNIQUE (kind, address_key)` with clients' URLs folded in (refuses two clients with the same
launch URL, which is legitimate); keeping the unique copy in `users` (the round-4 shape: two places for
one value).

**Conflict errors.** The existing pre-checks (`userConflict`, `groupConflict`, `slugConflict`, the folder
sibling check) stay, now asking the common table, so the user sees the same field-level message; the
unique indexes are the backstop for a race, and `mapErr` keeps today's field-less `ConflictError` for
`gorm.ErrDuplicatedKey` (fourth review, L-U2): the constraint's name is lost in GORM's translation, and
SQLite names columns, not indexes, so mapping by index name would work on two dialects only.

**One check catches orphans.** `dbtest.Each` (the harness every store test runs through) runs a
consistency query after each test, on each dialect: every common row has exactly one kind row of its
kind (a folder: a `folders` row), no kind row lacks its common row (the foreign key guarantees it), and
every path is its parent's path plus its own id. A write path that forgets one of the two rows fails the
test that exercises it, in whatever package.

### 4. Indexes

| Index | On | Serves |
|---|---|---|
| primary key | `directory_objects (id)` | `Locate`, checks, `IDs`, every join |
| `directory_objects_parent_kind_name` UNIQUE | `(parent_id, kind, name_key)` | folder siblings' uniqueness; `parent=` listings walk it in listing order (within one parent and kind, `name_key` is unique) |
| `directory_objects_kind_name` | `(kind, name_key, id)` | `kind=` listings and the unfiltered listing walk it in listing order (folders' names repeat across parents, hence `id`) |
| `directory_objects_path` UNIQUE | `(path)` | `under=` and the access condition's ranges; the folder expansion of `Holders`; every path is unique because it ends in the object's id |
| `directory_objects_name_unique` UNIQUE | `(kind, name_unique)` | usernames, group names, slugs (Decision 3); also `UserByLogin`'s and `ClientBySlug`'s lookups |
| `directory_objects_address_key` UNIQUE | `(address_key)` | users' emails; `UserByLogin` by email |
| `memberships_group_created` | `memberships (group_id, created_at, id)` | the members listing, newest first (Decision 17) |
| `memberships_user_created` | `memberships (member_user_id, created_at, id)` | the memberships listing; replaces `memberships_user` |
| `client_principals_client_created` | `client_principals (client_id, created_at, principal_id)` | the principals listing |

Unchanged: `acl_entries (principal_id)` (the entry lookup of Decision 11 and the foreign key's index),
`acl_entries UNIQUE (target_id, principal_id, permission)` (now also the target foreign key's index and
`Entries`' lookup), `client_principals (principal_id)`, `memberships (expires_at)`. Removed:
`acl_entries_path` (with `target_path`) and every index of the kind tables but their primary keys: every
"objects in this folder" question — the empty-folder check (`parent_id = ?`), `Holders`' expansion of a
folder principal (`kind = 1` and a path range), the move checks — is asked of the common table.

### 5. Real foreign keys, cascades, and what the code still records

Every reference to a directory object gets a foreign key. Where the code deletes dependent rows by hand
today, the key cascades; where the deletion must be refused, it does not.

| Reference | Today | After |
|---|---|---|
| `directory_objects.parent_id` | (`folders.parent_id → folders`, no cascade) | `→ folders (id)`, **no cascade**: a folder with anything in it cannot be deleted, by the database too |
| `folders.id`, `users.id`, `user_groups.id`, `clients.id` | — | `→ directory_objects (id) ON DELETE CASCADE` |
| `users`/`user_groups`/`clients` `.folder_id` | `→ folders (id)` | column gone (it is `parent_id`) |
| `acl_entries.target_id` | none | `→ directory_objects (id) ON DELETE CASCADE` |
| `acl_entries.principal_id` | none | `→ directory_objects (id) ON DELETE CASCADE` |
| `client_principals.principal_id` | none | `→ directory_objects (id) ON DELETE CASCADE` |
| `client_principals.client_id` | `→ clients ON DELETE CASCADE` | unchanged |
| `memberships.group_id`, `member_user_id` | `→ user_groups`, `→ users`, `ON DELETE CASCADE` | unchanged (they reference the kind tables: a member must be a user, a group must be a group) |
| sessions, grants, avatars, TOTP, passkeys, recovery codes, mail codes, client logos | `→ users`/`clients ON DELETE CASCADE` | unchanged |
| `settings.id` (a client's row; the default's is `uuid.Nil`) | none | **none**: `uuid.Nil` is not an object, so no key can hold; `DeleteClient` keeps deleting the row by hand |
| `settings.signup_folder_id` | none, on purpose ("a deleted folder closes sign-up", `policy.go`) | unchanged |
| `audit_events.target_id`, `actor_id` | none | unchanged: the trail outlives what it names |

Deleting alice is now one `DELETE FROM directory_objects WHERE id = 'alice'`; the database removes her
`users` row, and from there her memberships, sessions, grants and factors (existing keys), and her ACL
entries as target or principal and her admissions to clients (new keys). The third review ran exactly
these cascades on all three databases, inside one transaction, including the circular pair
(`folders.id → directory_objects` cascading, `directory_objects.parent_id → folders` not), and a
non-empty folder refused by the database.

**Hand-written cleanups that become redundant, and the audit they still owe.** A cascade writes no
audit row, so whatever the trail records about cascaded rows is read **before** the delete.

| Cleanup today | Where | After | Audit still written |
|---|---|---|---|
| `unadmit`: deletes the object's `client_principals` rows, records one `client.principals` event per client with reason "`<kind>` deleted" | `clients.go`, called by `DeleteFolder`, `DeleteUser`, `DeleteGroup` | the `DELETE` goes (cascade); the function reads the affected clients and records their events, before the object's delete; renamed `recordUnadmit` | yes, unchanged: one event per client |
| the `deleted` hook: deletes the ACL entries naming the object, returns their count for the detail `acl_entries_removed` | `service.go` → `access/grant.go` | becomes `deleting`: counts the entries only, before the delete | yes, unchanged: the count in the delete event's detail |
| `memberships_removed` count | `DeleteUser`, `DeleteGroup` | unchanged (the memberships cascaded already) | yes, unchanged |
| deleting the kind row (`tx.Delete(&User{}, …)`) | every delete | deletes the common row; the kind row follows | — |
| the `moved` hook: rewrites `acl_entries.target_path` with a `LIKE` | `service.go` → `access/grant.go` | **removed**: there is no copy (Decision 6) | — (the move event is unchanged) |
| `moveFolder`'s per-folder path updates | `folders.go` | one `UPDATE … REPLACE` for the subtree (Decision 2) | the `folder.move` event, unchanged |
| deleting the client's settings row | `DeleteClient` | unchanged (no key possible) | — |

**The counts must match what the cascade removes** (third review, L-T3). `Grant` takes no tree lock and
`DeleteUser`/`DeleteGroup` take none either, so a grant or an admission committing between the count and
the `DELETE` would be cascaded but not counted or audited. So `deleteObject(tx, id)` first **locks the
object's common row** (`SELECT … FOR UPDATE`; SQLite serialises writers with `BEGIN IMMEDIATE` anyway),
then counts and records, then deletes. A concurrent `Grant` or `AddClientPrincipal` naming the object
checks its foreign key against that row, waits for the lock, and fails once the row is gone — the right
answer for it too.

The directory spec's Delete requirement ("Deleting an object SHALL remove every ACL entry naming it as
target or as principal, in the same transaction"; "remove it from every client's principals, audited
as a change of each such client") holds unchanged: the cascades run inside the delete's transaction.

### 6. ACL entries and client principals lose their copies

With a foreign key to the common row, two copied columns have a source to read instead:

- **`acl_entries.target_path` goes.** The entry read of the access condition (Decision 11) joins the
  target's common row (`JOIN directory_objects t ON t.id = e.target_id`) and reads `t.path`. The join is one primary-key lookup
  per entry of the caller, and the caller's entries are few (an index range on `principal_id`).
  `Entries(id)` ("which entries apply to this known object") becomes `target_id = ? OR (inherit AND
  target_id IN (?ancestors))`, the ancestors being the folder segments of the object's path — the same
  shape as today with ids for paths, served by the unique index on `(target_id, …)`. The invariant the
  old code relied on, "every `target_path` is its target's current path" (review L1), now holds by
  construction.
- **`acl_entries.principal_kind` and `client_principals.principal_kind` go.** The kind is the
  principal's common row's `kind`, joined where it is shown; the API rows keep their `principal_kind`
  field, filled from the join. A stored kind could disagree with the object's actual kind; a joined one
  cannot. `access.Entry` keeps a read-only `PrincipalKind` (`gorm:"->"`) filled by the one function in
  `access` that reads entries.

What the schema still does not say, and Go keeps enforcing: a principal is a user, group or folder
(never a client) and `inherit` is set only on folder targets (`Grant`, `grantAsSystem`,
`AddClientPrincipal`). The equivalence fixture asserts both (Decision 20).

### 7. Writes: every write path, and what it touches

Every write keeps running in one transaction with its audit event (`Service.write`). The table lists
each write in `internal/directory` (and the callers outside it) with the rows it writes after this
change. "List columns" are the common row's (Decision 1).

| Write | Common row | Kind row | Notes |
|---|---|---|---|
| `CreateFolder` | insert: kind 0, name, `name_key`, `parent_id`, `path` = parent's path + id | insert `folders (id)` | sibling uniqueness by the index; the existing check stays for the error |
| `UpdateFolder` (rename) | `name`, `name_key`, `updated_at` | — | |
| `Move` → `moveFolder` | the folder: `parent_id`, `path`, `updated_at`; its subtree: one `UPDATE … REPLACE` (Decision 2) | — | `moved` hook removed |
| `Move` → `moveLeaf` | `parent_id`, `path`, `updated_at` | — | `moved` hook removed |
| `DeleteFolder` | `deleteObject`: lock, count, record, delete (cascades) | — | emptiness check (`parent_id = ?` on the common table) stays, the parent key backs it |
| `CreateUser`, `SignUpUser` | insert with the user's list columns | insert `users` (names, password hash, code window) | `userConflict` on the common table |
| `UpdateUser` | the changed list columns (username, display name, email, state, `email_verified` cleared on an email change), `updated_at` | the changed kind columns (given and family name) | |
| `ApproveUser` | `approved_at`, `updated_at` | — | |
| `auth`'s writes: password hash, code window, email verification | `email_verified` through `directory.MarkEmailVerified(tx, id, email)` | `password_hash`, `code_window_until` through `directory.SetPasswordHash` / `SetCodeWindow` | `auth` no longer names the tables; each function updates `updated_at` as today's statement did |
| `DeleteUser` | `deleteObject` | — | memberships count, `recordUnadmit`, `deleting` before |
| `CreateGroup` → `insertGroup` | insert: kind 2, name, description | insert `user_groups (id)` | |
| `UpdateGroup` | name and/or description, `updated_at` | — | |
| `DeleteGroup` | `deleteObject` | — | as `DeleteUser` |
| `CreateClient` | insert: kind 3, slug, display name, launch URL, logo | insert `clients` (OIDC settings, secret hash) | |
| `UpdateClient` | display name, launch URL, logo when changed, `updated_at` | OIDC settings | the slug never changes (`clientSettingsCols` leaves it out) |
| `RotateClientSecret` | `updated_at` | `secret_hash` | |
| `SetClientLogoImage`, `changeLogo` | `logo`, `updated_at` | — (`client_logos` holds the bytes, as today) | |
| `SetAvatar`, `DeleteAvatar` | `updated_at` if today's code sets it | — (`avatars` holds bytes and digest) | |
| `DeleteClient` | `deleteObject` (cascades `clients`, its principals, logo, grants; entries on it) | — | the settings row by hand, as today |
| `AddClientPrincipal` | — | `client_principals` without `principal_kind` | the kind check stays |
| `access.Grant`, `grantAsSystem` | — | `acl_entries` without `target_path`, `principal_kind` | |
| `Bootstrap` (`bootstrap.go`) | through `insertGroup` and `insertUser` | | the admins group, the first admin, the membership |
| the seed (`backend/scripts/seed`) | through the `Service` functions; its direct `email_verified` write (`password.go`) through `MarkEmailVerified` | | |
| `00001_baseline.sql` | the root folder (kind 0, `/R/`) and the admin client (kind 3) | `folders (R)`, `clients (…0002)` | Decision 8 |

The inserts go through one helper per kind (`insertFolder`, `insertUser`, `insertGroup`,
`insertClient`) that writes the common row first and the kind row second (the kind row's key needs the
common row), and the deletes through one `deleteObject(tx, id)`. `kind(tx, id)` and `Locate(tx, id)`
become one lookup on `directory_objects`.

### 8. A fresh baseline, and refusing old databases

**Owner decision (2026-12-06): restart migrations from 00001.** No production deployment exists, so no
upgrade path is written.

- `backend/migrations/{sqlite,postgres,mysql}/` hold one file each, `00001_baseline.sql`, building the
  whole current schema (the state after today's `00028` and Go migration `29`), with this change's
  table, columns, keys and indexes, and the rows the old series inserted: the root folder and the
  admin client, each as a common and a kind row. No settings row: the old series inserts none, the
  default's row is created on first write (`directory/settings.go`), and that stays. Every foreign key
  is named `<table>_<column>_fk` (README).
- The Go migrations `flatten.go` (10) and `codewindow.go` (29), `codewindow_test.go`, and the
  migration tests of `internal/db/migrate_test.go` that exercise old migrations (`TestMigrationFlatten`
  and the like) go. The Go-migration mechanism (`migrations.Go`, `goose.WithGoMigrations`) stays,
  returning none; the README keeps its rules for the next one.
- MariaDB commits each DDL statement at once, so a first start that fails halfway leaves some tables
  and no recorded version. The README's rule for multi-DDL MariaDB files applies to the baseline:
  every `CREATE TABLE` is `IF NOT EXISTS`, every index is declared inside its `CREATE TABLE` or created
  with `CREATE INDEX IF NOT EXISTS`, foreign keys added after both tables exist use MariaDB's
  `ADD CONSTRAINT <name> FOREIGN KEY IF NOT EXISTS` (a rerun is a note, not an error, the third review
  found), the seed rows `INSERT … SELECT … WHERE NOT EXISTS`. PostgreSQL and SQLite run the file in one transaction.
- One circular pair: `directory_objects.parent_id → folders (id)` and `folders.id →
  directory_objects (id)`. SQLite allows a foreign key to name a table created later (keys are checked
  on writes, not at `CREATE`), so both are declared inline; PostgreSQL and MariaDB create
  `directory_objects` first and add its parent key with `ALTER TABLE` after `folders`.
- A one-off check during implementation compares the schema the old series builds with the baseline,
  table by table and dialect by dialect (columns, types, nullability, keys, indexes); the only
  differences allowed are the ones this change lists. The result goes into `tasks.md`.

**Refusing an old database.** Without a check, a 0.2.x database would be misread: its
`goose_db_version` says 29, the new binary knows up to 1, and today's "newer schema refused" message
would claim the *database* is newer than the binary. Worse, a 0.2.x database that had applied only the
old no-op `00001` would be taken as baselined and never built. So `internal/db.Migrate`, before goose
runs, asks two questions: does `goose_db_version` exist with an applied version ≥ 1 (counting
only rows with `is_applied`), and does
`directory_objects` exist (GORM's `Migrator().HasTable`, portable)? Applied versions without
`directory_objects` mean the old series:

```
database was created by PicoIDP 0.2.x or earlier (schema version 29): this version starts a new
schema and cannot upgrade it; recreate the database empty and start again
(development: development/dev reset)
```

and the binary exits non-zero without touching the database. A database of the new series that is
newer than the binary still gets today's message. `directory_objects` is therefore the marker of the
new series; the README notes that a later change renaming it must keep the check working.

Documentation of the break:

- `backend/migrations/README.md`: the baseline replaces the old `00001` no-op paragraph; the Go
  migration paragraph keeps its rules with an empty list; "Never edit a migration that has shipped"
  gains "the series restarted at 0.3.0; databases of the old series are refused".
- `docs/development.md`: after pulling this change, `development/dev reset` on every `DEV_DB` in use
  (`reset` deletes the current database's data and starts again), then the seed; the line about
  migration `00028` ending sessions goes.
- `CHANGELOG.md`, release **0.3.0**, "Upgrade notes" first: **a fresh database is required**; 0.2.x
  databases are refused at start with the message above; there is no upgrade path; recreate it empty;
  **no downgrade**: a 0.2.x binary cannot use a 0.3.0 database (it fails on its own second migration,
  changing nothing). Then the admin API's removals (Decision 16).
- `docs/admin/operations.md`: the upgrade-notes table gets one row for the baseline; the rows of the
  old series stay for history but name versions of the old series.

### 9. `directory.ObjectQuery`: one query object, every filter mixable

`FindQuery` is renamed and widened (`backend/internal/directory/search.go`):

```go
type ObjectQuery struct {
	Kinds       []string    // empty: every kind
	IDs         []uuid.UUID // only these objects
	Q           string      // folded and matched as today
	Under       string      // a folder's path: objects in it or below (folders: below it)
	Parent      *uuid.UUID  // direct children of this folder
	MemberOf    *uuid.UUID  // users currently in this group
	Member      *uuid.UUID  // groups this user is currently in
	PrincipalOf *uuid.UUID  // objects this client lists as principals
	Users       UserState   // UsersAll (zero), UsersActive, UsersAwaiting: filters user rows only
	Allowed     *Condition  // required: the access condition (Decision 11), or Unrestricted()
	After       *uuid.UUID
	Limit       int         // 0: count only
}

// Condition is an SQL boolean over the row alias "o" (directory_objects), with its arguments.
type Condition struct{ SQL string; Args []any }

// Unrestricted is the one Condition that applies no access condition; for trusted callers only.
func Unrestricted() *Condition
```

The query is one statement on the common table, **with no join**: every column a filter, the rank or
the list row needs is in `directory_objects` (Decision 1).

```sql
SELECT o.* [, <q_rank> AS q_rank]
FROM directory_objects o
WHERE (o.id <> ?admin) AND (<filter 1>) AND (<filter 2>) AND …
ORDER BY o.kind, o.name_key, o.id
LIMIT ?
```

Every set field adds one condition:

| Field | Condition | Notes |
|---|---|---|
| `Kinds` | `o.kind IN (?)` | left out when all four are requested |
| `IDs` | `o.id IN (?)` | `Find` refuses more than 500 (`idChunk`) with an error; `Items`, called with unbounded lists (ACL principals and targets, audit pages), chunks by 500 and merges; the API allows 100 |
| `Q` | `o.name_key LIKE ?sub ESCAPE '!' OR o.display_key LIKE ?sub ESCAPE '!' OR o.description_key LIKE ?sub ESCAPE '!' OR o.address_key LIKE ?pre ESCAPE '!'` | `?sub` = `%k%`, `?pre` = `k%`, `k` = `db.Key(q)` escaped (`escapeLike`, unchanged); a `NULL` key matches no `LIKE`, so each kind matches on exactly today's fields (a folder by name; a user by username, display name, email prefix; a group by name, description; a client by slug, display name) |
| `Under` | `o.path >= ? AND o.path < ? AND o.id <> ?` | the folder's path, the same with its last `/` as `0`, the folder's id |
| `Parent` | `o.parent_id = ?` | |
| `MemberOf` | `o.id IN (SELECT m.member_user_id FROM memberships m WHERE m.group_id = ? AND <current m>)` | Decision 15 |
| `Member` | `o.id IN (SELECT m.group_id FROM memberships m WHERE m.member_user_id = ? AND <current m>)` | |
| `PrincipalOf` | `o.id IN (SELECT cp.principal_id FROM client_principals cp WHERE cp.client_id = ?)` | |
| `Users = UsersActive` | `o.kind <> 1 OR (o.enabled = ? AND o.approved_at IS NOT NULL AND (o.expires_at IS NULL OR o.expires_at > ?))` | the `User.Active` rule; other kinds pass |
| `Users = UsersAwaiting` | `o.kind <> 1 OR o.approved_at IS NULL` | |
| `Allowed` | the access condition (Decision 11) | |
| cursor | the keyset chain (Decision 10) | |

These are plain typed columns of one table. The second review's S1 (PostgreSQL typing an untyped `NULL`
placeholder as `text`) cannot occur.

**Every fragment is wrapped in parentheses by the builder, unconditionally** (review C1). GORM v1.31
adds parentheses to a `Where` expression only when its text contains `" OR "` or `" AND "` with single
spaces (`clause/where.go`); a fragment formatted over two lines would be emitted bare, and
`o.id = ? AND A OR B` parses as `(o.id = ? AND A) OR B` — a check would then answer true wherever `B`
holds. The access condition is an `OR` of ranges and id lists, and the user-state fragment is an `OR`
too. So the builder never hands a fragment to `Where` as is: it joins `"(" + fragment + ")"` with
`" AND "` itself. A `Condition` with empty SQL is `1 = 0`, never "no condition". A unit test renders a
query with every filter set (`DryRun`) and checks the bracketing; store tests combine `Allowed` with
`IDs`, `Kinds`, `Parent` and `Q` against the oracles (Decision 20).

**`Allowed` is required** (review M2). A nil `Allowed` is a programming error and returns an error
before any SQL runs; "find nothing" is the condition of a caller without entries (`1 = 0`), not a
missing one. The trusted bypass is the one value `directory.Unrestricted()`, not a boolean that one
copied line in a handler could set. A test in `internal/web` reads the package's sources and fails if
`Unrestricted` or a hand-built `directory.Condition{` appears there: handlers only pass what
`access.Allowed` returns. (`Unrestricted`'s callers are `directory`'s own helpers such as `Items`,
`access` for the root short-cut (Decision 11), and the seed.)

**Kind-specific filters touch only their kind's rows**: with `kind=user&kind=group&awaiting=1` the
groups stay and only users awaiting approval come along. That is what makes them mixable; today
`awaiting` without `kind=user` is refused for want of a meaning. User state is **one** field with three
values (review M3): the API's `inactive` and `awaiting` map to it as "`awaiting=1` → `UsersAwaiting`;
else `inactive=1` → `UsersAll`; else `UsersActive`", so the two can never be AND-ed into an empty set.

**Kinds are never implied.** `member_of` yields user ids, so only user rows can match; with
`kind=group` the result is empty, not an error. Contradictory combinations are empty pages, each filter
being correct on its own; no combination table is kept.

**Loading.** A listing selects whole common rows (`o.*`): that is the list record, and nothing more is
read for searching, ranking, counting or showing a row, apart from the two per-page lookups of
Decision 1 (avatar digests, second factors) by id. A single object (`GET /api/objects/{id}`, `Item`) is
its common row plus its kind row, through the loaders of Decision 1.

### 10. One order, one cursor, one count

Without `q`: `ORDER BY o.kind, o.name_key, o.id` — folders, users, groups, clients, each by the folded
name, then id: today's `/children` order, now for every listing. With `parent` this is a walk of
`(parent_id, kind, name_key)`; with `kind` alone or no filter, a walk of `(kind, name_key, id)`.

With `q`: `ORDER BY q_rank, o.name_key, o.kind, o.id`, `q_rank` being today's `rankSQL` on the common
columns:

```sql
CASE WHEN o.name_key = ?k                       THEN 0   -- name equals q
     WHEN o.name_key LIKE ?pre ESCAPE '!'       THEN 1   -- name starts with q
     WHEN o.address_key LIKE ?pre ESCAPE '!'    THEN 2   -- email starts with q (users; NULL elsewhere)
     WHEN o.display_key LIKE ?pre ESCAPE '!'    THEN 3   -- display name starts with q (users, clients)
     ELSE 4 END
```

That is exactly the order `Service.Search` produces today by merging in Go, so the live search does
not reorder. (`rank` is reserved in MariaDB, hence `q_rank`.) A ranked page reads the matching rows of
one table and sorts them; `q` is not index-served, today or after (`%k%`).

**The cursor** keeps the listing-cursor contract: `after` is the id of the previous page's last
object. The server reads that object through the same filtered query (all filters plus `o.id =
?after`), selecting `kind`, `name_key` and, with `q`, `q_rank`; no row → 400 naming `after`
(`ErrUnknownCursor`, as today). The page then continues strictly after that sort key, written as the
`OR` chain `Find` uses today (`o.kind > ? OR (o.kind = ? AND (o.name_key > ? OR (o.name_key = ? AND
o.id > ?)))`; with `q`, `q_rank` first and its `CASE` repeated with its arguments). Row-value
comparisons (`(a, b, c) > (?, ?, ?)`) exist in all three dialects but MariaDB does not use an index for
them. `rankOf`, the Go copy of `rankSQL`, goes: the cursor's rank is selected from SQL. One page is
`LIMIT limit+1`: the extra row says whether `next` is set, as today.

**Total**: one `SELECT COUNT(*)` with the same filters and no cursor. `limit=0` runs only this. Every
`Item.Path` is the common `path`; `folderPaths` and `LeafPath` at rendering go.

### 11. One access shape: a condition built in Go from the caller's entries

**Owner decision (2026-12-06, after the third review).** Every access question — a listing, its count,
a per-object check, effective permissions, the granting rule — is answered by **one** shape: an SQL
condition over `o` that `access` builds in Go from the caller's entries. There is no `EXISTS` predicate
in production code.

**Building it.** `access` reads the entries of the caller's principal set P with their targets' common
rows, in one statement:

```sql
SELECT e.target_id, e.inherit, e.permission, t.kind, t.path
FROM acl_entries e JOIN directory_objects t ON t.id = e.target_id
WHERE e.principal_id IN (?P)
```

into a value `Grants`, which renders `Condition(p, recursive)` without further queries. For permission
p, from the entries whose permission implies p (`implying(p)`):

| Entry | Contributes | Why it is exact |
|---|---|---|
| recursive, on the folder at path X | `o.path >= 'X' AND o.path < 'X0'` (X with its last `/` as `0`) | "o is at or below the target folder" is "o's full path starts with X" (Decision 2), which is this range under binary order |
| non-recursive, on object T | `o.id IN (…T…)` | it applies to T alone |
| for `read` only, any entry, on target path Y | `o.id IN (…)` of the folders strictly above Y: Y's segments without the last | upward read: "o is a folder whose path is a strict prefix of Y"; every strict prefix of a path that is itself a path is a folder's |
| recursive, on the root, implying p | **the root short-cut**: no access condition at all (`Unrestricted()`); the builder still excludes the admin client | the root's range is every object |

OR-ed, bracketed: `((range 1) OR (range 2) OR o.id IN (…))`. **Held recursively** (`CanRecursively`)
keeps only the recursive ranges (and the root short-cut), no ids, no upward read. No entry → `1 = 0`:
**fail closed**. Before rendering, `Grants` drops, **per rendered (p, recursive)**, ranges contained in
another range and ids inside a range (for `read`, a recursive `read` on `/R/S/` makes one on `/R/S/E/`
redundant; for `write`, a recursive `write` on `/R/S/E/` inside a recursive `read` on `/R/S/` is not, since
the outer one does not imply `write`). Done across permissions it would fail closed (access lost, never
gained) — still a bug, so the equivalence fixture has nested ranges and an id inside a range with
**different** permissions (fourth review, L-U3). A user with 50 entries renders at most
50 ranges and two id lists.

**Scoped to the listing's folder** (fourth review, M-U1). With `parent` or `under`, `Grants` renders the
condition for that folder only: it drops the ranges that neither contain nor lie inside the scope
folder's path and the ids whose path is outside it, and the condition becomes "every object" when one
range contains the scope folder. The rows cannot change: the dropped parts match nothing the scope
filter lets through. It matters on MariaDB, which otherwise walks the long `(kind, name_key, id)` index
to find sparse visible rows: for the caller with 50 entries, a `parent=` page of a folder of 5,000 users
measured **34 ms → 0.53 ms on MariaDB** (PostgreSQL 2.3 → 0.5 ms), the condition shrinking from 11.4 KB
to 3.4 KB, with the same rows. The equivalence test runs every `Parent`/`Under` listing with the scoping
on and off and requires equal sets. `member_of`/`principal_of` pages are not scoped (20–30 ms for a
root administrator on MariaDB; their only caller is the picker exclusion).

**Using it.** Listings and counts AND it onto their filters (Decision 9). A **check** is the same
condition with `o.id = X`:

```sql
-- Can(alice, write, wiki): one statement after the entry read
SELECT COUNT(*) FROM directory_objects o WHERE (o.id <> ?admin) AND (o.id = 'wiki') AND (<cond write>)
```

`Effective` (all permissions on a page of objects) is **one** statement with one column per permission:

```sql
SELECT o.id, CASE WHEN (<cond read>) THEN 1 ELSE 0 END AS p_read, …, CASE WHEN (<cond admin>) THEN 1 ELSE 0 END AS p_admin
FROM directory_objects o WHERE o.id IN (…)
```

`Effective` binds eight conditions plus its ids; it chunks the ids so that a statement stays below
30,000 parameters (SQLite's limit is 32,766), with 500 ids per chunk as long as the conditions are short
(fourth review, L-U5).

The granting rule (`mayWrite`, `Revoke`) reads P **uncached** (`expand(tx, …)`) and the entries inside
the write's transaction, then checks `acl` and p on the target and `read` on the principal the same way.

**Why the `EXISTS` predicate went** (third review, H-T1, measured on MariaDB 11.8.9, PostgreSQL 17 and
SQLite 3.51 with 20,000 users, 500 groups, 201 clients, 2,000 entries). The round-4 design used a
correlated `EXISTS` over `acl_entries` as the deciding predicate, with this Go-built derivation in
front of it as a "pre-filter" that could only remove rows. The `EXISTS` costs **15–35 µs per candidate
row**, and a count or a ranked page evaluates it on every candidate. For a narrow delegate the
pre-filter leaves few candidates (page 1.5–4.4 ms); for a root administrator it is a range over the
whole table and removes nothing:

| Statement | `EXISTS` behind the pre-filter | the condition alone | Budget |
|---|---|---|---|
| root admin, active users, count | PostgreSQL 403–472 ms, MariaDB 293–428 ms, SQLite 145–188 ms | 14 / 31 / 13 ms | 50 ms |
| caller with a recursive `read` on a top folder (6,740 users), count | 628 / 423 / 154 ms | 11 / 37 / 25 ms | 50 ms |
| root admin, `parent=` a folder of 5,000 users, count | 311 / 107 / 17 ms | 6 / 14 / 5 ms | 50 ms |
| root admin, `member_of` a group of 2,048, page | 61 / 48 / 13 ms | 8 / 20 / 7 ms | 20 ms |
| root admin, `kind=user` first page, SQLite | 150–213 ms (plan flip: an `OR` of path ranges, then a sort of all rows) | 0.06 ms (root short-cut: the `(kind, name_key, id)` walk) | 20 ms |

(The third review also confirmed that the two give **the same rows** in every case it ran: given the
caller's entries, the derivation is not a superset of the predicate, it *is* the predicate, rule by rule,
as the table above argues.)

**Why one shape, not "the condition for listings, `EXISTS` for checks".** The review offered both; for
checks the `EXISTS` measured 0.3–2.3 ms, fine on its own. But two shapes are two implementations of the
Permission check again — the drift this change exists to remove: a check that says yes for an object
no listing shows, or a listing that shows an object its check refuses. With one shape, "listed" and
"allowed" are the same rendered SQL by construction, and the equivalence test (Decision 20) only has to
prove one production path. The `EXISTS` form survives where it is useful: as a **second, independent
oracle** in that test, written directly from the spec's rule.

**Freshness.** The entries are read just before the statement that uses them, not inside it, as today's
`Reach` does; within the spec's allowance ("within 5 seconds"), and the principal set is cached for 5
seconds anyway. A stale range fails closed: after a move, the moved folder's old prefix contains its own
id and matches nothing. Only the upward-read ids can be one request stale, as today. The granting rule
reads everything inside its transaction.

**One invariant** the condition relies on, written in `condition.go`'s comment and asserted by the
equivalence fixture (review L1): `inherit` is set only on folder targets (enforced by `Grant` and
`grantAsSystem`). A recursive entry on a leaf would render a range covering the leaf alone, which is
what a non-recursive entry does — harmless, but the old code matched it differently, so the fixture
forbids it.

`access` exposes

```go
// Allowed is the condition "the caller holds p on o" (held recursively when recursive), for
// directory.ObjectQuery.Allowed.
func (s *Service) Allowed(ctx context.Context, userID uuid.UUID, p Permission, recursive bool) (*directory.Condition, error)
```

and, for handlers that need several permissions for one request, `Grants(ctx, userID)` once and
`Condition` per permission.

Each rule of `access/*.go`, as a case of the condition:

**(a) Direct entry.** dave holds a non-recursive `create` on `apps` (A). `Can(dave, create, apps)`:
`o.id = A AND (o.id IN (A))` ✓. On `apps/tools` (T): `T ∉ {A}`, and no range ✗.

**(b) Recursive entry.** carol holds a recursive `credentials` on `staff/engineering` (`/R/S/E/`): the
range `['/R/S/E/', '/R/S/E0')`. alice (`/R/S/E/alice/`) is in it ✓, so `credentials` and (it implies it)
`read`. A user in `staff/sales` (`/R/S/L/…`) ✗. The folder `engineering` itself (`/R/S/E/`) ✓.

**(c) Upward read.** bob holds only a recursive `write` on `staff/engineering`. `read` on `staff`: the
upward ids of `/R/S/E/` are `{R, S}` ✓. `write` on `staff`: no upward ids for `write` ✗. The group
`oncall` in `staff`: not in `{R, S}` ✗. dora's only entry is a non-recursive `members` on the group
`eng-admins` (`/R/S/E/eng-admins/`): upward ids `{R, S, E}`, so `engineering`, `staff` and `/` ✓, alice ✗.
Revoking the entry removes it from the next read; nothing is cached.

**(d) The caller's principals.** P comes from `expand` (Decision 12). "Folder principal": `staff`
holds a recursive `read` on `apps`; alice's P holds S ✓. "Through a group's folder": zoe sits in
`contractors` but is in `wiki-editors`, which sits in `staff`; P holds S through the group ✓. The root
folder as principal: R is in every existing user's P, so an entry naming R reaches everyone. An expired
membership is not in P. A user that does not exist has P = ∅ → `1 = 0`.

**(e) Recursively held** (`CanRecursively`; the audit and statistics ask "admin recursively on the
root"). erin holds `acl` and `admin` on `apps` through non-recursive entries only: no ranges ✗. A root
administrator: the root short-cut ✓.

**(f) The granting rule** (`grant.go`), inside the transaction: `mayWrite` = `acl` and p on the target,
two conditions AND-ed in one statement; `read` on the principal, one more. "acl alone cannot hand out
admin": no entry implies `admin` ✗. "Folder above as principal": `read` on `staff` from (c) ✓.

**(g) Moves** (`CanMove`): `admin` on the object (held recursively for a folder) and `create` on the
destination, which must be a folder (`admin.go:72` keeps that check): two checks, as today.

**(h) Who an object stands for** (`StandsFor`): expansion of another user, not an object question;
it keeps calling `expand`.

**(i) Roots** (`GET /api/session`, the profile app's admin link): a question about the caller's
entries, not about objects. Unchanged but for reading `t.path` instead of `target_path`.

**(j) Applicable entries** (`Entries`, `EntriesFor`, hence `Holders`): "which entries apply to this
known object" is a lookup of known ids (review M1): `target_id = ? OR (inherit AND target_id IN
(?ancestors))`, the ancestors being the folder segments of the object's path, on the unique index
`(target_id, …)`.

**(k) Self-service** (`CanUpdateUser`, `CanChangeAvatar`): the short-circuits for one's own profile
fields stay; the rest calls `Can`.

**(l) Not objects**: the built-in admin client is excluded by id in every statement, the root short-cut
included, so `Can` on it is false, as `Locate`'s `ErrNotFound` makes it today. A missing object has no
row: false.

### 12. Where the line between `access` and `directory` runs

`directory` sits below `access`. `directory` owns `directory_objects`, the builder and the `o.` column
contract (documented on `ObjectQuery`: `o.id`, `o.kind`, `o.path` are what a `Condition` may use); it
composes `Allowed` as one more bracketed `AND` and knows nothing of ACLs. `access` owns `acl_entries`,
the condition's rendering and the principal set, and evaluates decisions only through
`directory.Query`/`Service.Find`, so "is this object in the query for the caller?" is the same code path
whether search or `Can` asks. That `acl_entries` has foreign keys into `directory_objects`, and that
`access` joins the target's common row to read its path, are schema facts, not Go dependencies of
`directory` on `access` (the `deleting` hook counts for it).

**The principal set stays computed in Go and cached.** P is bound as `principal_id IN (…)` — 6 ids for
alice, a few hundred for a user in hundreds of groups. `expand` gets simpler: the user's and its groups'
common rows carry their full paths, so one query returns those paths, and the folders of P are their
segments without the last (`PathIDs`), where today it reads `folder_id`s and then the folders' paths.
(Taking the last segment by mistake would add the user's or group's own id, which is in P anyway; a
mistake that matters, such as dropping the groups' folders, turns the equivalence test red, which
compares `expand` with the copied `oldExpand`, Decision 20.) Rejected: P as an SQL subquery, nested in every row's condition; the
5-second cache, which saves the expansion's queries on every admin request but the first, would have
nothing left to cache. The membership rule still lives once (Decision 15): `expand` reads groups through
`GroupsOfTx`.

### 13. Which call sites switch

| Call site | Today | After |
|---|---|---|
| `directory.Locate`, `kind` | up to 4 queries | 1 primary-key lookup |
| `access.Can` | `Locate` (≤ 4 queries) + `holds` (1) | the entry read + 1 statement `o.id = X AND <cond>` |
| `access.CanRecursively` | `Locate` + `holds` | the same, recursive condition |
| `access.CanMove` | 2 × `Locate` + 2 × `holds` | the entry read + 2 statements (+ the destination's kind) |
| `access.Effective(paths)` | 1 query (+1 for upward read) per 500 paths | the entry read + 1 statement per 500 ids, one `CASE` column per permission |
| `access.Reach` + `directory.inReach` | Go → SQL, the listing filter | **removed**; the derivation is now the one access shape (`Grants.Condition`) |
| `access.holds` | the per-object check | **removed** |
| `access.Grant`, `Revoke` (`mayWrite`) | 2–4 × `holds` in the transaction | the entry read + 1–2 statements in the transaction |
| `access.Entries`, `EntriesFor`, `Roots`, `StandsFor`, `EntriesOf` | by `target_path` | by `target_id` and the target's `path`; otherwise unchanged |
| `access.Holders` | its own membership condition; folder principals expanded through `users.folder_id IN (…)` | `directory.CurrentMembership`; folder principals expanded with `o.kind = 1` and the folder's path range on the common table (index `directory_objects_path`) |
| `access` hooks `moved`, `deleted` | rewrite paths; delete entries and count | `moved` removed; `deleting` counts only |
| `web.search`, `web.children` | `Reach` + `Find`/`Search`/`Children` | `Allowed` + `Find` |
| `web.relations` (members, memberships) | `relationPage` with `ReadReach` | mapping listings (Decision 17) |

`Effective` keeps its signature (`paths` → `map[string]Set`): the last id of each path is the
object's id (`PathIDs`); the callers in `web` keep keying by path.

**Per-request cost on the hot path.** Every admin request naming an object runs `targetOf`: `Locate`
(now 1 lookup instead of up to 4) + `Effective` (the entry read + 1). A listing page adds its count and
its page statement on one table, the two per-page enrichment reads and one `Effective`. The condition is
a handful of range and id tests per row: its cost grows with the caller's entries (after `Grants`
dropped the redundant ones), not with the directory.

**OIDC paths do not touch it.** `internal/oidc` does not import `internal/access`: client admission
(`gate.go`), the groups claim and `Applications` read `client_principals`, memberships (`GroupsOfTx`)
and users through `directory`'s loaders. They see this change through the current-membership condition,
whose meaning is unchanged, through the loaders (a user's folder is the common `parent_id`), and through
`client_principals` losing `principal_kind` (a folder principal is a join on `kind = 0`). Sign-in calls
`access.Holders` only to notify sign-up approvers.

### 14. Performance gate: 20,000 users, three databases, a budget

A test, `backend/internal/directory/perf_test.go`, skipped unless `IDP_PERF=1`, run through
`development/dev test` on SQLite, PostgreSQL and MariaDB, generates **through the `Service` write
functions** (so the same generator runs on the old schema and on the new one): 200 folders up to depth
5; 20,000 users (5,000 in one folder); 500 groups with 30,000 memberships (one group of 2,000); 200
clients with 1,000 principals (one client with 2,000); 2,000 ACL entries. Callers: a root administrator
(one recursive `admin` on `/` through a group), a delegate with a recursive `read` on a top folder of
about 6,500 objects (the "wide" caller the third review added), a narrow delegate whose only entry is a
recursive `read` on one folder of 100 users, a caller with one non-recursive entry on a group, and a user
holding 50 entries through groups.

Each case runs warm, median of 5, per statement:

| Case | Budget |
|---|---|
| `Can`, `CanRecursively` (each caller, a user, a group, a folder deep down), entry read included | 5 ms |
| `Locate`; a single-object load (common + kind row) | 5 ms |
| `Effective` on a page of 50 objects and the folders above them | 20 ms |
| `Entries`, `Holders` on a deep user and on a folder principal | 20 ms |
| `parent` page across kinds (the folder of 5,000 users), first page and with a cursor | 20 ms |
| `kind=user` page, unfiltered, first page and with a cursor deep in the list | 20 ms |
| `q`-ranked page across kinds, first page and with a cursor: `q=al`, `q=u05` (thousands of matches), `q=smith` | 20 ms |
| `member_of` page (the group of 2,000), `member`, `principal_of` | 20 ms |
| the three mapping listings, with and without `q`, first page and with a cursor | 20 ms |
| the count of each listing above | 50 ms |
| create, rename, move and delete of a user (one with 50 memberships, 5 entries, 3 admissions) | 20 ms |
| move of a folder holding 5,000 users and 20 folders | 1 s |

**Today's numbers come first.** The harness is written and run against today's code and schema before
the baseline lands (tasks 2.1), and the numbers go into `tasks.md`. Where today's code answers the same
question (`Find` with `kind`, `Search`, `Children`, `relationPage`, `Can`, `Locate`, the writes), the
new one must be no slower than **the larger of twice today's time and the absolute budget** (a relative
rule alone cannot be met where today takes 0.12 ms). A case over budget stops the change at that task
until it is fixed or the owner accepts the number. The gate runs again at the end of implementation
(absolute budgets only), and stays in the repository as `IDP_PERF=1` for a pre-release run.

**What the third review measured, and what is expected now.** On the round-4 schema with the access
condition alone (Decision 11): counts 5–37 ms, `member_of`/`principal_of` pages 6–20 ms, mapping
listings 1–19 ms, the 5,000-object folder move 47–133 ms, checks 0.3–2.3 ms. The one case that missed
was the **`q`-ranked cross-kind page** (review M-T1): MariaDB 48–75 ms with the three kind tables
`LEFT JOIN`ed for the keys and the rank, 28–43 ms with semi-joins, against 10–13 ms for today's
`LIKE` scan of `users` alone (PostgreSQL 19–25 ms against 5–13 ms; SQLite 26–35 ms against 28–29 ms).
The cost was the joins: per candidate row, up to three primary-key lookups. **Decision 1 removes them**:
every key and every rank input is a column of the one table, so a ranked page is one scan of about
21,000 rows with four `LIKE`s each — the shape of today's users scan, over 5 % more rows. Expected:
MariaDB 11–16 ms, PostgreSQL 6–15 ms, SQLite near today's 28–29 ms (inside "twice today"). To measure,
per dialect: the ranked page and its count for the root administrator and the wide caller, with `q=u05`
(many matches across users), `q=smith` (display names) and `q=al` (all kinds), first page and with a
cursor; today's `Service.Search` on the same data as the comparison.

### 15. "Current membership", once

A membership is **current** at `now` when it has not expired: `expires_at IS NULL OR expires_at >
now`. Today this is written out in `GroupsOfTx`, `relationPage`, `access.Holders`, and once more,
unused, as `notExpired`. It becomes one exported function in `internal/directory/memberships.go`:

```go
// CurrentMembership is the condition "membership row m is current at now", for alias m.
func CurrentMembership(m string, now time.Time) (string, []any)
```

used by **every reader of current memberships**: `GroupsOfTx` (hence `expand`, every decision, and
`oidc`), the members and memberships listings, the `member_of`/`member` filters and `access.Holders`.
Other readers of memberships are correctly not "current" readers and do not use it (review L2):
`AddMember` and `RemoveMember` (look up the row of a pair, expired or not), `DeleteUser`/`DeleteGroup`
(count rows for the audit detail), `PurgeExpired` (reads expired rows). `membership-history` must
revisit those five as well as add `AND m.removed_at IS NULL` to this one place.

### 16. The API: `GET /api/search`

Parameters (the API's lowercase snake_case style; `under` set the pattern):

| Parameter | Values | Default |
|---|---|---|
| `q` | 0–100 characters | none |
| `kind` | `folder`, `user`, `group`, `client`; **repeatable** | every kind |
| `id` | an object id; **repeatable**, at most 100 | none |
| `under`, `parent`, `member_of`, `member`, `principal_of` | an object id, at most once each | none |
| `permission` | one of the eight | `read` |
| `inactive` | `0`, `1` | `0`: users active only |
| `awaiting` | `0`, `1` | `0` (`1` wins over `inactive`) |
| `after` | an object id | first page |
| `limit` | 0–200 | 50 |

Answer, always: `{items, next, total}`.

**`kind` and `id` repeated, not comma lists.** `?kind=user&kind=group` is what `url.Values` (Go) and
`HttpParams` (Angular, an array value) produce and parse natively; a comma list would need its own
splitting and its own rule for `kind=user,`. Every other parameter given twice is a 400 naming it.

**`id`** resolves objects named elsewhere (mapping rows, Decision 17). At most 100: the admin app's
largest page is 100, and 100 ids are about 4 KB of query string, well inside common proxy request-line
limits (nginx's default buffer is 8 KB, which 200 ids would nearly fill). It returns the readable
objects among the ids, through the same access condition; ids the caller cannot read, or that name nothing,
are simply absent. It mixes with every other filter like the rest.

**Named objects.** `under`, `parent`, `member_of`, `member` and `principal_of` name an object that must
exist, be readable, and be of the kind the parameter takes (a folder, a folder, a group, a user, a
client); otherwise **403, alike** — today's rule for `under`. A wrong kind is 403 rather than 400 so
that the kind of an unreadable object cannot be probed.

**Every request pages the same way.** The no-`kind` mode (unpaged, at most 50, `q` at least 2
characters, `after`/`limit` refused) goes: with one cross-kind order it is the general case with
`limit=50`. The 2-character minimum stays in the admin app's top-bar search, where it belongs.

**Worked requests** (caller holds `read` on the whole directory unless said otherwise):

| Request | Statement | Result |
|---|---|---|
| Folder page of `staff`, page 2: `?parent=S&inactive=1&after=<engineering>&limit=2` | `o.parent_id = 'S'`; cursor (0, `engineering`, E); `ORDER BY o.kind, o.name_key, o.id LIMIT 3`, a walk of `(parent_id, kind, name_key)` | `hr`, `sales`; `next` = `sales`, since the groups `oncall` and `wiki-editors` follow |
| Folder tree under `staff`: `?parent=S&kind=folder&limit=200` | `o.parent_id = 'S' AND o.kind IN (0)` | the sub-folders; the tree no longer pages until the first non-folder |
| `kind=user&limit=25&after=<bob>` | `o.kind IN (1)`, the active state on the same row, keyset after (1, `bob`, B) | a walk of `(kind, name_key, id)`, as today's walk of `username_key` |
| `?principal_of=<crm>&kind=user&kind=group&q=al&inactive=1` | `o.id IN (SELECT cp.principal_id …)`, `o.kind IN (1, 2)`, `<q>` with users and groups joined; order `q_rank, name_key, kind, id` | `alice` (rank 1), then a group whose description contains `al` (rank 4) |
| `?member_of=<wiki-editors>&parent=E` | `o.id IN (SELECT m.member_user_id … <current>)` and `o.parent_id = 'E'`; users active | `alice`; not `zoe` (in `contractors`) |
| `?member=<alice>&kind=group` | `o.id IN (SELECT m.group_id … <current>)`, `o.kind IN (2)` | `eng-admins`, `wiki-editors`; not `oncall` (expired) |
| carol, recursive `write` on `staff`: `?permission=write&under=R&kind=user` | `(<cond write>)`: the range `['/R/S/', '/R/S0')`; `o.path >= '/R/' AND o.path < '/R0' AND o.id <> 'R'`, active | the active users in `staff` and below |
| live search: `?q=ali&inactive=1&limit=8` | `<q>` and `q_rank` on the common columns | a folder `ali` (rank 0), `alice` (1), `zed` (email `ali@example.org`, 2); not `admin` (email `admin@acmealias.org`) |
| resolving a members page: `?id=U1&id=U2&id=U3&inactive=1&limit=3` | `o.id IN (U1, U2, U3)` | the readable ones among the three; an unreadable one is absent |
| bob (only `staff/engineering`): `?parent=S` | `(<cond read for bob>)`: one range `/R/S/E/`, upward ids `{R, S}` | `engineering` only (upward read), total 1 |
| `?member_of=<alice>` | — | 403: `alice` is not a group |
| carol: `?parent=<finance>` | — | 403: carol cannot read `finance` |
| `?parent=S&parent=A` | — | 400 naming `parent` |

### 17. Relation listings return mapping rows

**Owner decision (2026-12-06).** Three endpoints list the rows of a relation, not the related
objects:

| Endpoint | Anchor (needs `read`) | Row fields | Filters | Cursor |
|---|---|---|---|---|
| `GET /api/groups/{id}/members` | the group | `id`, `group_id`, `member_user_id`, `expires_at`, `note`, `created_at` | `q`, `expiring` | the membership's `id` |
| `GET /api/principals/{id}/memberships` | the user (other kinds 404, as today) | the same | `q`, `expiring` | the membership's `id` |
| `GET /api/clients/{id}/principals` (new; replaces the embedded array) | the client | `client_id`, `principal_id`, `principal_kind` (from the principal's common row), `created_at` | `q`, `kind` (repeatable) | `principal_id` (unique within the client) |

Each answers `{items, next, total}` with the listing cursor's `limit` (1–200, default 50). The
existing `POST`/`DELETE` routes of the same paths are unchanged. A row names the related object by id
(and kind), **readable or not**; the row never carries the related object's name or attributes.

**The admin app loads the objects separately**: a page of mapping rows, then one
`GET /api/search?id=…&id=…&inactive=1&limit=<n>` for that page's related ids (`inactive=1`, or an
inactive member would look unreadable). Ids the search does not return are shown as an **unreadable
reference**: the kind and a shortened id, no name, no location — and the row stays removable
(`DELETE /api/groups/{g}/members/{u}`, `DELETE /api/clients/{c}/principals/{p}`), since removal needs
only `members`/`write` on the anchor, as today. A page costs two requests; the second is one
statement with an `IN` list of at most the page size.

**Behaviour change, deliberate:** today the members and memberships listings and the embedded client
principals name unreadable related objects by **name** (admin-ux Decision 9: id, kind and name), and
the members listing's `q` matches their names. After this change, names of objects the caller cannot
read are not exposed anywhere in these listings; a mapping row names them by id and kind only. (ACL
entry listings, which show principals and targets to holders of `acl`, are not touched by this change.)

**Order: newest mapping first**, `created_at DESC`, then the cursor column `DESC`, served by the
`…_created` indexes of Decision 4. Considered and rejected:

- *By the related object's name* (today's order). Without returning the name, the position still
  tells it: an unreadable member listed between `alice` and `bob` has a name between them, and paging
  with a known cursor narrows it further — the leak this change closes, re-opened through the order.
- *By the related object's id.* Ids are UUIDv7, so this is the related object's creation time, which
  is meaningless to an administrator and still says something about objects one cannot read.
- *Oldest first.* Equivalent in what it reveals (nothing beyond the row's own `created_at`, which it
  carries anyway); newest first puts the recent changes an administrator usually checks on page 1.

Ties on `created_at` are broken by the cursor column descending: the membership's own id, or for a
client principal the principal's id (a UUIDv7, so the principal's creation time — the signal rejected
above for the main order). Ties are rare (rows added in the same microsecond, e.g. by the seed); the
tie-break reveals no more than which of two principals added in the same instant is older. Accepted.

`created_at` of a membership is the first addition; a renewal updates `expires_at` and `note` in place
and keeps the row's place. (`membership-history` will make each period its own row.)

**`q` on a mapping listing matches readable related objects only**, as the search matches them: the
related object's common row is joined by primary key under the alias `o`, and the builder's own `q`
fragment and the caller's `read` condition are applied to it, so only the anchor's own rows are tested
and no kind table is read:

```sql
SELECT m.* FROM memberships m
JOIN directory_objects o ON o.id = m.member_user_id          -- only with q
WHERE m.group_id = ? AND (<current m>) [AND (m.expires_at IS NOT NULL)]
  AND (<q>) AND (<cond read>)                                -- only with q
  AND (<cursor: created_at, id>)
ORDER BY m.created_at DESC, m.id DESC LIMIT ?

SELECT cp.client_id, cp.principal_id, o.kind AS principal_kind, cp.created_at
FROM client_principals cp JOIN directory_objects o ON o.id = cp.principal_id
WHERE cp.client_id = ? [AND o.kind IN (?)] [AND (<q>) AND (<cond read>)] AND (<cursor>)
ORDER BY cp.created_at DESC, cp.principal_id DESC LIMIT ?
```

The previous design needed one correlated `EXISTS` per principal kind here, each over its kind's
source; with the common table it is one join. An unreadable member never matches a non-empty `q`
(today `q=uma` found unreadable uma by name).

What a members row no longer carries: today the members listing renders each readable member with its
email, verification, avatar, state and factors (TOTP, passkeys). Those now come from the resolving
search: the list record carries email, verification and state, and the avatar digest and factors are
its two per-page reads (Decision 1); the admin-ui scenarios "Factors of
members" and "Unverified member" keep holding, and the admin-api scenarios that asserted them on the
members listing go.

**The two ways in, and how they divide the work:**

- The **mapping listing** is the relation itself: complete (every row, readable or not), with the
  row's own fields (expiry, note, when added), for looking at and editing the relation. The group page,
  the user page's memberships and the client's "Who may sign in" use it.
- The **search's relation filters** (`member_of`, `member`, `principal_of`) give *objects* reachable
  through a relation, readable only, mixable with `kind`, `q`, `parent`, `under`, `permission` and user
  state — "the active members of `wiki-editors` in `staff/engineering`". Their only caller in the admin
  app is the client editor's picker exclusion below (review L7); they are kept because the owner asked
  for them and they cost one row each in Decision 9's table. Like every search, they list active users
  unless `inactive=1`.

`directory`: `MemberPage`/`MembershipPage`/`relationPage` become `MembershipRows(ctx, MappingQuery)`
and `ClientPrincipalRows(ctx, …)`; `Service.ClientPrincipals` is removed, its callers (the seed's
`plan.go`, the oidc and directory store tests) use `Find` with `PrincipalOf` and `Unrestricted()`. The
client object carries neither `principals` nor a count: the listing's `total` counts every principal.

**The client editor's add picker excludes principals already listed** across all pages, not only the
shown page: the editor asks `GET /api/search?principal_of={client}&kind=…&q=…` alongside the picker's own
search and leaves those ids out (both readable-only; an unreadable principal cannot be picked anyway).
Without it, picking a listed principal on another page would be a silent no-op (200, no event).

### 18. The admin app

| File | Change |
|---|---|
| `admin-api.ts` | `SearchQuery`: `kinds?: Kind[]` (replacing `kind`), `ids`, `parent`, `member_of`, `member`, `principal_of`; `search()` always a `Page`; `children()` removed; `Member`/`Membership` become the mapping rows; `clientPrincipals(id, q)` added; `ClientObj.principals` removed; a helper `resolve(ids)` → `Map<id, DirObject>` (one search with `id`, `inactive`) |
| `folder-attrs.ts` | `paging.load((after, limit) => api.search('', { parent: id, inactive: true, after, limit }))` — `inactive` because the folder page lists users of every state, as `/children` did |
| `tree-store.ts` | `load(id)`: `search('', { parent: id, kinds: ['folder'], limit: 200 })`, following `next`; the "pages until the first non-folder" loop goes. The Move dialog's picker browses through `TreeStore` |
| `relations.ts` | pages of mapping rows, each page resolved with `resolve`; unreadable rows as references (kind, short id) offering Remove only (renewing needs `read` on the member, which the caller lacks); newest first; `loadCurrentGroups` reads `group_id` from the rows, no resolving |
| `client-editor.ts` | "Who may sign in" as a `Paging` list over `clientPrincipals`, resolved per page, with a kind filter and a text filter and the pager last in its toolbar; unreadable principals as references, removable; the empty state from `total` 0; reload after add/remove; the add picker excludes listed principals through `principal_of` (Decision 17) |
| `search.ts`, `live-search.ts` | pass `inactive: true` (today's no-kind mix had every user state) and a `limit` (50, `SHOWN`); otherwise unchanged |
| `picker.ts`, `overview.ts`, `object-list.ts`, `admin-api.ts` counts | `kind: k` → `kinds: [k]`; still one request per kind (review M4: one cross-kind request would offer only folders on focus); no behaviour change |

Search items carry the **list record** (Decision 1) with the caller's permissions, the folder line,
and a user's avatar and factors — not every attribute: a client's redirect URIs, grant types and TTLs, a
user's given and family names and code window come from `GET /api/objects/{id}`. Task 8.1 checks every
consumer of search items for a field outside the list record (the object pane already loads the object
itself). Otherwise the admin app sees nothing of the storage change.

### 19. "Add the join to the ACL tables as well": the interpretation

The owner's words: "a solid query builder should be able to handle any of these, and add the join to
the ACL tables as well". The round-4 reading was a correlated `EXISTS` against `acl_entries` inside
every listing statement. The third review measured its price per row (Decision 11), and the owner chose
the shape that does the join **once per request, not once per row**: `acl_entries JOIN
directory_objects` (each entry with its target's path) is read first, and what it returns becomes the
listing's condition. The ACL tables still decide every listing and every check, through one join; the
listing statement itself stays a filter on one table. A literal `JOIN acl_entries` inside the listing
would multiply object rows per matching entry, need `DISTINCT`, and break `COUNT(*)` and the keyset; an
implementer must not add one (review L8). The relation filters (`member_of`, `member`, `principal_of`)
stay semi-joins (`o.id IN (SELECT …)`), which keep each object once.

**Not read as**: a new filter over entries ("objects targeted by entries of principal X",
`granted_to=<X>`). It has no caller; `GET /api/principals/{id}/acl` already lists a principal's entries
with permission and recursion, which a bare object list would lose.

### 20. Proving nothing changed, then deleting the old code

The proof is a store test, `backend/internal/access/equivalence_test.go`, run by `development/dev
test` on SQLite, PostgreSQL and MariaDB (`dbtest.Each`). It compares **three** answers to every
question: the production condition (Decision 11), an `EXISTS` predicate written directly from the
spec's rule, and the old Go decision logic. The schema changes under the test, so the old logic is split
into its **decision logic**, kept verbatim, and a **snapshot loader**, the only part that knows the
schema.

1. **The directory**, built through the `Service` write functions (so the same builder runs on both
   schemas): a **fixed prefix** of hand-built cases the review listed, then a generated part.
   Fixed: an entry whose principal is the root folder; a recursive entry on the root (the short-cut);
   a non-recursive entry on the root; a recursive and a non-recursive entry on the same folder; nested
   recursive entries (one range inside another) and an id inside a range, with the same and with
   different permissions; an entry on a leaf in the root folder; upward read
   through four levels; a caller in no group; a caller id that names no user; an expired membership in
   a group that holds entries; a folder principal above a group's folder; entries on clients. Generated
   (`math/rand`): about 15 folders up to depth 4; 20 users (one disabled, one awaiting, one expired); 6
   groups with about 25 memberships, two expired; 4 clients; about 40 entries of random permission,
   random `inherit` on folder targets, principals of all three kinds, targets of all four kinds. Then
   **a few moves after the grants** (a folder with entries and leaves below it, a user with an entry
   on it), so that paths have been rewritten — by the `moved` hook today, by the subtree `UPDATE …
   REPLACE` after. **Three seeds**: one fixed, two more from `IDP_EQUIV_SEEDS` for local fuzzing (a
   failure prints its seed).
2. **The invariants**, asserted on the fixture: `inherit` only on folder targets; no client as a
   principal; every path is its parent's path plus its own id.
3. **Oracle 1, the old code** (`access/oracle_test.go`): `oldExpand`, `oldRoots`, `oldHolds`,
   `oldEffective`, `oldReach` + `oldInReach`, `oldMayWrite`, `oldCanMove`, `oldEntries`, `oldHolders`,
   their logic copied verbatim and
   their reads replaced by reads of an in-memory **snapshot** (every object's id, kind, path and folder;
   every entry with its target's path; every membership), loaded once per comparison by
   `loadSnapshot(tx)`.
4. **Oracle 2, the `EXISTS` predicate** (`access/exists_test.go`): the rule as SQL, per row —
   `applies` (`e.target_id = o.id OR (e.inherit AND SUBSTR(o.path, 1, LENGTH(t.path)) = t.path)`),
   `appliesRecursively`, and for `read` `below` (`o.kind = 0 AND LENGTH(t.path) > LENGTH(o.path) AND
   SUBSTR(t.path, 1, LENGTH(o.path)) = o.path`), inside `EXISTS (SELECT 1 FROM acl_entries e JOIN
   directory_objects t ON t.id = e.target_id WHERE e.principal_id IN (?P) AND …)`. It is slow (Decision
   11) and correct, and it shares no code with the condition but the principal set.
5. **The comparison.** The principal set first: for every user of the fixture, the new `expand`
   (uncached) equals `oldExpand`, and `Roots` equals `oldRoots` (fourth review, M-U2: a wrong P would
   feed all three answers alike and leave them agreeing). Oracle 1 then runs on `oldExpand`'s P, the
   condition and the `EXISTS` oracle on the new `expand`'s, and each answer is equal across all three:
   - for every caller × permission × object: `Can`; `CanRecursively`; `Effective` on all paths at once;
   - for every target × permission × recursive flag: `mayWrite`; and `read` on every possible principal
     (Grant's second check);
   - for every (object, folder) pair: `CanMove`;
   - for every object: `Entries`; for every object and permission: `Holders`;
   - for every caller × permission: the search's set with `Allowed` alone, and combined with `Kinds`,
     `Parent`, `Q` and `IDs` (where a bracketing error, Decision 9, would show), against the `EXISTS`
     predicate with the same filters and against `oldReach`+`oldInReach` filtered in Go; every
     `Parent`/`Under` listing also with the scoped condition (Decision 11) on and off.
6. **Order of work, across the schema change**:
   - **stage 1, on today's schema**: oracle 1 with a snapshot loader for today's tables is compared with
     today's production code (green: proves the generator, the harness, the copied logic and the
     loader);
   - **stage 2, on the baseline**: the loader is rewritten for the new tables — the only oracle-1 code
     that changes, reviewed as its own diff — oracle 2 is added, and both are compared with the new
     production code. It must be green on all three databases before the old functions leave
     production code. The old loader is deleted with the old schema.

**The old code is deleted in this same change** from production: `holds`, `Reach`, `directory.Reach`,
`inReach`, `rankOf`, `keysOf`, `Children`, `Search`, `ClientPrincipals`, `relationPage`, the `moved`
hook, `LeafPath` where it only rebuilt stored paths. It stays in the test oracle permanently, so a
later change to the condition is checked against the rule as first implemented and against the rule as
plain SQL. Keeping it alive in production for a release was rejected: two production implementations
are the drift this change removes, and the admin API has no external consumers needing a switch-back.

The existing `access/reach_test.go` and the scenario tests in `access/store_test.go` and
`web/admin_test.go` keep their assertions about decisions; only their calls are ported.

### 21. The earlier review findings, against this design

| Finding | Still applies? |
|---|---|
| C1 fragments not parenthesised | **Yes.** The builder brackets every fragment; the access condition and the user-state fragment are `OR`s |
| H1 the view materialised by MariaDB | **Resolved for the materialisation**: no view, no union; relation filters are semi-joins into a real table. The root administrator's `member_of`/`principal_of` pages still missed 20 ms in the third review, for H-T1's reason (the `EXISTS` per row), not H1's; with the condition alone they measured 6–20 ms |
| H2 equivalence test coverage | **Yes**, extended: three answers (condition, `EXISTS`, old code), two stages across the schema change, path rewriting after moves |
| H3 client principals as a relation listing | **Yes** (mapping rows, Decision 17) |
| M1 `Entries` keeps its index | **Yes**, now by `target_id` and ancestor ids |
| M2 `Unrestricted()` instead of a bool | **Yes**; also the root short-cut's value |
| M3 spec contradictions; one user-state field | **Yes** |
| M4 picker per-kind requests | **Yes** |
| M5 measured numbers | **Yes**: the third review's numbers are in Decisions 11 and 14; the gate measures the rest |
| L1 invariants written and asserted | **Partly**: "`target_path` current" is gone with the column; `inherit` only on folders remains; "path = parent's path + id" is new |
| L2 only current readers use `CurrentMembership` | **Yes** |
| L3 `principal_count` with `read` | Moot: no count (mapping rows) |
| L4, L5, L6 view dump/restore, `CREATE VIEW` privilege, README rationale | Moot: no view |
| L7 scope trims | **Yes** |
| L8 semi-join, not `JOIN` | **Yes** for the relation filters (`IN (SELECT …)` keeps each object once); the access side has no `JOIN` at all now |
| S1 `NULL` placeholders typed `text` | Moot: typed columns of one table |
| S2 narrow-delegate pre-filter; "larger of 2× today and the budget" | **Half, then superseded.** The narrow case held on the new schema (page 1.5–4.4 ms, count 0.3–5 ms); the wide case S2 did not consider failed (H-T1). The pre-filter is now the whole access condition (Decision 11); the budget rule stays |
| M-S1 Visibility scoped; M-S2 Remove only; M-S3 "not expired" | **Yes** (specs; Visibility reworded for L-T4) |
| L-S1, L-S2 | Moot: one statement |
| L-S3 `IDs` bound inside `directory` (500, chunking) | **Yes** |
| L-S4 mapping `q` correlated | **Yes**: the related object's common row joined by primary key, no kind table |
| L-S5 guard test forbids `directory.Condition{` | **Yes** |
| L-S6 tie order; picker exclusion | **Yes** |
| L-S7 wording in `changes.html` | **Yes**, rewritten for the condition |
| L-S8 gate rerun at the end | **Yes** |
| Third pass: H-T1 `EXISTS` per row | **Fixed**: the condition alone, root short-cut, one shape for checks too (Decision 11) |
| M-T1 ranked page on MariaDB | **Addressed by Decision 1** (no join); measured in the gate (Decision 14) |
| M-T2 `Folder` reads | **Fixed**: tables trap stray reads, every site listed (task 3.5), `Holders` and the emptiness check on the common table |
| L-T1 default settings row | **Fixed**: the baseline inserts none (Decision 8) |
| L-T2 MariaDB indexes re-runnable | **Fixed** (Decision 8) |
| L-T3 delete counts vs cascade | **Fixed**: `deleteObject` locks the row first (Decision 5) |
| L-T4 Visibility "every row" | **Fixed** in the admin-api delta |
| L-T5 collation reason | **Fixed** (Decision 2) |
| L-T6 no downgrade | **Fixed**: the CHANGELOG says so (Decision 8) |

### 22. What else the structure simplifies

The owner asked, in round 5, to "check also what else can be simplified and use this structure". A
read-only survey of `backend/internal/*`, `cmd/idp`, `scripts/seed` and both apps found the candidates
below (line counts are the current functions' lengths). The rule for the split: **into object-query**
what falls out of it naturally or would otherwise be rewritten twice (the code is touched by this change
anyway); **into a named follow-up** what is independent and reviewable on its own.

| # | Where | What goes or shrinks | Lines now → after | Risk | Where it goes |
|---|---|---|---|---|---|
| 1 | `directory/service.go` `Service.Kind` | no caller left: deleted | 3 → 0 | none | object-query |
| 2 | `service.go` `kind`, `Locate` | one primary-key read of the common row | 43 → ~12 | low | object-query |
| 3 | `memberships.go` `loadMember` | `kind` + a user read become one common-row read (kind and name) | 12 → ~7 | low | object-query |
| 4 | `folders.go` `Move`, `moveLeaf` | the per-kind switch over User/Group/Client goes; `moveLeaf` loses its model parameter and updates the common row only | 59 → ~25 | low | object-query |
| 5 | `folders.go` `DeleteFolder` emptiness check | four `exists` queries become one `parent_id = ?` | 10 → 4 | low (the parent key backs it) | object-query |
| 6 | the `moved` and `deleted` hooks (`service.go`, `access/grant.go`, `access.go`) | `moved` gone; `deleted` becomes the count-only `deleting` (Decision 5). Dropping the hook and counting `acl_entries` from `directory` was considered and rejected: `directory` would read `access`'s table | ~43 → ~15 | low | object-query |
| 7 | `browse.go` `Children`, `items`; `search.go` `load`, `folderPaths`, `keysOf`, `rankOf`, `Search`, `inReach`, `filtered`, `Find` | replaced by `ObjectQuery` | ≈ 309 → ≈ 150 | covered by the tests of Decision 20 | object-query |
| 8 | `browse.go` `Item`, `search.go` `Items` | `Item` = common + kind row; `Items` (4 kind loads + 4 `folderPaths` per chunk) = one common read | 48 → ~25 | low | object-query |
| 9 | `search.go` `FillSearchKeys`, `fillKey`, the call in `cmd/idp/main.go`, two tests | back-fill of keys for rows of old migrations: dead once old databases are refused | 51 → 0 | none | object-query |
| 10 | `clients.go` `unadmit`, `RemoveClientPrincipal`'s stray-row fallback (`PrincipalKind`), `ClientPrincipals` | the `DELETE` (cascade), the fallback (the key prevents strays) and the embedded list go | 67 → ~36 | none | object-query |
| 11 | `folders.go` `SubFolders` (seed only); seed `seeder.group`, `seeder.folder` | the seed looks up by `(parent_id, kind, name_key)` and `(kind, name_key)` on the common table; no unrestricted listing in the seed | 49 → ~31 | none | object-query |
| 12 | `access/principals.go` `expand` | the folder line from the user's and groups' paths (`PathIDs`), one query; the cache unchanged | 40 → ~18 | low | object-query |
| 13 | `access/holders.go` `Holders` | joined principal kind; a folder principal's users by path range on the common table; the Go `Active` filter becomes SQL on the common state | 72 → ~40 | medium (sign-up approvers; covered by the equivalence test's `Holders`) | object-query |
| 14 | `access/admin.go` `Roots`, `EntriesOf`, `Entries`; `grant.go` `Revoke`, `put` | target path and principal kind by join; `Entries` by ancestor ids | forced | low | object-query |
| 15 | `web/admin.go` `objectsOf`, `listOf`, `refsOf`, `withAncestors`, `itemPaths` | listed objects and references are both list records now: one `rowsOf` renders them (record, permissions, folder line, avatar, factors); `objectsOf`'s kind switch stays for single objects | 146 → ~90 | medium (the list JSON shape changes; the admin app is ported in the same change) | object-query: forced by the search-item shape break |
| 16 | `web/admin_objects.go` `adminSession` | one `Item` per root (up to 5 queries each) becomes one batched read | 40 → ~28 | low | follow-up **`session-batching`** |
| 17 | `web/me.go` `profileOf` | `Roots()` only for "has any"; one existence query | 7 → ~4 | none | follow-up **`session-batching`** |
| 18 | `admin-api.ts` `holdsAclAnywhere` | four `limit 0` searches become one with every kind (the `kind` → `kinds` rename alone is forced) | 14 → 8 | low | follow-up **`session-batching`** |
| 19 | `admin-api.ts` `Ref` vs `DirObject` | search answers one row type (`Ref`-like list record); `DirObject` stays for `object()`, `patch`, `create`, `move`; 82 uses in 20 files, mechanical | type churn | medium | object-query: forced by the search-item shape break (the type must lose what search no longer returns) |
| 20 | `relations.ts` `loadCurrentGroups`; `tree-store.ts` `load`; `folder-attrs.ts` | from mapping rows' `group_id`s; `search({kinds: ['folder'], parent})`; `search({parent})` | 35 → ~20 | low | object-query (planned); after the review `loadCurrentGroups` was deleted instead (Decision 24, F1) |
| 21 | `oidc/gate.go` `principalIDs`, `Admitted`, `Applications`; `directory.FolderLine` | a user's own path already gives root…folder…user, so no folder reads; `Admitted` (folders above the user) and `expand` (also above the groups) stay separate rules | 76 → ~56 | low | ~~follow-up `oidc-common-rows`~~: done here after the review (Decision 24: `oidc.admission`, `FolderLine` inlined) |
| 22 | `oidc/claims.go` `groupsClaim` (path format), `auth/signup.go` `folderPath`, `web` `pathRefs`/`folderNames` | three "path → folder names" builders become one `directory.PathNames(tx, paths)`. object-query introduces it for `web` (item 15); the claim and sign-up move to it later | 107 → ~45 | low (claim format tested) | object-query for `web`; ~~follow-up `path-names`~~: the rest done here after the review (Decision 24: `directory.NamedPath`) |
| 23 | `web/admin_objects.go` `visibleEvents` + `audit` | one `Locate` per distinct target plus a second `Effective`, then `refsOf` over the same ids: run `rowsOf` once and filter by its permissions | 131 → ~102 | low | follow-up **`audit-one-lookup`** |
| 24 | `web/admin_acl.go` `effective` (`?user=`), `web/admin_policy.go` sign-up folder check and `policyOf`'s folder read | `Locate` + check + kind test become one check `o.id = X AND o.kind = ? AND <cond>` | ~36 → ~12 | low | follow-up **`kind-scoped-checks`** |
| 25 | `LockTree` in `DeleteUser`, `DeleteGroup`, `AddClientPrincipal` | the comments justify it by "no foreign key"; with real keys (and Decision 5's row lock) a concurrent insert fails on the key | 3 lines each | **medium**: lock order and deadlocks on PostgreSQL and MariaDB | follow-up **`fk-tree-lock-scope`** (the four deletes share one tail since Decision 24) |
| 26 | `picker.ts` `run`, `kindSorted` | one request with repeated `kinds`, ordered by the server | 28 → ~10 | medium: one shared `limit` lets one kind crowd out the others (review M4) | follow-up **`picker-one-search`** (the exclusion bug F2 fixed here, Decision 24) |
| 27 | `directory/purge.go` `PurgeExpired` | per-row group and member reads become one join with the two common rows | 36 → ~28 | low, low value | optional follow-up **`purge-batch`** |

Checked and **not** simpler: `path.go` (`PathIDs`, `Ancestors`, `Depth` stay; `LeafPath` gains the
insert and move callers), the principal cache, the `bootstrapped` hook, `StandsFor`, `CanMove`,
`FolderByPath`, `GroupsOfTx`, the kind-specific writes and audit of `web`'s create/patch/delete,
`recordedName`, `chip.ts`'s marks (they read the same fields from the list record), `overview.ts`'s
four counts (one per tile), `rules.ts` (`folder_id` → `parent_id` only), the profile app's My apps
(its backend is item 21), `audit-list.ts` (details carry recorded names).

Taken together, the object-query items (all forced: the code they touch changes anyway, or the
search-item shape break reaches it) remove about 400 lines of production code beyond the planned
replacements; the follow-ups another 250, each in a change of a few files. Items 16–18 were first placed
in object-query and moved out after the fourth review (M-U3): they work unchanged after the schema
change. Item 11 stays because the seed's lookups through `SubFolders` and an unrestricted listing are
replaced anyway.

### 23. The customers seed and the bulk write

The owner asked, together with the go-ahead, for "a seed … that has `Customers/<customername>/users`
and `/groups` and `/clients` - many, many users and ~1/5th the number of groups". It is the data the
performance gate (Decision 14) talks about, available on the dev stack, so the hand check can feel a
directory of 20,000 users rather than the 25 people of the worked example.

What it is:

- **A mode of the dev seed**, not of the binary: `SEED_MODE=customers development/dev seed` (opt-in;
  the plain seed is unchanged). It creates a root folder `Customers` and below it one folder per
  customer (`acme-0001`, …), each with the folders `users`, `groups` and `clients`. Defaults: 100
  customers (`SEED_CUSTOMERS`) and 20,000 users (`SEED_USERS`), spread unevenly (a few big customers,
  many small); per customer about one group per five users (group k holds about 60 % of the people / k:
  one big group, a long tail of small ones), one or two clients admitting some of its groups, and a
  delegate `admin.<customer>` holding write, members and credentials recursively on the customer's
  folder. Names come from a fixed random seed, so every run builds the same directory (ids aside). It
  runs once: a database that has `Customers` is left as it is.
- **A bulk write in `directory`** (`bulk.go`): `NewBulk` collects new folders, users, groups, clients,
  memberships and admissions; `WriteBulk` writes them in multi-row `INSERT`s of 500 rows inside one
  transaction. Every object is validated as its `Create…` function validates it, and gets its id and
  full path in Go; uniqueness is left to the unique indexes, so a clash with an existing name fails the
  whole batch. Measured: SQLite 5.0 s, PostgreSQL 5.1 s, MariaDB 2.2 s for the default size. Through
  the ordinary `CreateUser` path the same seed took minutes.

Two departures from the ordinary writes, both deliberate:

- **One audit event for the batch.** `WriteBulk` writes a single `folder.create` event on `Customers`,
  its detail the counts of folders, users, groups, clients, memberships and admissions, instead of one event per
  object. 30,000 events would bury the audit log of a dev stack under noise nobody reads; the counts say
  what happened.
- **One password hash for everyone.** With `SEED_PASSWORD`, the hash is computed once and written to
  every user (hashing 20,000 times would take minutes); per-user overrides (`SEED_PASSWORD_ALICE`)
  are refused in this mode, since none of these users has a name anyone would type.

`Bulk.Admit` takes a `Group`, not an id: the seed admits groups only, and a typed parameter keeps a
later caller from admitting a client (the one kind that is never a principal) without a runtime check.

Rejected: a SQL fixture file per dialect (three files of 30,000 rows to keep in step with the schema,
and the paths and keys would have to be precomputed outside the code that defines them); the ordinary
`Create…` path in a loop (minutes per run, and 30,000 audit events).

### 24. Tidy after the simplification review

After the implementation, a read-only review (`findings/simplification.html`, 2026-12-06) read every
production file of `internal/directory` and `internal/access` and the call sites of this change. Its
lens: how many lines go, and what can no longer drift. The owner asked for every finding. What
concerns code this change introduced or rewrote was done here, before archiving (tasks.md section 11);
the rest went into small changes of their own (`password-hash-owner`, `backend-conventions`,
`template-links`, `logo-single-source`, `frontend-tidy`). Nothing below changes a rule of the specs
except the last item, from the security review (I2); two items fix bugs of the admin app (F1, F2),
and one fixes a drift in the dev seed's bulk write (B5).

**Shape duplication the two-table storage invited.** Since Decision 1 an object is two rows, so every
write path has to know "which field goes into which common column" (a client's slug is `name` and
`name_key`, its display name `display_name`, its launch URL `address`). That mapping was written in
the insert helpers and a second time in `bulk.go`, and the second copy had already drifted:
`Bulk.Client` dropped a client's four token lifetimes (`access_token_ttl`, `online_ttl`,
`offline_idle_ttl`, `offline_max_ttl`) and skipped the "is this a built-in logo" check that
`CreateClient` makes. Harmless today (the customers seed sets neither), but exactly the drift two
copies invite. Now there is one row builder per kind (`folderObject`, `userObject`, `groupObject`,
`clientObject`, `clientKind`) and one validated constructor per kind (`newFolder`, `newUser`,
`newGroup`, `newClient`), and `CreateFolder`, `CreateUser`, `CreateGroup`, `CreateClient`,
`Bootstrap` and `Bulk` all go through them; `insert(tx, common, kind)` writes the two rows in the order
the keys need. Moving `Bulk` out of the package was considered and rejected again: it needs the
unexported rows, and the linker already leaves it out of the binary (only `scripts/seed` calls it).

**One delete tail.** Decision 5 fixes the order of a delete: lock the common row, count what the
cascade will take, record the client lists the object leaves ("unadmit"), count the ACL entries,
delete, record. `DeleteFolder`, `DeleteUser`, `DeleteGroup` and `DeleteClient` each spelled the seven
steps; now each does its own part (the folder's emptiness check, the memberships count, the client's
settings row) and calls `Service.remove`. `lockAs(tx, id, kind)` is "row-lock the common row and check
its kind"; it replaces `lockUser` and `lockClient`, which returned a partial `User{ID, Username}` and
`Client{ID, Slug}` whose other fields were silently zero (the callers now read `r.Name`). `DeleteGroup`
uses the locked row instead of reading the group again. `DeleteUser` keeps its second read: the audit
detail names the given and family name, which live in the kind row. `fk-tree-lock-scope` stays a
follow-up; it now edits one place.

**Moves.** `moveLeaf` and `moveFolder` were the same move: no-op into the same folder, read the old
folder, update the common row, the same `.move` event. They are one `Move` now. The folder-only
checks (not below itself, not too deep, no sibling of the same name) are `fitsIn`; the path rewrite
`UPDATE directory_objects SET path = REPLACE(path, old, new) WHERE path >= old AND path < PathEnd(old)`
runs for every kind. For a user at `/R/S/U/` the range `[/R/S/U/, /R/S/U0)` holds the user alone
(paths are unique), so it is the same one-row update through the path index. Measured below.

**Name pre-checks.** The unique indexes of Decision 3 are the backstop, but `mapErr` cannot tell which
field clashed, so each create and rename asks first. `siblingClash`, `groupConflict`, `slugConflict`
and the username half of `userConflict` were one query with different kinds and field names; they are
`taken(tx, field, kind, parent, key, id)`.

**Mapping listings.** `MembershipRows` and `ClientPrincipalRows` (Decision 17) were 117 lines of the
same keyset pagination (count; `limit 0` counts only; the cursor row under the same filter or
`ErrUnknownCursor`; `created < ? OR (created = ? AND key < ?)`; newest first, `limit + 1`; trim and
`Next`). Keyset code is where one copy gets a fix and the other does not. `newestFirst[T]` does it once,
given the selected columns, the created and key columns and how to read them from a row. The SQL each
sends is unchanged. `MappingQuery.related` now also adds the principal kinds, and the kind names are
mapped to numbers by one `kindNumbers` for both `ObjectQuery` and the principals. `Page` became
`Rows[Item]`.

**`Effective` as one integer.** Eight `CASE … THEN 1 ELSE 0 END AS p_<perm>` columns were scanned into
`[]map[string]any`, which needed 35 lines (`uuidOf`, `truthy`) to read ids and 0/1 values the three
drivers return as different Go types. The bits of `Set` are `1 << i` in the canonical order, so the
statement adds them up: `CASE WHEN (<read condition>) THEN 1 ELSE 0 END + CASE WHEN (<write
condition>) THEN 2 ELSE 0 END + …` (or the bit alone when the condition is unrestricted), and the row
scans into `struct{ID uuid.UUID; Set Set}`. Same chunking, same parameters, one result column.

**The grant rule's checks once.** `Grant` and `grantAsSystem` both located target and principal and
applied the two shape rules (inherit only on a folder; a client is never a principal); `entryObjects`
does it for both. `Grant` keeps its order of answers (403 before 422, so that the kind of an object
the actor may not use is not revealed): it asks `mayWrite` first, which is false for a missing target
anyway, and maps a missing principal to 403. It also read the (target, principal, permission) entry
twice in one transaction, once for the recursive-rule check and once in `put`; `put` now takes it.

**One SQL fragment per rule.** Decision 15 made "current membership" one fragment. "Active user" (the
rule of `User.Active`: enabled, approved, not expired) was Go once and SQL three times, in three
packages, one of them hand-negated in auth's session purge. `directory.ActiveUser(alias, now)` is the
fragment; `UsersActive` uses it as `o.kind <> ? OR <active>`, `Holders` as `o.kind + 0 = ? AND
<active>` (the `+ 0` planner hint of tasks.md 4.3 kept), the purge as `kind = ? AND NOT <active>`.
The stored kind numbers (0–3), a schema contract the baselines' `name_unique` relies on, were written
as literals in twelve places; they are exported as `KindFolderN`, `KindUserN`, `KindGroupN`,
`KindClientN` and passed as parameters.

**Dead code.** `deadcode` and `staticcheck` found loaders written ahead of a caller that never came
(`LoadUsers`, `LoadClient`, `FoldersWhere`), leftovers (`take`, `kind`), and exports only tests
used. Removed, or moved into the tests (`implying`); `FolderLine`, with one caller, inlined into
`SignupClients`.

**Smaller.** The join structs embed the kind rows instead of copying their columns (`userJoin{Obj
objectRow; K userRow}`): a column added to `clientRow` can no longer be forgotten in the join (GORM maps
`id` once, into the first embedded row). `Item` carries `User *User` and `Client *Client` instead of
`Row any`, the only kinds whose kind row holds more than the list record. `membershipDetail` names the
member with `principalRef`. `FolderIDs(path)` is "the folders above", which four places sliced by
hand. `Holders` builds its folder ranges per alias instead of rewriting `o.` to `g.` in SQL text.
`Roots` runs on `Grants` (one join less on every session load). The admin API's query readers
(`single`, `flagParam`, `kindsParam`, `textParam`, `pageParams`, `writePage`) are shared by search and
the relation listings; `adminFail` answers an unknown cursor.

**Follow-ups folded in.** `oidc-common-rows`: `Admitted` and `Applications` share `admission` (load the
user, active?, groups, the ids a client list may name from the user's path). `path-names`:
`directory.NamedPath(names, path)` gives the groups claim's `/staff/engineering/editors` and
sign-up's folder name from `PathNames`, so `FolderNames` went.

**The admin app (F1, F2).** On a user's Memberships, the "Add to groups" picker excluded the user's
groups from a list loaded once (`loadCurrentGroups`, every membership at limit 200) and never shrunk
after a remove: a group just left was not offered again until a reload. It now asks the server, as
the members tab already did: `search?member=<user>` marks the groups already listed. And the picker's
exclusion fetched at most 200 listed principals per kind, then filtered candidates in the browser:
beyond 200 listed principals it offered listed ones again, and at 200 it could show "Nothing found"
for a page made only of listed ones. It now takes a page of candidates first and asks which of them are
listed (`id` filter, at most 100), exact at any size. Two requests alone would still say "Nothing found"
when the first 100 matches are all listed (the members of a 150-member group), so with a list to
exclude the picker follows `next` while too few unlisted candidates remain, at most five pages.

**The note on an unreadable row (I2).** A security review (`findings/persona-security.html`, I2)
noticed that the relation listings, which name the other side of an unreadable row by id only, still
returned the membership's note, free text an administrator writes about that member ("contractor
until the audit"). Example: bob holds `members` on `wiki-editors` and nothing on `staff/hr`; the row of
uma in `staff/hr` was `{id, group_id, member_user_id, expires_at, note, created_at}` and is now the
same without `note`. Which rows are readable is one statement per page, `directory.Readable(cond, ids)`
(`o.id IN (…) AND <read condition>`, skipped for the unrestricted root), and the condition is the one
`mappingQuery` already builds for `q`. A client's principal rows carry no free text and are unchanged.
The admin app renews only readable rows, so it never posts back a note it was not shown. Rejected:
dropping the note from the listing altogether (a readable member's note is what the Members tab shows),
and an `Item`-style rendering of the other side (the listing names it by id by design, Decision 17).

**Rejected.** Changing anything the performance gate measured beyond what the review proposed: the
ranked page, `kindFilter`, the three-statement `Holders` and the scoped condition are untouched.
Dropping the pre-checks for the unique indexes alone: the API would lose the field name of a clash.

## Risks / Trade-offs

- **Two rows per object, assembled on every single load.** A user, group or client read is a join of
  its common and kind rows; the 42 GORM reads through the exported types are ported, and the types'
  trap `TableName()` makes any one that is missed fail in the store tests rather than read zeros. A
  write path that inserts or deletes only one of the two rows is caught by the `dbtest` consistency
  check (Decision 3).
- **A wider common table.** Kind-only list columns are `NULL` for other kinds. Accepted: it is what
  makes every list one table, and the rows stay short (no blobs; the avatar and logo bytes stay in their
  tables).
- **Folder moves rewrite every path below.** One statement, 47–133 ms for 5,000 objects in the third
  review; budgeted at 1 s. Moves are rare and run under the tree lock.
- **A long access condition for a user with many entries.** Bounded by the caller's entries after
  redundant ones are dropped; a few hundred ranges are still far inside parameter limits. The gate's
  50-entry caller measures it.
- **The ranked search** may still miss on one database; Decision 14 says what to measure, and the
  owner may accept a number for the debounced live search.
- **The performance gate may fail on one database.** It runs before the callers switch, so a failure
  stops the change before any user-facing part depends on it.
- **Collation and order.** `ORDER BY name_key` sorts in the database's collation, which may differ
  between PostgreSQL and the others for non-ASCII keys. Unchanged from today; `path` alone is binary
  everywhere (Decision 2).
- **Every development and test database must be recreated.** `development/dev reset` per `DEV_DB`.
- **Listed objects carry their list record, not every attribute.** A search item no longer carries a
  client's redirect URIs or a user's given name; the admin app reads those from the object's page
  (`GET /api/objects/{id}`), which is the only place it shows them (tasks 8.1 checks every use).
- **Two requests per relation page** (rows, then objects); **relation listings change their order** to
  newest first; **the mapping listings' `q` cannot find unreadable related objects** — all by design.

## Rejected alternatives

- **A `UNION ALL` view `directory_objects` over the four tables** (the first draft). The review
  measured it on MariaDB 11.8.9, PostgreSQL 17 and SQLite 3.51 with 200 folders, 20,000 users, 500
  groups, 200 clients. MariaDB cannot merge a `UNION` view into the query that uses it: it pushes plain
  comparisons with constants into the arms, but not `IN (SELECT …)` or `EXISTS`. `member_of` materialised
  the whole view (≈21,000 rows): **127 ms** for a one-member group against **0.3 ms** with the subquery
  inside the users arm; a `kind=user` page with the access predicate sorted all users: **120 ms** against
  **6 ms**. PostgreSQL ran a hash join over the full `Append`. A view also needs `CREATE VIEW`, MariaDB's
  `DEFINER`, and a drop-and-recreate on every rebuild of the four tables.
- **A per-kind UNION builder** (the second draft): one derived table per kind with every filter inside,
  `UNION ALL`, one outer order. It met the measured plans but paid in moving parts: four kind sources;
  kind-specific fragments only in their kind's part (after `NULL AS enabled` placeholders broke on
  PostgreSQL); a per-part cursor; up to four times `limit+1` rows per page; four counts; a per-kind `q`
  in the mapping listings; a `scope_path` meaning one thing for folders and another for leaves; and the
  schema unchanged, with references to "some object" pointing at nothing. **The real table beats both**:
  real columns with real indexes across kinds (the order is one index walk, each filter one condition),
  and something for every reference to be a foreign key to. Its costs (two rows per write, path rewrites
  on folder moves, a fresh baseline) are paid on rare writes and once.
- **The common table with the list columns left in the kind tables** (round 4): a `q`-ranked page then
  joins up to three kind tables per candidate row — 48–75 ms on MariaDB against 10–13 ms today (third
  review, M-T1) — and user state needs a join in every user listing and count. It also kept copies
  (`folder_id`, the name keys) held equal by a composite foreign key and by hand.
- **The `EXISTS` predicate deciding, behind a Go pre-filter** (round 4): 15–35 µs per candidate row;
  root-administrator counts 290–470 ms, ranked pages 380–800 ms, SQLite's first user page 150–210 ms
  (Decision 11).
- **The condition for listings, `EXISTS` for checks**: fast enough, but two production shapes of one
  rule — the drift this change removes (Decision 11). `EXISTS` stays as a test oracle.
- **Pure kind tables with copies for uniqueness** (a username in `users` and in the common row): two
  places for one value; the generated column does it in the database (Decision 3).
- **A partial unique index for usernames and emails**: MariaDB has none (Decision 3).
- **`UNIQUE (kind, address_key)` with launch URLs folded in**: refuses two clients with one launch URL,
  and folds a case-sensitive URL (Decision 3).
- **Factors, password presence and avatar digests in the common row**: they belong to `auth`'s and the
  avatar's own tables and writers; a copy could show an administrator a factor that is gone (Decision 1).
- **The folder's path for leaves (`scope_path`)**: cheaper folder moves, branchier reads (Decision 2).
- **Keeping `target_path` and `principal_kind`** as copies: a second truth to rewrite on moves; the join
  is a primary-key lookup (Decision 6).
- **A table kept in step by triggers**: three dialects of triggers on four tables; the code writes both
  rows anyway.
- **An upgrade migration from 0.2.x** instead of a baseline: no deployment needs it; it would be the
  largest migration of the series, written to be run by nobody.
- **A JSON `POST /api/objects/query`**: the owner chose GET with query parameters.
- **Keeping `Can` in Go and moving only search to SQL**: two implementations of the Permission check.
- **The principal set as an SQL subquery**: Decision 12.
- **`Entries` on the condition**: it answers a different question, about known ids (Decision 11j).
- **`Everywhere bool`**: Decision 9.
- **Relation listings returning the related objects**: exposes names of unreadable objects.
- **Mapping rows ordered by the related object's name or id**: Decision 17.
- **`kind` as a comma list; 400 for a wrong-kind named object; `Effective` keyed by ids**: Decision 16,
  Decision 16, Decision 13.

## Migration Plan

- **No upgrade, no downgrade.** Release **0.3.0** restarts the migrations at `00001_baseline.sql` in all
  three dialects. A 0.2.x database is refused at start with the message of Decision 8 and left
  unchanged; the operator recreates it empty. A 0.2.x binary started against a 0.3.0 database fails on
  its own second migration with an SQL error and changes nothing (third review, L-T6); the release notes
  say "no downgrade" (`CHANGELOG.md`, `docs/admin/operations.md`).
- Development: `development/dev reset` once per `DEV_DB` after pulling, then the seed.
- The admin app and the API ship in one binary. Scripts calling `GET /api/folders/{id}/children`
  switch to `GET /api/search?parent={id}&inactive=1`; scripts reading a client's `principals` switch to
  `GET /api/clients/{id}/principals`; scripts reading member names from `/members` or `/memberships`
  resolve the ids with `GET /api/search?id=…`; scripts reading full attributes from search results read
  `GET /api/objects/{id}`.

## Open Questions

1. **The budget numbers** of Decision 14 (5/20/50 ms, 1 s for the large folder move, and "no slower
   than the larger of twice today and the budget"); the owner may set others, in particular for the
   ranked search on MariaDB if it still misses.
2. **Newest first for relation listings** (Decision 17): a reviewer may prefer oldest first
   (equivalent in what it reveals).
