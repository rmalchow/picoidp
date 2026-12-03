## Context

### Words used below

- **Membership**: one row of `memberships`: a group (`group_id`), one member, an optional `expires_at` and
  a `note`. Until this change the member is either a user (`member_user_id`) or a group
  (`member_group_id`); a `CHECK` makes exactly one of the two non-NULL.
- **Nesting**: a membership whose member is a group. `wiki-editors ← eng-admins` below means "the group
  `eng-admins` is a member of `wiki-editors`". The group that holds the row (`wiki-editors`) is the
  **outer** group, the member group (`eng-admins`) the **inner** one.
- **Transitive expansion**: following nesting rows upwards until nothing new turns up. bob is in
  `eng-admins`, `eng-admins` is in `wiki-editors`, so the expansion says bob is in `wiki-editors` too.
- **Principal set**: in access-control, everything an ACL entry may name in order to reach a user: the
  user itself, its groups, and every folder on the path of the user and of each of those groups
  (`access.expand` in `backend/internal/access/principals.go`). Cached per user for 5 seconds.
- **Client gate**: `oidc.Admitted` in `backend/internal/oidc/gate.go`, which decides whether a client lets
  a user sign in. Since `client-admission` a client lists **principals** (users, groups, folders); a listed
  group admits its members.
- **Flattening**: replacing nesting by the direct memberships it implied, once, on upgrade.
- **Go migration**: a goose migration written as a Go function instead of an SQL file. goose's provider
  (`github.com/pressly/goose/v3` v3.30, already a dependency) runs Go and SQL migrations in one version
  sequence, under the same lock, and records them in the same `goose_db_version` table. This repo has had
  SQL migrations only so far.

### Where nesting is walked today

