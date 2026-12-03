## Context

This change replaces "open or restricted to admitted groups" with "admits exactly the principals listed
on it". The proposal explains why; this document explains how, with the real tables, code and values of
this repository.

### Words used below

- **Client**: an OIDC relying party registered in the directory, a row of `clients`, e.g. the wiki with
  the client id (column `slug`) `wiki`. Clients are directory objects: they sit in a folder, carry ACL
  entries and are edited through the admin API.
- **Built-in admin client**: the client id `idp-admin`, under which the admin app on a separate admin
  host signs in (admin-api spec, "Built-in admin client"). It exists only while `IDP_ADMIN_URL` is set. Its
  sign-ins need a `clients` row to hang off (`grants.client_id` is a foreign key), so migration
  `00008_admin_client.sql` inserts a reserved row with id `00000000-0000-0000-0000-000000000002` and
  `restricted = 0`. The directory hides that row (`directory.AdminClientID`, `takeClient`), and the
  client's real settings come from `oidc.New` in `backend/internal/oidc/oidc.go`, never from the row.
- **Active user**: enabled and not expired (`directory.User.Active(now)`).
- **Principal**: what something is granted to. ACL entries already use the word for "a user, group or
  folder" (`acl_entries.principal_id`, `principal_kind`, migration `00004_access_control.sql`). This
  change uses it for the same three kinds on a client's list.
- **Transitive membership**: alice is a member of `engineering-leads`, which is a member of
  `wiki-editors`; alice counts as a member of `wiki-editors`. `directory.GroupsOfTx(tx, userID, now)`
  computes this by breadth-first search over `memberships`, skipping expired memberships.
- **Folder path**: every folder row carries `path`, a **materialized path**: the ids of every folder from
  the root down to itself, slash-separated, e.g. `/00000000-0000-0000-0000-000000000001/0193…0101/0193…0103/`
  for `staff/engineering`. "Materialized" means the ancestry is stored on the row instead of being
  recomputed by walking `parent_id` upwards; a move rewrites the paths of the moved folder and everything
  below it (`directory` "Move"). Reading one folder's `path` therefore yields all its ancestors without a
  recursive query.
- **Grant** (`grants` table): one sign-in of one user to one client: its authorization code and its
  current refresh token. "Revoking" a sign-in deletes its grant row; every token family hanging off it
  dies with it.

### How admission works today

`oidc.Admitted(tx, client, userID, now)` in `backend/internal/oidc/gate.go`:

1. load the user; not found or not active → refused;
2. `GroupsOfTx` → the user's groups (needed for the `groups` claim anyway);
3. `!c.Restricted` → admitted;
4. else load `client_groups` for the client and admit when one of the user's groups is among them.

It is called from `Authorize` (`authorize.go`, step "4. The gate"), from `grantAlive` (`grants.go`) at
every code exchange, every refresh and every introspection of a refresh token, from `UserInfo`
(`token.go`) and the access-token branch of introspection, and from `AdminSession` (`admin.go`) for the
built-in client. When `grantAlive` says no at a code exchange or refresh, the handler **revokes** the
grant (`s.revoke(ctx, g.ID, invalidGrant(…))`): the sign-in is gone for good, and re-admitting the user
later does not bring it back. `Applications` (`gate.go`, the profile app's My apps list) applies the same
rule to every client with a launch URL.

`groupsClaim` (`claims.go`) uses the admitted groups a second time: with `groups_claim = 'client'` the
`groups` claim lists only the user's groups that the client admits.

Nothing in the admission path is cached. (The ACL decisions of access-control are cached for up to 5
seconds; admission is not an ACL decision and never went through that cache.)

## Goals / Non-Goals

**Goals**

- A client admits exactly the users, groups' members and folders' users on its list; an empty list admits
  nobody; no flag.
- Folder admission is dynamic and honoured at every check, including the re-checks on refresh, userinfo
  and introspection.
- Upgrading changes nobody's access.
- The admin app keeps working with a minimal adaptation.

**Non-Goals**

- The redesigned client editor (change `admin-ux`).
- Per-principal options (non-recursive folders, expiry on a principal, "deny" entries).
- Admission based on anything other than identity (time of day, network, second factor; `acr_values`
  already covers the last).
- Revoking access tokens already issued. They are self-contained JWTs and remain valid at resource
  servers that verify them locally until they expire (default 300 seconds); see Decision 7.

## Decisions

### 1. Data model: one table `client_principals`

**Before** (00007):

```
clients            id, folder_id, slug, name, confidential, secret_hash, restricted, redirect_uris, …
client_groups      id, client_id → clients ON DELETE CASCADE, group_id → user_groups ON DELETE CASCADE,
                   created_at, UNIQUE (client_id, group_id)
```

**After** (00009):

```
clients            id, folder_id, slug, name, confidential, secret_hash, redirect_uris, …   (no restricted)
client_principals  client_id → clients ON DELETE CASCADE,
                   principal_id        -- a user, group or folder; no foreign key
                   principal_kind      -- 'user' | 'group' | 'folder'
                   created_at,
                   PRIMARY KEY (client_id, principal_id)
                   INDEX (principal_id)
```

Rows for a wiki admitting the folder `staff/engineering`, the group `wiki-editors` and the user carol:

| client_id | principal_id | principal_kind | created_at |
|---|---|---|---|
| `0193a0c4-0001-7000-8000-000000000401` (`wiki`) | `0193a0c4-0001-7000-8000-000000000103` | `folder` | 2026-12-04 09:00:00 |
| `0193a0c4-0001-7000-8000-000000000401` | `0193a0c4-0001-7000-8000-000000000301` | `group` | 2026-11-20 14:12:03 |
| `0193a0c4-0001-7000-8000-000000000401` | `0193a0c4-0001-7000-8000-000000000204` | `user` | 2026-12-04 09:00:00 |

(Ids are illustrative; the root folder's id `00000000-0000-0000-0000-000000000001` is real.)

Why this shape:

- **`principal_id` + `principal_kind` without a foreign key** is exactly the shape `acl_entries` already
  uses for the same three kinds. Ids are UUIDs, unique across all tables in practice, so the admission
  check (Decision 5) is a single `principal_id IN (…)` lookup that does not care about kinds. The kind is
  stored so that rendering and audit can read the right table without probing three, and so that the
  `groups` claim can select group rows only.
- **Composite primary key `(client_id, principal_id)`, no surrogate `id`.** A principal is on a list at
  most once, so the pair *is* the identity. It also lets the migration insert rows without inventing
  UUIDs in SQL (Decision 3). There is precedent for non-`id` primary keys: `user_id` in
  `00005_avatars.sql` and `00006_mfa.sql`. GORM handles composite keys through two `primaryKey` tags.
- **Index on `principal_id`** serves the deletion cleanup ("every client listing alice") and the My apps
  query (Decision 6). Lookups by client use the primary key's leading column.
- **`ON DELETE CASCADE` on `client_id`**: deleting a client removes its list, as `client_groups` did.

Rejected:

- **Three nullable columns `user_id`, `group_id`, `folder_id`, each with a foreign key and `ON DELETE
  CASCADE`, plus a check that exactly one is set** (the shape of `memberships.member_user_id` /
  `member_group_id`). It would let the database guarantee no dangling rows, but: a cascade deletes
  silently, while the spec requires an audit event per affected client, so Go must delete first anyway
  (that is what `unadmitGroup` already does today in spite of `client_groups`' cascade); the primary key
  cannot be built over nullable columns, so it needs a surrogate id and three partial unique indexes,
  which MariaDB does not have; and the admission query becomes `user_id = ? OR group_id IN (…) OR
  folder_id IN (…)`.
- **Keep `client_groups` and add `client_users` and `client_folders`.** Three tables, three writes per
  list change, three lookups per check, three cleanups; nothing gained over one table with a kind column.
- **A surrogate `id UUID` primary key** like most tables. The migration would have to generate UUIDs in
  SQL: `gen_random_uuid()` on PostgreSQL, `UUID()` on MariaDB, and nothing on SQLite short of formatting
  `randomblob(16)` by hand. That breaks the repo convention that UUIDs are generated in Go (UUIDv7) and
  makes the three migration files diverge in logic, not only in types.
- **Keeping the column `restricted`** (unused, or with "false" meaning "plus everyone"). The owner's rule
  is that the list is the whole truth; a dormant column invites a later "quick fix" that reopens clients.

### 2. Who a folder admits: the user's own folder, whole subtree

A folder principal admits every active user whose own folder (`users.folder_id`) is that folder or lies
below it. Concretely: the user is admitted when the folder's id appears anywhere in the `path` of the
user's folder.

| Folder on the list | alice in `staff/engineering` | dave in `staff/engineering/qa` | erin in `staff/sales` | group `wiki-editors` sits in `apps/wiki` |
|---|---|---|---|---|
| `/` (root) | admitted | admitted | admitted | – (groups are not users) |
| `staff` | admitted | admitted | admitted | – |
| `staff/engineering` | admitted | admitted | **not** | – |
| `apps/wiki` | not | not | not | members of `wiki-editors` are **not** admitted by this |

Rejected:

- **Direct children only (non-recursive).** Reorganising `staff/engineering` into `staff/engineering/qa`
  and `staff/engineering/platform` would silently lock those people out of every client listing
  `staff/engineering`. The subtree rule matches how recursive ACL entries on folders behave, which is the
  mental model administrators already have. A per-principal "this folder only" option could be added
  later if a real case appears; "when in doubt, leave it out".
- **The ACL principal rule.** For permissions, a user also counts as "every folder on the path of each
  of the user's groups" (access-control, "Principals"). Applied to admission, listing `apps/wiki` would
  admit every member of `wiki-editors` (because that group sits in `apps/wiki`), including people in
  `staff/sales`. That is right for delegating administration ("whoever is in a group kept here acts on
  things here") and surprising for "who may sign in to the wiki". If the members of a group should be
  admitted, list the group.

### 3. Migration `00009_client_principals.sql`, three dialects, data moved

The migration does four things, in order:

1. create `client_principals`;
2. copy every `client_groups` row of every client, restricted **or open**, as a `group` principal
   (keeping its `created_at`). Admission of a restricted client is unchanged; for an open client the rows
   change nothing about admission (step 3 admits everyone anyway) but keep the `groups` claim in mode
   `client` exactly as it was, since that claim lists the user's groups among them;
3. give every open client (`restricted` false) except the reserved `idp-admin` row one `folder`
   principal: the root folder. Its `created_at` is the client's `created_at` (no SQL date functions, per
   `backend/migrations/README.md`; and the client has in effect admitted everyone since it was created);
4. drop `client_groups` and the column `clients.restricted`.

SQLite (`backend/migrations/sqlite/00009_client_principals.sql`):

```sql
-- Client admission by principals: a client admits exactly the users, groups and folders listed on
-- it; the open/restricted flag goes. See openspec/specs/oidc and ../README.md (conventions).

-- +goose Up
CREATE TABLE client_principals (
  client_id       TEXT     NOT NULL REFERENCES clients (id) ON DELETE CASCADE,
  principal_id    TEXT     NOT NULL,                 -- a user, group or folder; no foreign key
  principal_kind  TEXT     NOT NULL,                 -- 'user' | 'group' | 'folder'
  created_at      DATETIME NOT NULL,
  PRIMARY KEY (client_id, principal_id)
);
CREATE INDEX client_principals_principal ON client_principals (principal_id);

-- Admitted groups stay, for restricted and open clients alike (the groups claim lists them).
INSERT INTO client_principals (client_id, principal_id, principal_kind, created_at)
SELECT client_id, group_id, 'group', created_at FROM client_groups;

-- An open client admitted every active user: the root folder does the same.
INSERT INTO client_principals (client_id, principal_id, principal_kind, created_at)
SELECT id, '00000000-0000-0000-0000-000000000001', 'folder', created_at
FROM clients
WHERE restricted = 0 AND id <> '00000000-0000-0000-0000-000000000002';

DROP TABLE client_groups;
ALTER TABLE clients DROP COLUMN restricted;
```

PostgreSQL differs in types (`UUID`, `TIMESTAMPTZ`), in `restricted = FALSE`, and and may write the root
literal bare: in an `INSERT … SELECT`, PostgreSQL leaves an untyped literal of the select list unresolved
and coerces it to the target column's type (`uuid`), as it does in `VALUES`. MariaDB uses `CHAR(36)`,
`VARCHAR(16)` for the kind, `DATETIME(6)`, a table-level `FOREIGN KEY (client_id) REFERENCES clients (id)
ON DELETE CASCADE`, `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`, and `restricted =
FALSE`. `ALTER TABLE … DROP COLUMN` works on all three (SQLite since 3.35; the bundled modernc build is
newer; the column is not indexed or constrained, which SQLite would refuse).

Worked example of the data move, on a database with three clients:

| Before: `clients` | `restricted` | `client_groups` |
|---|---|---|
| `wiki` | 1 | `wiki-editors` |
| `crm` | 1 | – |
| `dev-rp` | 0 | – |
| `grafana` | 0 | `ops` (used for the claim only) |
| `idp-admin` (reserved) | 0 | – |

| After: `client_principals` | rows |
|---|---|
| `wiki` | group `wiki-editors` |
| `crm` | – (admitted nobody, still admits nobody) |
| `dev-rp` | folder `/` |
| `grafana` | group `ops`, folder `/` |
| `idp-admin` | – (its rule lives in code, Decision 4) |

The migration records no audit events: SQL cannot call the audit writer, and nobody's access changes.

Rejected:

- **Open clients → the folder that holds the client** (e.g. `apps` for `wiki`). Users live under `staff`,
  not under `apps`, so this would lock almost everyone out on upgrade.
- **Open clients → a snapshot**: every active user, or every top-level group, listed explicitly. Not
  dynamic: a user created tomorrow would not be admitted, which changes behaviour on upgrade.
- **A special "everyone" principal kind.** The root folder already means exactly that under the folder
  rule, and it is visible and removable in the editor like any other principal. A fourth kind would add
  a concept with no new power.
- **Dropping an open client's admitted groups.** They change no admission, but the `groups` claim in mode
  `client` lists them; dropping them would change ID tokens on upgrade.
- **A goose Go migration** (a Go function registered with goose) to generate UUIDs and audit events. All
  migrations here are plain SQL files embedded per dialect; Decision 1's composite key removes the need.

### 4. The built-in `idp-admin` client keeps its own rule

`idp-admin` admits every active user, as the admin-api spec requires. Who may then *do* anything in the
admin app is decided by ACL entries, not by admission: a user without entries signs in and sees an empty
tree. Its reserved row gets no principals, and `Admitted` returns "admitted" for an active user when
`c.ID == directory.AdminClientID`, before consulting any list.

Rejected:

- **Giving the reserved row a root-folder principal in the migration.** It would work, but the row is
  hidden from the directory (no admin can read or edit its list), its other settings already ignore the
  row, and a stray `DELETE FROM client_principals` would lock every administrator out of the separate
  admin host. The rule belongs where the rest of its configuration lives: in `oidc.New`.

### 5. The admission check, its query shape and cost

New `Admitted` (same signature, same callers):

```go
func Admitted(tx *gorm.DB, c directory.Client, userID uuid.UUID, now time.Time) (bool, directory.User, []directory.Group, error) {
	// 1. the user, active (unchanged)
	// 2. groups := directory.GroupsOfTx(tx, userID, now) (unchanged; the claims need them)
	// 3. c.ID == directory.AdminClientID → admitted
	// 4. ids := userID + group ids + directory.FolderLine(tx, u.FolderID)
	// 5. admitted := a client_principals row exists for (c.ID, any of ids)
}
```

`directory.FolderLine(tx, folderID)` reads one row, `SELECT path FROM folders WHERE id = ?`, and splits it
into the folder ids from the root down. Step 5 is one indexed query:

```sql
SELECT 1 FROM client_principals
WHERE client_id = ? AND principal_id IN (?, ?, …)
LIMIT 1
```

The bound list is: the user, every group the user is in (transitively), and every folder from the root to
the user's folder. For alice in `staff/engineering`, member of `engineering-leads` and through it of
`wiki-editors`:

```
0193a0c4-0001-7000-8000-000000000201   alice (user)
0193a0c4-0001-7000-8000-000000000302   engineering-leads (group, direct)
0193a0c4-0001-7000-8000-000000000301   wiki-editors (group, through engineering-leads)
00000000-0000-0000-0000-000000000001   / (folder)
0193a0c4-0001-7000-8000-000000000101   staff (folder)
0193a0c4-0001-7000-8000-000000000103   staff/engineering (folder)
```

Values in the `IN` list are built in Go and bound as parameters; no `LIKE prefix || '%'` or `CONCAT`,
which the migrations README rules out because the dialects disagree on them.

**Cost per check**, counted in queries:

| | today, open client | today, restricted | after |
|---|---|---|---|
| user row | 1 | 1 | 1 |
| groups (breadth-first, one query per nesting level, *d* levels) | d + 1 (+1 load) | d + 1 (+1 load) | d + 1 (+1 load) |
| client's groups | – | 1 (all rows of the client) | – |
| folder path | – | – | 1 (primary key lookup) |
| principals | – | – | 1 (`LIMIT 1`, primary key range) |

So one query more than today's restricted path and two more than today's open path, each a primary-key
lookup. The `IN` list holds typically 5–20 ids (tree depth plus group count), far below any dialect's
parameter limit. The user and folder lookups could be one join; not worth the extra code for a primary-key
read. The checks happen at authorization, token, refresh, userinfo and introspection: per request, not
per resource access, so this is not a hot loop.

Rejected:

- **Joining on the path in SQL**: `JOIN folders f ON f.id = cp.principal_id AND user_path LIKE f.path ||
  '%'`. Concatenation differs per dialect (`||` vs `CONCAT`), and it trades a bounded `IN` list for a
  scan of every folder principal of the client.
- **Expanding folders into user ids at write time** (store "admitted users" and maintain them on moves).
  Every move, create and delete would have to update every affected list; that is the drift the owner's
  rule is meant to avoid.
- **Using access-control's 5-second principal cache.** Admission has never been cached; a cache would let
  a user moved out of `staff/engineering` refresh once more inside the window. Not worth it for one more
  primary-key read.

### 6. My apps and the `groups` claim

`Applications` (My apps) asks the same question for every client with a launch URL. Instead of loading
every `client_groups` row of the database as today, it runs one query with the same id list:

```sql
SELECT DISTINCT client_id FROM client_principals WHERE principal_id IN (?, ?, …)
```

and keeps the clients with a launch URL among them (the reserved `idp-admin` row has no launch URL and
never appears).

`groupsClaim` with `groups_claim = 'client'` keeps the user's groups that are on the client's list as
`group` principals (`principal_kind = 'group'`); `'all'` is unchanged.

**Accepted trade-off: the `groups` claim in mode `client` is tied to admission.** Today an open client can
list a group purely to filter its claim; after this change every listed group also admits its members.
Two consequences, both accepted:

- *Migrated open clients.* `grafana` was open and listed `ops` only for its claim; after 00009 it lists `/`
  and `ops`. Nothing changes while `/` is there. An administrator who later narrows `grafana` by removing
  `/` will find that `ops` members, wherever they sit, are still admitted. The upgrade note (task 7.2) says
  so: "groups listed on a formerly open client also admit their members; check them before removing `/`".
- *Claim wider than admission is impossible.* A client that admits `staff` and wants `contractors` in its
  claim cannot have that without admitting every contractor. The escape is `groups_claim = 'all'`, which
  passes every group of the user and needs no list.

Rejected: **a second list "groups for the claim"**, separate from admission. It would need its own table
(or a `purpose` column on `client_principals` that every admission query must filter on), its own add and
remove endpoints, permission rows and editor section, for a need nobody has stated yet; the coupling
existed for restricted clients already and nobody missed the separation there.

### 7. Worked example: alice moves from `staff/sales` to `staff/engineering`

The tree and lists:

```
/                                   (root, 00000000-0000-0000-0000-000000000001)
├── staff
│   ├── sales          alice (until the move)
│   └── engineering    bob
└── apps
    ├── wiki     client wiki   principals: folder staff/engineering, group wiki-editors
    └── crm      client crm    principals: folder staff/sales
```

alice is in no group. Before the move, on Monday morning, she has:

- an idp session (signed in at 08:00, `__Host-idp_session`);
- a sign-in to `crm` with `offline_access`: a grant row with a refresh token, and an access token issued
  at 08:58 (lifetime 300 seconds, so `exp` 09:03).

She has no sign-in to `wiki`: opening it at 08:30 got the 403 page "You have no access to Wiki. If you are signed in with the
wrong account, sign out and try again." with a "Sign out" link, because none of `alice`, `/`, `staff`, `staff/sales` is on wiki's list.

At **09:00** an administrator holding `admin` on alice and `create` on `staff/engineering` moves her
(`POST /api/objects/{alice}/move` with `{"folder_id": "<staff/engineering>"}`). One row changes:
`users.folder_id`. Nothing in `client_principals` changes, no event mentions `wiki` or `crm`.

What happens next, with the times:

| When | Request | Check | Answer |
|---|---|---|---|
| 09:01 | browser opens `wiki`, `/oauth2/authorize?client_id=wiki…` | ids now include `staff/engineering` → on wiki's list | code issued, no new password prompt (the idp session is valid) |
| 09:01 | `wiki` exchanges the code | `grantAlive` → admitted | tokens issued |
| 09:01 | My apps (`GET /api/me/applications`) | `wiki` listed, `crm` gone | |
| 09:02 | `crm`'s backend calls `/oauth2/userinfo` with the 08:58 access token | `staff/sales` no longer on alice's line | 401, `WWW-Authenticate: Bearer error="invalid_token"` |
| 09:02 | `crm` introspects that access token | same | `{"active": false}` |
| 09:02 | an API that verifies `crm`'s access token *locally* against the JWKS | no call to the idp | accepted until `exp` 09:03: the stated limit (Non-Goals) |
| 09:05 | `crm` refreshes with its refresh token | `grantAlive` → not admitted | `invalid_grant`, and the grant is **revoked** (deleted) |
| 09:30 | the move is undone: alice back in `staff/sales` | | `crm`'s old refresh token stays dead; `crm` must send alice through `/oauth2/authorize` again (silently, with `prompt=none`, while her idp session lasts), and her `wiki` sign-in dies at its next refresh |

Moving a **folder** behaves the same way by construction: if `staff/engineering` itself is moved to
`apps/engineering`, it is the same folder id, so `wiki` keeps admitting its users; if `staff/sales` is
moved *into* `staff/engineering`, everyone in sales is admitted to `wiki` from that moment.

### 8. Deleting a user, group or folder

Today `DeleteGroup` calls `unadmitGroup`, which deletes the group's `client_groups` rows and records one
`client.groups` event per affected client with `"reason": "group deleted"`. This generalises to
`unadmit(tx, actor, id, kind, name)`, called from `DeleteUser`, `DeleteGroup` and `DeleteFolder` inside
their transactions. All three already take the tree lock (`directory.LockTree`) first, and adding or
removing a principal takes it too (Decision 9), so no addition can commit a row naming an object that a
concurrent delete has already unadmitted. The lock matters because `principal_id` has no foreign key:
without it, on PostgreSQL or MariaDB (READ COMMITTED), admin A's add could look up group G, admin B's
`DeleteGroup` could unadmit G and commit, and A's insert would then commit a row naming a deleted group.
Every other writer of a foreign-key-less principal reference does the same (`access` grants,
`directory` memberships).

```json
{
  "action": "client.principals",
  "target": {"id": "0193a0c4-0001-7000-8000-000000000401", "kind": "client"},
  "related_id": "0193a0c4-0001-7000-8000-000000000204",
  "detail": {
    "client_id": "wiki",
    "added": [],
    "removed": [{"id": "0193a0c4-0001-7000-8000-000000000204", "kind": "user", "name": "carol"}],
    "reason": "user deleted"
  }
}
```

A folder can only be deleted when empty, so listing it admitted nobody at that point; it is removed from
the lists all the same, so no row ever names a missing object. Removing the last principal does not
"open" the client: an empty list admits nobody (oidc scenario "Deleting the only principal does not open
the client"). The root folder cannot be deleted.

Rejected:

- **`ON DELETE CASCADE` per kind**: silent, see Decision 1.
- **Leaving dangling rows and filtering at read time**: a dangling user id could in theory never match
  (UUIDs are not reused), but listings would have to hide ghost rows and audit would not say that access
  changed.

### 9. Admin API: one principal per operation

Two endpoints, shaped like group members (`POST /api/groups/{id}/members`, `DELETE
/api/groups/{id}/members/{member}`) and ACL entries (`POST /api/objects/{id}/acl` with a bare
`principal_id`):

**Add** the folder `staff/engineering` to `wiki`:

```http
POST /api/clients/0193a0c4-0001-7000-8000-000000000401/principals
Content-Type: application/json

{"principal_id": "0193a0c4-0001-7000-8000-000000000103"}
```

**Remove** the group `wiki-editors` from `wiki`:

```http
DELETE /api/clients/0193a0c4-0001-7000-8000-000000000401/principals/0193a0c4-0001-7000-8000-000000000301
```

Both answer 200 with the client as `GET /api/objects/{id}` renders it (excerpt, after the add and before
the remove):

```json
{
  "id": "0193a0c4-0001-7000-8000-000000000401",
  "kind": "client",
  "name": "wiki",
  "client_id": "wiki",
  "display_name": "Wiki",
  "confidential": true,
  "groups_claim": "client",
  "principals": [
    {"id": "0193a0c4-0001-7000-8000-000000000103", "kind": "folder", "name": "engineering",
     "path": [{"id": "00000000-0000-0000-0000-000000000001", "name": "/"},
              {"id": "0193a0c4-0001-7000-8000-000000000101", "name": "staff"}]},
    {"id": "0193a0c4-0001-7000-8000-000000000301", "kind": "group", "name": "wiki-editors",
     "path": [{"id": "00000000-0000-0000-0000-000000000001", "name": "/"},
              {"id": "0193a0c4-0001-7000-8000-000000000501", "name": "apps"},
              {"id": "0193a0c4-0001-7000-8000-000000000502", "name": "wiki"}]}
  ],
  "permissions": ["read", "write"]
}
```

- `principals` replaces `admitted_groups`; `restricted` is gone. It is rendered only on the single-object
  answers (`GET /api/objects/{id}` and the answers of writes to one client), not in children listings or
  search results: today every listed client costs one `ClientGroups` query, and with the folder path it
  would cost two or three. The admin app reads principals only in the client editor, which loads the
  single object. Order: folders, then groups, then users,
  each by name. A user is named by username, a group by name, a folder by its name.
- **Reference shape.** Each principal is a reference in the common shape `admin-ux` introduces for every
  related object (its design Decision 12), reduced to what this change needs: `id`, `kind`, `name`, and,
  only when the caller can read the principal, `path`: the **readable** folders *above* it, root first, as
  `{id, name}`, by the rule `GET /api/objects/{id}` already uses for its own `path`. The folder itself is
  not in its `path` (it is the reference's `name`); `engineering` under `staff` and under `apps` differ by
  their paths. For a principal the caller cannot read, `path` is absent, so nothing beyond the relation
  "`read` on the client shows its principals" is revealed. Cost: the answer's existing `access.Effective`
  call covers the principals' paths, plus one query for the names of the readable ancestors. Using the
  same shape now saves `admin-ux` a second change of the field (it would otherwise replace a
  `"/staff/engineering"` string).
- **Kind** is derived by the server from the id (it must look the id up anyway, for existence and
  readability).
- **Permissions**: adding needs `write` on the client and `read` on the principal; removing needs `write`
  on the client only, so an administrator who cannot see a listed group can still take it off (today's
  "a group already admitted MAY be dropped without `read` on it").
- **Idempotent add**: adding a principal that is already listed answers 200, changes nothing and records
  no event, the way adding an existing member renews rather than fails. It still requires `read` on that
  principal, so the endpoint cannot be used to probe whether an unreadable id is on the list beyond what
  `read` on the client already shows.
- **Errors**: add with an id that does not exist or that the caller cannot read → 403 (the visibility rule
  for objects named in a body); add with a readable client → 422 naming `principal_id`; remove of an id
  that is not on the list → 404.
- **Audit**: one `client.principals` event per operation that changes something, with the principal in
  `added` or in `removed`, in the same shape as in `principals` (e.g. `{"client_id": "wiki", "added":
  [{"id": "…0103", "kind": "folder", "name": "engineering"}], "removed": []}`): `id`, `kind`, `name`, the
  caller-independent part of the reference (an audit record must not depend on who reads it). The principal is also the event's related object (`related_id`, as membership events relate the
  member), so the audit section of `carol` or of `staff/engineering` shows "added to / removed from
  `wiki`" without a new query path.
- **Locking**: add and remove take `LockTree` before looking anything up (see Decision 8). Under the lock
  the "already listed?" check and the insert cannot interleave with a second add of the same principal,
  so two simultaneous adds both answer 200 and one row exists, instead of the second failing on the
  primary key with a 500.
- **Create and patch**: `POST /api/folders/{id}/clients` and `PATCH /api/objects/{id}` no longer know
  `restricted`; a body carrying it is answered 400 like any field the kind does not have. A new client
  starts with an empty list and admits nobody until principals are added (owner-confirmed).

Why per-principal, with a two-administrator walkthrough. `wiki` lists `wiki-editors`. At 10:00:00 Anna
opens `wiki` and Ben opens `wiki`; both see `[wiki-editors]`. Anna adds `staff/engineering`; Ben removes
`wiki-editors`.

| | with a replace-the-list `PUT` | with `POST` / `DELETE` |
|---|---|---|
| Anna sends | `PUT [wiki-editors, staff/engineering]` | `POST {staff/engineering}` |
| Ben sends (from his stale view) | `PUT []` | `DELETE …/wiki-editors` |
| result | `[]`: Anna's addition is silently lost | `[staff/engineering]`: both intents kept |

The old editor narrowed this window by re-reading the client before each `PUT`, but could not close it.
With one operation per principal there is nothing to merge.

Rejected:

- **Replace-the-list `PUT /api/clients/{id}/principals`** (`{"principal_ids": […]}`), the shape of
  today's `PUT …/groups`: the lost update above between two administrators, and a permission rule that has
  to diff the list to tell additions (need `read`) from kept entries (do not).
- **Body with `id` and `kind`** (`{"principal": {"id": "…", "kind": "folder"}}`). The lookup yields the
  kind; a client-supplied kind is one more thing that can disagree. The ACL grant takes a bare
  `principal_id` for the same reason.
- **Keeping `PUT /api/clients/{id}/groups`** with mixed kinds, or as an alias. The name would lie, and the
  only caller is the admin app in the same binary.
- **Accepting `principal_ids` in the create body** (`POST /api/folders/{id}/clients`), so a client is usable
  in one call. It would copy the add rule (`read` on each principal, 403/422 cases) into a second endpoint
  and make creation partially fail on an unreadable principal; the editor adds principals right after
  creation. Owner decision: not accepted.
- **Add answering 409 when already listed.** Callers (and a double-clicked button) would have to treat
  "already there" as success anyway.

### 10. Admin app: minimal adaptation

This change lands before `admin-ux`, so it adapts the existing client editor of `admin-ui`;
`frontend/projects/admin/src/app/`:

- `admin-api.ts`: `ClientObj` loses `restricted` and `admitted_groups`, gains
  `principals: (Ref & { kind: 'user' | 'group' | 'folder'; path?: { id: string; name: string }[] })[]`; `setClientGroups` becomes
  `addClientPrincipal(id, principalId)` and `removeClientPrincipal(id, principalId)`, each returning the
  client.
- `fields.ts`: `CLIENT_ACCESS` (its only field was the `restricted` checkbox) is removed; the groups-claim
  option "Only the client's admitted groups" becomes "Only groups listed under Who may sign in".
- `client-editor.ts`: the "Access" attribute form (now without fields) goes; the section keeps its place,
  titled "Who may sign in", and the list "Admitted groups" becomes its content: one row per principal with
  the kind's icon and its name, followed by its `path` when present (`staff › engineering`), "Remove" with `write`; an empty list reads
  "Nobody may sign in. Add a user, group or folder."; the picker's `kinds` become `['user', 'group',
  'folder']`, which by the existing picker rule also offers the tree for folders. The fresh `GET` before
  each change goes: each add or remove sends one operation and shows the client it answers with.

Nothing else in the app changes. `admin-ux` replaces the editor later, building on these endpoints.

**Ordering with `admin-ux`.** `admin-ux` is in flight and its deltas MODIFY the same requirements
(admin-api "Visibility" and "Operation permissions", admin-ui "Client editor") in wording written against a
replace-the-list `PUT`. Since this change is archived first, `admin-ux`'s author rebases those deltas onto
the archived text: the two table rows "Add a principal to a client" / "Remove a principal from a client",
"principals" for "admitted principals", `POST`/`DELETE` for `PUT`, and its concurrency scenario.

### 11. Tests

- **Migration data move**, on all three dialects: a `dbtest` helper that migrates a fresh database only up
  to `00008` (goose's `Provider.UpTo(ctx, 8)` on the real `migrations.FS(dialect)`), inserts the five
  clients of Decision 3's example with their `client_groups` by raw SQL (the Go `Client` struct no longer
  has `Restricted`), then runs `db.Migrate` with the full set and checks the rows of
  `client_principals` and that `clients` has no `restricted`.
- **Store tests** (`internal/directory`, `dbtest.Each`): add and remove principals of all three kinds
  (rows, one event each with the right `added`/`removed`); adding an existing principal records nothing;
  removing one not listed is `ErrNotFound`; a client refused as principal; deleting a user, group and
  empty folder removes them from lists with one event per client.
- **Gate tests** (`internal/oidc`, `dbtest.Each`): user, group (nested, expired membership not counting),
  folder (own, ancestor, sibling not); empty list admits nobody; `idp-admin` admits without a list; the
  move of Decision 7: authorize refused → move → authorize succeeds; refresh of a client listing the old
  folder → `invalid_grant` and grant gone; userinfo → 401; My apps follows the move; the `groups` claim in
  mode `client` lists only group principals.
- **Handler tests** (`internal/web`): add a folder → 200 with `principals` and its `path` of readable folders as `{id, name}`, and no `path`
  on a principal the caller cannot read; add again → 200,
  no second event; add an unreadable principal → 403; add a client → 422; remove a principal the caller
  cannot read, with `write` on the client → 200; remove one not listed → 404; without `write` → 403;
  `restricted` in a patch → 400; `PUT …/groups` → not routed.
- **Admin app** (vitest, basic): the editor renders three kinds and the empty-list text.

## Risks / Trade-offs

- **New clients admit nobody** until someone adds principals. That is the owner's rule (confirmed); the
  editor's empty text says so. `dev rp` sets the root folder itself.
- **Access tokens outlive an admission change** at resource servers that verify them locally, up to the
  client's access-token lifetime (default 5 minutes). Unchanged from today; userinfo and introspection do
  see the change at once.
- **An admitted root folder is very broad.** Migrated open clients show `/` in their list, which makes the
  breadth visible for the first time; administrators may narrow it. That is intended.
- **Principal names in a client's JSON** are shown to anyone with `read` on the client, even for
  principals they cannot read, as admitted group names are today (admin-api "Visibility" names a client's
  principals as a relation `read` shows). Paths are not: only readable principals carry one, and it holds
  only readable folders. Rejected: a full path string of every folder name above (`/staff/engineering`),
  which would show names of folders the caller cannot read.
- **A readable path can have gaps** (carol reads `staff/engineering` but not `staff`), so two folders of
  the same name may look alike to a narrowly delegated administrator. Accepted: the same holds for the
  object breadcrumb everywhere else in the app.
- **MariaDB, partial 00009**: DDL is not transactional there; the implicit commits after each DDL statement mean a failure after the
  `INSERT`s leaves `client_principals` filled while `client_groups` and `restricted` still exist; re-running
  then fails on `CREATE TABLE`. The remedy is the backup, as for every migration.

## Migration Plan

1. Back up the database (as for every upgrade).
2. Start the new binary; goose applies 00009 before the listener opens.
3. Check in the admin app that formerly open clients list `/` and restricted ones their groups.

Rollback: restore the backup and run the previous image; the previous binary refuses a database at
version 9.

## Resolved Questions

- Create does not accept principals (Decision 9, rejected alternatives).
- Per-principal `POST`/`DELETE` instead of a replace-the-list `PUT` (Decision 9).
- This change lands before `admin-ux`; task 6 adapts the existing editor.
- New clients admit nobody until principals are added: confirmed by the owner.

## Implementation notes

Small deviations and choices made while implementing; none changes behaviour the specs describe.

- **`ClientPrincipals` returns `[]directory.Object`** (id, kind, name and the object's own
  materialized path, exactly as `Locate` gives it: a folder's `path`, a user's or group's
  `LeafPath`) instead of a separate "folder path" field. The folders *above* a principal are the
  proper prefixes of that path in both cases, so the handler derives them with the same helper
  (`above`) it uses for the object's own breadcrumb, and asks `access.Effective` once for the
  client's path, its ancestors, every principal's path and every principal's ancestors. Folder
  names are then read in one query through a new `directory.FolderNames(ctx, ids)` (the old
  `objectAnswer` read one folder per ancestor).
- **`path` absent vs. empty.** A principal the caller can read always carries `path`, possibly
  `[]` (carol reads `staff/eng` recursively but neither `/` nor `staff`); a principal she cannot
  read carries no `path` at all. The Go field is a `*[]ref` with `omitempty` so that the two cases
  stay distinguishable in JSON.
- **Removing a stray row.** `RemoveClientPrincipal` still removes a row whose principal no longer
  exists (it cannot arise while every delete calls `unadmit`, but a hand-edited database could hold
  one); the event then names it by id and kind only.
- **`directory.PathIDs(path)`** parses a materialized path into ids; `FolderLine` uses it.
- **The migration test** is `TestMigration00009` in `backend/internal/db/migrate_test.go`, through
  the new `dbtest.EachUpTo(t, 8, fn)`, which shares database creation with `dbtest.Each`
  (`empty`) and uses goose's `Provider.UpTo` without a lock (one test, one database).
- **Editor path text** joins the readable folder names with ` › `, root included: the folder
  `engineering` under `staff` reads `engineering  / › staff`.
- **Hand check (task 8.5)** was done without a browser: the dev SQLite database after 00009 lists
  `/` on `dev-rp` and `wiki-editors` / `sales` on the formerly restricted `wiki` / `crm`; on a copy
  of that database, `Admitted` lets `admin`, `bob` and `carol` into `dev-rp` and refuses the
  disabled `alice`; a client listing only `staff/engineering` refused `carol` (in `staff/sales`)
  and admitted her after `Move`. A browser sign-in through `dev rp` is left to the owner.