A grep of `backend/`, `frontend/projects/`, `openspec/specs/` and `docs/` for `nested`, `transitive`,
`member_group`, `MemberGroup` and `cycle` finds these, and nothing else that depends on nesting (`ErrCycle`
for folder moves and `theme.ts`'s colour cycle are unrelated):

| Place | What it does with nesting |
|---|---|
| `internal/directory/memberships.go` `AddMember` | accepts a group as member; runs `checkCycle` for one |
| `memberships.go` `checkCycle`, `model.go` `CycleError` | breadth-first search for a path back to the outer group; names the path in the error |
| `memberships.go` `GroupsOf`, `GroupsOfTx` | breadth-first walk upwards from a user or group; used by the three rows below |
| `internal/access/principals.go` `expand` | principal set: `GroupsOfTx(user)`, then the folders of each group |
| `internal/oidc/gate.go` `Admitted` | `GroupsOfTx(user)` for the client gate, and hands the groups on to the `groups` claim (`claims.go`) and to My apps |
| `memberships.go` `Members(group, transitive)` | walk downwards to users; called only by tests (`store_test.go`, the bootstrap test) |
| `memberships.go` `loadMember`, `member.col()`, `RemoveMember` | pick `member_user_id` or `member_group_id` by the member's kind |
| `internal/directory/browse.go` `Memberships`, `MembershipsOf` | list a group's user *and group* members; list memberships of a user *or group* |
| `internal/directory/groups.go` `DeleteGroup` | counts `group_id = ? OR member_group_id = ?` for the audit detail |
| `internal/directory/purge.go` `PurgeExpired` | `loadMember` may load a group |
| `internal/web/admin_members.go` `memberships` | `GET /api/principals/{id}/memberships` returns `direct` and `all` (`GroupsOf`), for users and groups |
| `internal/web/admin.go` `adminFail` | `ErrCycle` → 409 `cycle` (stays, for folder moves) |
| `frontend/projects/admin/src/app/memberships.ts` | "Also through nesting" list from `all` |
| `frontend/projects/admin/src/app/members.ts` | member picker with kinds `['user', 'group']` |
| `frontend/projects/admin/src/app/rules.ts` | Memberships tab for users *and groups* |
| `frontend/projects/admin/src/app/admin-api.ts` | `Memberships.all` |
| migrations `00002_directory.sql` (×3) | `member_group_id`, its `CHECK`, `UNIQUE`, foreign key and index `memberships_group` |
| tests | `store_test.go` `TestMemberships` (nesting, cycle), `oidc/gate_test.go` case "group, nested", `web/admin_test.go` (`m["all"]`) |
| specs | directory (Memberships, Transitive membership, Membership expiry, Delete, Purpose line), access-control Principals, oidc Client gate and Claims by scope, admin-api Visibility and Memberships over the API, admin-ui Directory browser |
| docs | none outside specs (`docs/proposals/idp-core` is a shaping document without authority and is left as it is) |

## Goals / Non-Goals

**Goals**

- A group's members are users. Every question "which groups is this user in" and "who is in this group"
  is one direct lookup.
- Upgrading changes nobody's access at the moment of the upgrade.
- The schema cannot hold nesting any more.

**Non-Goals**

- Replacing groups of groups automatically by folder principals. Whether `staff-all` should become the
  folder `staff` in an ACL entry or on a client is an administrator's decision; the migration keeps the
  group and fills it with users.
- Dynamic groups ("everyone in folder X", "everyone in groups A and B"). A folder already is the first;
  the second is what this change removes.
- Changing the shape of the admin app beyond removing the nested list (`admin-ux` redesigns it).

## Decisions

### 1. A member is a user; everything else is refused

`AddMember(ctx, actor, groupID, memberID, …)` keeps its signature. It locates the member; a user is added
or renewed as today. Any other kind (group, folder, client) is refused with
`&InvalidError{Field: "member_id", Reason: "must be a user"}`, which the admin API already answers with
**422** naming the field (as `client-admission` does for a client offered as principal, field
`principal_id`). The field is named after the request body's key, `member_id`, so the app can put the
message beside the picker. An id that names nothing stays `ErrNotFound`. Today `loadMember` refuses a folder or client with the field `member`; that name changes to
`member_id` with this change, which the app shows beside the picker either way.

Order of checks in `POST /api/groups/{id}/members` is unchanged: `members` on the group, then `read` on
the member (403 for an unreadable or missing member, the Visibility rule for ids in a request body), then
the directory's rules. So a group the caller cannot read answers 403, one it can read answers 422.

`checkCycle` and `CycleError` are deleted. `ErrCycle` itself stays: `MoveFolder` still refuses to move a
folder below itself with it, and the admin API still maps it to 409 `cycle` for that.

*Rejected:*

- **Keep nesting and explain it better.** That is what the first `admin-ux` draft did: paged nested
  members, `via` on every derived row, and a rule that nested members are shown only through groups the
  caller can read. It grew the API and the app for a feature whose purpose folders now serve.
- **Allow nesting one level deep.** Still needs the expansion in four places and still hides members one
  click away; and "one level" invites the question why not two.
- **Refuse with 409.** 409 means a conflict with the current state (a taken name, a cycle). A group as
  member is invalid whatever the state, which is 422 in this API.

### 2. Flattening rule

For every outer group **O** and every user **u** that the transitive expansion of today reaches from O
through **at least one** nesting row:

- the **path expiry** of one path O ← G1 ← … ← Gk ∋ u is the earliest `expires_at` of all its rows (the
  nesting rows and u's row in Gk); `NULL` means "never" and is later than any time;
- of several paths the one with the **latest** path expiry wins (u was in O as long as any path held);
- **for the walk**, rows already expired at the time of the migration count as absent (nesting rows and
  user rows in inner groups), as they do for the expansion today. u's **own row in O** is looked up
  *regardless of expiry* (next table): an expired, not yet purged own row is common, because the purge
  runs daily and only after the migrations, and inserting next to it would break
  `UNIQUE (group_id, member_user_id)` and stop every start;
- the **note** is `flattened from nested group G1`, or for a longer path
  `flattened from nested groups G1 > G2 > … > Gk` (G1 is the group that was the member of O; the chain is
  why u was in O). Cut, rune-safe, to the note limit of 1024 characters (MariaDB's `VARCHAR(1024)` counts
  characters) if it is longer.

**How it is computed: a widest-path fixpoint per outer group.** "Latest of the per-path earliest
expiries" is the *widest path* problem (maximise the minimum along the path). Per outer group O every
group reachable from O gets a label: the best path expiry from O to it and the predecessor on that path.
Start with O's unexpired group members, labelled with their row's expiry; then repeatedly, for each
labelled group G and each unexpired nesting row G ← H, offer H `min(label(G), row expiry)` and keep it if
it is later than H's label, or equal and G's `name_key` sorts before the current predecessor's. Labels
only grow over a finite set, so the loop ends, stored cycles included. Then each unexpired user row
H ∋ u offers u `min(label(H), row expiry)` the same way. The note's chain is read back along the
predecessors. Ties are therefore broken by `name_key` at each step, not by path length: a shortest-path
tie-break has no optimal substructure (the best prefix to a group by expiry need not be the shortest one)
and would force enumerating every simple path, which is exponential on pathological graphs. The tie-break
only decides the note's text; the expiry is exact either way.

Then, per (O, u):

| u's own row in O | Result |
|---|---|
| none | a new membership (O, u) with the path expiry and the note |
| unexpired, `expires_at` NULL or not earlier than the path expiry | left as it is: it already grants at least as long |
| expired, or earlier than the path expiry | renewed: `expires_at` and `note` replaced by the path's, as `AddMember` does for a renewal |

Finally every row with `member_group_id IS NOT NULL` is deleted, expired ones included.

**What becomes visible.** `GET /api/groups/{id}/members` lists a group's members whether the caller can
read them or not (the admin-api Visibility exception for relations). Before, `read` on `staff-all` showed
five group names; after, it shows 21 usernames, some in folders a delegated administrator cannot read.
That is the existing rule applied to more rows; the owner accepts it knowingly with this change, and the
upgrade note says so.

**Worked example.** The dev data of the first `admin-ux` draft (Decision 16 there, before its revision)
had two nestings; any database shaped like it flattens like this. Before:

| Group (folder) | User members | Group members |
|---|---|---|
| `engineering` (`staff/engineering`) | alice, bob, frank, grace, heidi, ivan, judy, mallory | – |
| `sales` (`staff/sales`) | carol, dave, erin, niaj, olivia | – |
| `support`, `hr`, `finance` | peggy, rupert, sybil, trent; uma, victor; walter, xena | – |
| `staff-all` (`staff`) | – | `engineering`, `sales`, `support`, `hr`, `finance` |
| `eng-admins` (`staff/engineering`) | bob, frank; alice until 2027-01-31, note "on-call rotation" | – |
| `wiki-editors` (`staff`) | carol, uma; zoe until 2027-02-28, note "wiki migration contract" | `eng-admins` |

After `00010`:

| Group | Members | Rows written |
|---|---|---|
| `staff-all` | the 21 staff users, each without expiry; alice's note `flattened from nested group engineering`, carol's `flattened from nested group sales`, and so on | 21 added, 5 group rows deleted |
| `wiki-editors` | carol, uma, zoe unchanged; bob and frank without expiry, note `flattened from nested group eng-admins`; alice until **2027-01-31** (the nesting row has no expiry, her row in `eng-admins` ends 2027-01-31: the earliest is 2027-01-31), same note | 3 added, 1 group row deleted |
| all others | unchanged | – |

Two variations show the other rules:

- *Several paths.* Had `eng-admins` also been a member of `staff-all`, alice would reach `staff-all` via
  `engineering` (no expiry) and via `eng-admins` (2027-01-31). The later one wins: no expiry, note naming
  `engineering`.
- *An own row already there.* Had alice also been a direct member of `wiki-editors` until 2026-12-31 with
  the note "pilot", the path via `eng-admins` (2027-01-31) is later: her row is renewed to 2027-01-31 with
  the flattening note, and the audit event keeps "pilot" as the previous note (Decision 4). uma, a direct
  member without expiry, would keep her row untouched whatever a path says.

What changes for alice: nothing on the day of the upgrade; her groups, her permissions, the clients that
admit her and her `groups` claim are the same before and after. What changes later: when ivan adds a new
engineer to `engineering`, she is no longer in `staff-all` automatically. That is the point of the owner
decision: "everyone in staff" is the folder `staff`, which an administrator can now list on the client or
grant to instead of `staff-all` (the upgrade note says so).

*Rejected:*

- **Add only where the user has no row at all ("if not already").** In the second variation alice's
  access to `wiki-editors` would end on 2026-12-31 instead of 2027-01-31: the upgrade would cut access
  short. Renewing to the later expiry is what an administrator re-adding her would do.
- **Latest expiry of any row on the path, or of u's own row only.** Both would let a membership outlive
  the nesting row it came through (`wiki-editors ← eng-admins` until March, alice in `eng-admins` without
  expiry: alice was in `wiki-editors` only until March).
- **Keep the outer groups empty and leave it to administrators.** That changes access at upgrade time,
  silently, for everyone who was in a group only through nesting.
- **Replace `staff-all`-style groups by their folder automatically.** A group of department groups is not
  necessarily the same set of people as a folder (users can sit elsewhere and still be in `engineering`),
  and ACL entries and client principals naming the group would have to be rewritten. Not the migration's
  call.

### 3. Where the flattening runs: a Go migration `00010`, then SQL `00011`

The flattening needs, per dialect: a recursive walk with a running minimum of nullable times, fresh UUIDs
for the new rows, and text concatenation for the note.

- **Plain SQL is impractical.** All three databases have `WITH RECURSIVE` (SQLite ≥ 3.8.3, MariaDB ≥
  10.2.2), but SQLite has no UUID function (PostgreSQL has `gen_random_uuid()`, MariaDB `UUID()`, both of
  other versions than the UUIDv7 every store writes); concatenation is `||` in two dialects and `CONCAT()`
  in MariaDB; and "latest of the per-path earliest expiries with NULL as infinity, ties by path length then
  names" is three subtly different queries that `backend/migrations/README.md` asks to move into Go
  ("where dialects differ, the work moves into Go").
- **But it must run before the schema change.** Dropping `member_group_id` destroys the input of the
  flattening. A one-time Go fill at start *after* the migrations, the way `admin-ux` fills its search keys,
  would come too late.

So the data step is a **Go migration with version 10**, registered with goose next to the SQL files, and
the schema step is the **SQL migration `00011_flat_memberships.sql`** in all three dialect directories.
goose runs them in order, 10 before 11, each exactly once, under the migration lock that `db.Migrate`
already takes (PostgreSQL session lock, MariaDB lock table), and in a transaction (`GoFunc.RunTx`).

Shape:

- `backend/migrations/flatten.go`, package `migrations`: `func Go(gdb *gorm.DB) []*goose.Migration`
  returning `goose.NewGoMigration(10, &goose.GoFunc{RunTx: …}, nil)`. The `RunTx` function binds a GORM
  session to goose's `*sql.Tx` (`s := gdb.Session(&gorm.Session{NewDB: true, Context: ctx});
  s.Statement.ConnPool = tx`, which is what GORM's own `Begin` does), so placeholders and time binding are
  GORM's (PostgreSQL needs `$1`, the others `?`), and calls `flatten(s, time.Now())`.
- `flatten` uses **its own row structs** with `member_group_id`, not `directory.Membership`. A migration
  is frozen once shipped; `directory.Membership` loses the field in this very change.
- **The Go step cannot be forgotten.** `db.Migrate(ctx, gdb)` resolves `migrations.FS(dialect)` and
  `migrations.Go(gdb)` itself and passes them with `goose.WithGoMigrations`. A caller that left the Go
  step out would apply 9 → 11 and record 11; the next start with the step would then fail for good on
  goose's "missing (out-of-order) migration: version 10" (and allowing out-of-order would run 10 against
  a dropped column). The fixture tests of `migrate_test.go`, which migrate synthetic file sets, use an
  unexported `migrate(ctx, gdb, fsys, goMigrations)` exposed to tests only (`export_test.go`).
  `cmd/idp/main.go`, `dbtest.fresh` and the client-admission test (`migrate_test.go:79`, today
  `db.Migrate(ctx, gdb, fsys)`) call `db.Migrate(ctx, gdb)`; `dbtest.EachUpTo`'s own provider registers
  `migrations.Go(gdb)` too, so a test migrated "up to 11" really ran 10.
- **Kept stable on purpose**: the step uses only `Raw`/`Exec`/`Find` with explicit columns into its own
  structs, no hooks, associations or `Save`, so GORM upgrades do not change what a frozen migration does.
- The newer-schema check in `db.Migrate` reads `p.ListSources()`, which includes Go migrations, so a
  binary that knows 11 still refuses a database at 12.
- **Idempotent by construction**: after it ran, no nesting row is left, so a rerun (a restored backup
  that recorded 9) finds nothing to do. On a fresh database it finds nothing either.
- `TestParity` compares SQL file names per dialect and is unaffected (version 10 has no file anywhere).

*Rejected:*

- **One Go migration 00010 doing the data and the DDL.** Keeps `admin-ux` at `00011`, but puts three
  dialects' `CREATE TABLE … ENGINE=InnoDB …` into Go strings, out of sight of the side-by-side review that
  the README asks for.
- **A Go hook before `db.Migrate` when the database is at 9.** Runs outside goose's lock: two replicas
  starting together would both flatten, one failing on the `UNIQUE (group_id, member_user_id)`.
- **SQL `00010` moving nesting rows into a holding table, flattened by a Go fill after start.** Leaves a
  table behind that a later migration must drop, and a window in which the server serves with the
  nesting gone and the flattening not done.
- **Migrating with the `goose` CLI in production.** Not a thing here: the binary migrates itself at start
  (`deployment/README.md`); the CLI could not run a Go migration that lives in the binary.

### 4. The flattening is audited, as the system

Every directory write is audited (directory spec, Audit trail). The flattening writes through raw rows,
so it writes the events itself, in the migration's transaction, in the shape `membershipDetail` uses,
plus two keys the normal path never writes: `reason` on every event and `previous` on an update:

| Event | Target / related | Detail |
|---|---|---|
| `membership.add` per new row | O / u | `group`, `member` (kind `user`), `expires_at`, `note`, `"reason": "groups no longer nest"` |
| `membership.update` per renewed row | O / u | as above, plus `previous: {expires_at, note}` |
| `membership.remove` per deleted nesting row | O / the inner group | `group`, `member` (kind `group`), `expires_at`, `note`, the same `reason` |

Actor: `actor_id` NULL, `actor_name` `system`, as `directory.System` writes them; `occurred_at` the
migration's time. For the example: 24 `membership.add`, 6 `membership.remove`.

*Rejected:* **no events**, as `00009` wrote none for `client_groups` → `client_principals`. There the rows
kept their meaning; here the audit trail of `wiki-editors` would otherwise still show `eng-admins` being
added and never removed, and 24 memberships would appear without a trace of who made them.

### 5. The schema forbids nesting: `00011_flat_memberships.sql`

After `00011`, `memberships` has no `member_group_id`, and `member_user_id` is `NOT NULL`:

```
memberships (id, group_id → user_groups ON DELETE CASCADE, member_user_id NOT NULL → users ON DELETE CASCADE,
             expires_at, note, created_at, updated_at, UNIQUE (group_id, member_user_id))
indexes memberships_user (member_user_id), memberships_expiry (expires_at)
```

Per dialect, the simplest statement that each database accepts:

- **PostgreSQL**: `ALTER TABLE memberships DROP COLUMN member_group_id;` drops the column's foreign key,
  the `UNIQUE (group_id, member_group_id)`, the index `memberships_group` and the two-column `CHECK` with
  it (PostgreSQL drops indexes and table constraints involving a dropped column). Then
  `ALTER TABLE memberships ALTER COLUMN member_user_id SET NOT NULL;`.
- **SQLite**: `DROP COLUMN` is refused for a column in an index, a `UNIQUE`, a `CHECK` or a foreign key,
  so the table is rebuilt: `CREATE TABLE memberships_flat (…)`, `INSERT INTO memberships_flat SELECT id,
  group_id, member_user_id, expires_at, note, created_at, updated_at FROM memberships`, `DROP TABLE
  memberships`, `ALTER TABLE memberships_flat RENAME TO memberships`, then the two indexes. No table
  references `memberships`, so the drop and rename touch no foreign key.
- **MariaDB**: the same rebuild, with the `00002` column types, `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4
  COLLATE=utf8mb4_nopad_bin` and **named** table-level foreign keys (`CONSTRAINT memberships_group_fk`,
  `CONSTRAINT memberships_user_fk`), so a later migration is not again stuck with generated names.
  `DROP COLUMN` would first need `DROP FOREIGN KEY memberships_ibfk_3`, a name InnoDB generated and
  nobody wrote down, and the unnamed `CHECK` naming the column. MariaDB commits every DDL statement at
  once, so goose's transaction does not protect this file; it is written to be **re-runnable** instead:
  it starts with `DROP TABLE IF EXISTS memberships_flat;` (a leftover of a failed copy), and swaps the
  tables atomically with `RENAME TABLE memberships TO memberships_nested, memberships_flat TO
  memberships;` before `DROP TABLE memberships_nested;`. A crash before the swap leaves `memberships`
  intact and a rerun starts over; after the swap the copy is in place, and a crash before goose records
  11 only leaves `memberships_nested` behind, which the README tells the operator to drop before the
  rerun. SQLite gets the same `DROP TABLE IF EXISTS` line (harmless; its file is transactional).

**Guard**: the copy (SQLite, MariaDB) and `SET NOT NULL` (PostgreSQL) fail on any row whose
`member_user_id` is NULL, i.e. any nesting row the Go step did not remove. A database migrated by some
path that skipped version 10 therefore stops at `00011` instead of silently losing memberships.

*Rejected:*

- **A `CHECK (member_group_id IS NULL)` and keep the column.** SQLite cannot add a constraint to an existing
  table (it would need the same rebuild), and a column that must always be NULL is clutter every reader
  has to understand.
- **Keep the column, refuse groups in Go only.** The schema would still accept what the specs forbid; the
  owner asked for the schema to say it.
- **Rename `member_user_id` to `user_id`.** Cleaner, but every membership query in `directory`,
  `access` and `oidc` and the frozen Go step would change for a name. The column keeps its name.
- **Rebuild on PostgreSQL too, for uniform files.** The new table's constraints would keep the temporary
  name (`memberships_flat_pkey`): PostgreSQL index names are schema-wide, so the final names are taken
  while the old table exists. Two `ALTER`s are shorter and leave the names as they are.

### 6. Every walk becomes one lookup

| Before | After |
|---|---|
| `GroupsOf(ctx, memberID, now)` / `GroupsOfTx(tx, memberID, now)`: breadth-first upwards | `GroupsOf(ctx, userID, now)` / `GroupsOfTx(tx, userID, now)`: `user_groups JOIN memberships ON group_id = user_groups.id WHERE member_user_id = ? AND (expires_at IS NULL OR expires_at > ?)`, ordered by `name_key` |
| `Members(ctx, groupID, transitive, now)` | deleted; its only callers are tests, which use `Memberships(ctx, groupID)` |
| `loadMember` (user or group), `member.col()` | `loadMember` loads a user or returns the `InvalidError` of Decision 1; queries use `member_user_id` |
| `Membership.MemberGroupID`, `Membership.MemberID()` | deleted; `MemberUserID` becomes `uuid.UUID` (not a pointer; `bootstrap.go` sets it from `u.ID`) |
| `Memberships(group)`: users, then groups | users only |
| `MembershipsOf(member)`: user or group | user only (`ErrNotFound`-free: the handler only calls it for a user) |
| `DeleteGroup`: `group_id = ? OR member_group_id = ?` | `group_id = ?` |
| `PurgeExpired`: `loadMember` may load a group | loads the user |
| `access.expand`: "its groups at now (transitively)" | "its groups at now"; the code is unchanged, `GroupsOfTx` got cheaper |
| `oidc.Admitted`: "directly or transitively" | comment only; the code is unchanged |
| `GET /api/principals/{id}/memberships`: `{"direct": […], "all": […]}`, user or group | `{"direct": […]}`, user only; a group answers 404 like any kind-specific route (`h.target(…, KindUser)`) |

What the client gate costs, for the record: before, `GroupsOfTx` issued one query per nesting level plus
one; after, one query. The principal set keeps its 5-second cache.

`{"direct": […]}` keeps its key although "direct" no longer has a counterpart: the admin app reads it
today and `admin-ux` replaces the endpoint's shape anyway. *Rejected:* renaming it to
`items` here, which would change the app twice.

### 7. Admin app: minimal adaptation

- `memberships.ts`: the "Also through nesting" heading, list and `nested` computed go; the section is
  "Memberships" with the table of the user's groups.
- `rules.ts`: the `memberships` tab only for `user`; `rules.spec.ts` checks that a group has no such tab
  (its URL then falls back to Attributes, as the admin-ui spec already requires for sections an object
  does not offer).
- `members.ts`: picker label "User", kinds `['user']`; a 422 from the API is shown beside the form as
  any other field error.
- `admin-api.ts`: `Memberships.all` removed.

### 8. Tests

- **Migration, all three dialects** (`dbtest.EachUpTo(t, 9, …)`, rows inserted by raw SQL because the Go
  `Membership` struct no longer has `MemberGroupID`; every expiry relative to the test's now, e.g.
  now+30d and now+60d, never fixed dates that go stale): the worked example reduced to what proves each
  rule: `staff-all ← engineering, sales` (two nestings, users without expiry); `wiki-editors ← eng-admins`
  with alice until now+30d in `eng-admins`; a three-level chain `a ← b ← c ∋ u` with expiries on two rows
  (earliest wins, note names `b > c`); two paths to one user (latest wins; equal expiries → the note names
  the `name_key`-first group); a stored cycle `x ← y ← x` (terminates); an own row earlier than the path
  (renewed, `previous` in the event) and one without expiry (untouched); **an own row in O that expired
  yesterday with a path without expiry → one row (O, u), `expires_at` NULL, one `membership.update` with
  `previous`, no insert**; an expired nesting row (contributes nothing, is deleted); an expired user row
  in an inner group (contributes nothing). Then `db.Migrate` with
  `migrations.Go`: the expected rows exactly, no row with a group member, the expected audit events,
  `member_group_id` gone and `member_user_id NOT NULL` (an insert of NULL fails).
- **Guard**: migrate to 9, insert a nesting row, run the SQL files through a bare goose provider
  *without* the Go step → `00011` fails and the row is still there; on MariaDB, deleting the row and
  running again succeeds (the leftover `memberships_flat` is dropped by the file itself).
- **Directory**: adding a group, a folder and a client as member → `InvalidError` on `member_id`; renewal
  as before; `GroupsOf` direct with an expired row; `TestMemberships` loses nesting and cycle cases;
  `DeleteGroup`'s `memberships_removed` count.
- **Gate / claims**: the case "group, nested" goes; a listed group admits its direct member and not a user
  of another group; `groups` claim lists direct groups.
- **Admin API**: `POST …/members` with a readable group → 422 `member_id`; with an unreadable one → 403;
  memberships of a user without `all`; of a group → 404.
- **Admin app**: `rules.spec.ts` (no Memberships tab for a group).

## Dependents

`admin-ux` (`openspec/changes/admin-ux/`, being revised in parallel) relies on this change. Where its
decisions depend on it:

- **Migration number**: its search-keys migration is **`00012_search_keys.sql`** (already so in its
  revised design and tasks).
- **Seed**: may not add a group to a group; `AddMember` refuses it. (Its revised seed already lists the
  folder `staff` on `wiki` instead of `staff-all`, and `wiki-editors` holds users.)
- **Members and memberships listings**: one level only; no `scope`, no `via` on memberships; memberships
  exist for users only, so a group's page has no Memberships section.
- **ACL "through" view**: a user's entries via its groups and folders are one level (`GroupsOf` is
  direct); its design text that calls `GroupsOf` "transitive, cycle-safe" should say direct.
- **Memberships response**: `all` is gone after this change; `direct` remains until `admin-ux` reshapes
  the endpoint.
- **Error table**: membership writes no longer answer 409 `cycle`; they answer 422 `member_id` for a
  non-user.

## Risks / Trade-offs

- **Groups of groups stop following their inner groups.** After the upgrade a new engineer is not in
  `staff-all` unless added. Mitigation: the upgrade note tells administrators to replace such groups by
  folder principals where that is what they meant, and the flattening note on each row says where it came
  from.
- **Revocation through a former inner group no longer works (security-relevant).** Removing alice from
  `eng-admins`, or deleting `eng-admins`, used to take her out of `wiki-editors`, its ACL grants, its client
  admissions and its `groups` claim. After the upgrade it does not: her own row in `wiki-editors` stays.
  Administrators used to offboarding through the inner group will leave access in place. Likewise a holder
  of `members` on `eng-admins` no longer controls who is in `wiki-editors` through it. Mitigation: the
  upgrade note says both, and tells administrators to review every membership whose note starts with
  `flattened from` (and the `membership.add` events with `reason` "groups no longer nest").
- **Wider member listings for delegated administrators** (Decision 2, "What becomes visible").
- **Running replicas break at `00011`.** An old binary still running queries `member_group_id`, so its
  sign-ins and refreshes fail as soon as 11 commits; on PostgreSQL an old replica adding a nesting row
  between 10 and 11 makes 11 fail on every start (10 is recorded and never reruns). The newer-schema check
  protects only starts. Mitigation: the upgrade note says to stop every replica before starting the new
  image (true of `00009` too; the note states it once, generally).
- **A first Go migration.** A new mechanism in a repo that had only SQL. It is goose's own feature, it
  runs under the same lock and in the same version table, and it is confined to one file; the README
  states when a Go migration is allowed (data moves that SQL cannot do portably).
- **Many rows for big nested groups.** A group of groups with thousands of users becomes thousands of
  rows and events, once. The directory is sized for a small organisation; the migration runs in one
  transaction and is linear in the rows it writes.
- **The Purpose line of the directory spec** still says "(nested, optionally expiring)": OpenSpec deltas
  carry requirements, not the Purpose. Correcting it is an explicit step of this change's archive commit
  (tasks 6.3), recorded there as the one edit a delta cannot express, not a hand edit at another time.

## Migration Plan

1. Back up the database (as for any upgrade; there are no down migrations).
2. Stop every running replica.
3. Start the new image. `00010` flattens and audits, `00011` changes the schema, then the server listens.
4. Review memberships whose note starts with `flattened from`: removing a user from the former inner
   group no longer removes them here. Where the group stood for "everyone in a folder", list the folder
   on the client or grant to it instead, and delete the group.

Rollback: restore the backup and run the previous image.

## Implementation notes

Deviations from the decisions above, each the smallest sound one:

1. **Ties in the widest-path fixpoint cannot close a predecessor loop.** Decision 2 breaks ties
   between equally good predecessors by `name_key`. Taken literally, that can make the predecessor
   chain circular when expiries are equal around a stored cycle: in `o ← x`, `x ← y`, `y ← x`, all
   without expiry, `y` is labelled from `x`; `y` then offers `x` the same expiry, and if `y` sorts
   before `o` by `name_key`, `x`'s predecessor would become `y`: the chain `x → y → x` never reaches
   `o`, and reading the note back would loop. So a
   tie replaces the predecessor only when the group is not already on the new predecessor's chain
   (`onChain` in `flatten.go`). A strictly later expiry can never come back around a chain (each
   label is at most its predecessor's), so only ties need the check. And the outer group itself
   sorts before every other predecessor: a group reached directly from O and, equally well, through
   another group keeps the short note `flattened from nested group G1` instead of naming a longer
   chain because the other group's name happened to sort first. The expiry is exact either way, as
   the design says; only the note's text depends on this.
2. **MariaDB's `00011` is fully re-runnable, no operator step.** Decision 5 had the README tell the
   operator to drop a leftover `memberships_nested` before a rerun. But a rerun after a completed
   swap would also fail on `CREATE TABLE memberships_flat`, because InnoDB foreign-key names are
   database-wide and `memberships_group_fk`/`memberships_user_fk` already belong to the swapped-in
   table. The file therefore starts with `DROP TABLE IF EXISTS memberships_flat`, `DROP TABLE IF
   EXISTS memberships_nested` (it exists only after a completed swap, when the copy is in place) and
   `ALTER TABLE memberships DROP FOREIGN KEY IF EXISTS memberships_group_fk, DROP FOREIGN KEY IF
   EXISTS memberships_user_fk` (no-ops on a first run), and creates the two indexes on the copy before
   the swap. A rerun from any point ends in the same table; the copy's `SELECT` names only columns both
   shapes have. The guard test checks a rerun after a failed copy and after a completed swap with
   version 11 unrecorded. The README says a leftover `memberships_nested` needs no action.
3. **Names.** The test hook for the unexported `migrate` is `db.MigrateWith` (`export_test.go`).
   `GroupsOfTx` reads `user_groups` joined to `memberships`, as in Decision 6.
4. **Grep of task 7.5** also finds `backend/migrations/README.md` (the Go-migration section names
   `memberships_nested` and flat-groups) and `mysql/00011_flat_memberships.sql` (`memberships_nested`),
   both documenting the migration itself.
