Paths are under `backend/` or `frontend/projects/` unless written out. Store tests run on SQLite,
PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`). Decisions refer to `design.md`.
Sections 1 and 2 run on today's schema and code; the baseline lands in section 3. Release: 0.3.0.

## 1. Safety net first, on today's schema (Decision 20)

- [x] 1.1 `internal/access/oracle_test.go`: the current decision logic copied verbatim as test helpers over an in-memory snapshot: `oldExpand`, `oldRoots`, `oldHolds`, `oldEffective`, `oldReach` + `oldInReach` (from `directory/search.go`, with the per-kind filters it needs), `oldMayWrite`, `oldCanMove`, `oldEntries`, `oldHolders`; `loadSnapshot(tx)` for today's tables (objects with kind, path, folder; entries with their target's path; memberships)
- [x] 1.2 `internal/access/equivalence_test.go`: the fixed prefix of hand-built cases (the root short-cut and nested recursive entries included) and the generated directory of Decision 20, built through the `Service` write functions (moves after the grants; one fixed seed plus seeds from `IDP_EQUIV_SEEDS`, the seed printed on failure); the fixed case of nested ranges and an id inside a range with different permissions; the invariants asserted (`inherit` only on folder targets; no client principal; paths consistent); `expand` = `oldExpand` for every user and `Roots` = `oldRoots`, oracle 1 on `oldExpand`'s P; every comparison of Decision 20.5, the listing alone and combined with `Kinds`, `Parent`, `Q`, `IDs`. Stage 1: green against today's production code on all three databases

## 2. Performance baseline, on today's schema (Decision 14)

- [x] 2.1 `internal/directory/perf_test.go` (`IDP_PERF=1`): the generator through the `Service` write functions (the five callers of Decision 14, the wide caller included) and every case of Decision 14 that today's code answers (`Find` with `kind`, `Search` ranked with `q=al`/`u05`/`smith`, `Children`, `relationPage`, `Can`, `Locate`, the writes, the large folder move); run on all three databases and write today's numbers here

  Today's numbers (2026-12-05, before section 3): the "old" column of the table under 4.3, the worst of the five callers per case. Then, unlike 4.3's run, no `ANALYZE` after the bulk load.

## 3. The baseline and the common table (Decisions 1–8)

- [x] 3.1 `migrations/{sqlite,postgres,mysql}/00001_baseline.sql` replacing every old file: the whole current schema plus `directory_objects` as the list record of Decision 1 (kind `SMALLINT`; `path` binary-ordered: `COLLATE "C"` on PostgreSQL, `VARCHAR(640)` on MariaDB; the generated `name_unique`: `GENERATED ALWAYS AS (…) STORED` on PostgreSQL and SQLite, `AS (…) PERSISTENT` on MariaDB); the kind tables reduced to their kind columns (`folders` and `user_groups` to `id`), each `id → directory_objects (id) ON DELETE CASCADE`; the foreign keys of Decision 5 (named `<table>_<column>_fk`); the indexes of Decision 4 (`UNIQUE (kind, name_unique)`, `UNIQUE (address_key)`, `UNIQUE (parent_id, kind, name_key)` included); `acl_entries` without `target_path`/`principal_kind`, `client_principals` without `principal_kind`; the root folder and the admin client as common and kind rows (no settings row). MariaDB file re-runnable: `CREATE TABLE IF NOT EXISTS`, every index inline or `CREATE INDEX IF NOT EXISTS`, `FOREIGN KEY IF NOT EXISTS`, `INSERT … WHERE NOT EXISTS`; the circular `parent_id` key inline on SQLite, by `ALTER TABLE` elsewhere
- [x] 3.2 Remove `migrations/flatten.go`, `codewindow.go`, `codewindow_test.go`, `export_test.go` where it only served them, and the old-migration tests in `internal/db/migrate_test.go`; `migrations.Go` returns none; `parity_test.go` unchanged; `directory.FillSearchKeys`, `fillKey`, their call in `cmd/idp/main.go` and their two tests removed (Decision 22 #9)
- [x] 3.3 One-off schema comparison: build a database with the old series and one with the baseline, per dialect, and compare tables, columns, types, nullability, keys and indexes; every difference is one this change lists; record the result here

  Result (2026-12-06; information_schema on PostgreSQL 17 and MariaDB, `pragma table_xinfo`/`index_list`/`foreign_key_list` on SQLite; old series at 00029 against the baseline): on every dialect the differences are exactly the listed ones: the new `directory_objects` with its columns, generated `name_unique` and indexes; the moved columns gone from `folders`, `users`, `user_groups`, `clients` with their indexes (`*_folder`, `clients.slug`, `folders (parent_id, name_key)`, `folders.path`, `users.email_key`/`username_key`, `user_groups.name_key`); `acl_entries.target_path`/`principal_kind` with `acl_entries_path`, `client_principals.principal_kind`; the foreign keys of Decision 5 (kind rows → common row, entries and principals → common row, `parent_id` → `folders`); `memberships_user` → `memberships_user_created`, new `memberships_group_created`, `client_principals_client_created`. Found and fixed on the way: `clients.send_groups` had lost its `DEFAULT true` (restored in all three baselines); SQLite's `event_counts.count`/`settings.passkey_sign_in` declared types restored. One remaining SQLite-only difference, deliberate: `grants.factors` and `sessions.factors` no longer carry `DEFAULT ''`, an artefact of SQLite's `ADD COLUMN … NOT NULL` that the `CHECK (factors <> '')` refused anyway; PostgreSQL and MariaDB never had it.
- [x] 3.4 `internal/db.Migrate`: before goose, applied versions ≥ 1 (`is_applied`) in `goose_db_version` without a `directory_objects` table → refuse with the message of Decision 8, database untouched; tests on all three databases: an old-series database (a stub `goose_db_version` at 29 and a `folders` table), one that applied only a version 1 without `directory_objects`, a newer new-series database (today's message), a fresh one
- [x] 3.5 `internal/directory/model.go`: unexported `objectRow`, `folderRow`, `userRow`, `groupRow`, `clientRow`; the exported `Folder`, `User`, `Group`, `Client` assembled by loaders (`folderRows(tx)` adding `kind = 0`, `loadUsers`, `loadGroups`, `loadClients` joining the common row with `kind` set) and given a trap `TableName()` that names no table; a source test listing the GORM model types. Every `Folder` call site routed through `folderRows(tx)` (third review, M-T2): `folders.go:87, 122, 129, 156, 166, 253, 264, 280`, `policy.go:366` (the sign-up folder must be a folder: `kind = 0`), `service.go:193, 228`, `access/holders.go:55, 62–67`, `access/principals.go:79`; the sibling clash checks (`folders.go:87, 122, 264`) compare folders only. `kind` constants ↔ numbers; `Object` from the common row; `Locate`, `kind` as one lookup, `Service.Kind` removed; `LockTree` on the root's common row; the empty-folder check as one `parent_id = ?` on the common table (index `directory_objects_parent_kind_name`)
- [x] 3.6 Write paths of Decision 7: `insertFolder`/`insertUser`/`insertGroup`/`insertClient` (common row first), updates writing the changed columns of each row and `updated_at` on the common row, `moveLeaf` (common row only, no model parameter) and `Move` without the per-kind switch, `moveFolder` (the folder, then one `UPDATE … REPLACE` for the subtree), `deleteObject` (lock the common row, count and record, delete; cascades); `unadmit` → `recordUnadmit` (events before the delete, no `DELETE`); `RemoveClientPrincipal`'s stray-row fallback removed; the `deleted` hook → `deleting` (count only); the `moved` hook removed; `DeleteClient` keeps the settings delete; `Bootstrap` through the insert helpers; `loadMember` as one common-row read; conflict pre-checks on the common table and `mapErr` for the new index names
- [x] 3.7 Callers of moved columns: `auth` (`signin.go` login lookup, `codes.go`, `flow.go`, `welcome.go`, `admin.go`, `model.go` statistics, `purge.go` state subquery) through the loaders and `directory.MarkEmailVerified`, `SetPasswordHash`, `SetCodeWindow`; `directory/avatar.go` state join on the common row; `directory/settings.go:49` (client by slug) and `directory/clients.go:560` (`clients.logo` join) on the common row; `oidc` (`gate.go`, `claims.go`) through the loaders, principal kind from the common row, launch URL from `address`; the seed (`plan.go`, `password.go`): lookups by `(parent_id, kind, name_key)` and `(kind, name_key)`, `SubFolders` removed, `MarkEmailVerified`; `web` reads of `directory.User` (`admin_objects.go`) through the loaders
- [x] 3.8 `internal/access` on the new columns: entries without `target_path`/`principal_kind` (`PrincipalKind` read-only, joined), `Grant`/`grantAsSystem`/`Revoke`/`put`/`Roots`/`EntriesOf`/`Entries` on `target_id` and the target's `path` (`Entries` by ancestor ids); `expand` from the common rows' paths; `Holders`: joined principal kind, a folder principal's users by `o.kind = 1` and the folder's path range on the common table (index `directory_objects_path`), the active filter in SQL; `AddClientPrincipal` reads the principal's kind from the common row; today's `holds`, `Reach`/`inReach` and `Find`'s per-kind filters ported to the new columns only, so that everything stays green until sections 4–6 replace them

  Done without the intermediate state: the access package went straight to the code of section 6 (the old `holds`, `Reach`, `inReach` were not ported to the new columns first). 3.11 and 6.4 therefore ran as one step: stage 2 against the new code, green on all three databases. `Holders` reads the applicable entries once, then three statements each filtered to active users (user principals; users below a folder principal by path range; current members of the group principals and of groups below a folder principal), the kind a row filter (`o.kind + 0 = 1`) so no planner walks the `(kind, …)` index.
- [x] 3.9 `internal/db/dbtest`: after each store test, the consistency check of Decision 3 (every common row has one kind row of its kind, every path is its parent's path plus its id), on each dialect
- [x] 3.10 Store tests ported to the new schema (`directory`, `access`, `oidc`, `auth`, `web`, the seed's); new ones on all three databases: uniqueness (two users with one username or email, two groups or clients with one name or slug, two sibling folders with one name refused; a folder and a user with one name side by side, two clients with one launch URL allowed); cascades on delete (entries as target and as principal, admissions, memberships) with the audit events and counts unchanged; a grant racing a delete (counted or refused, never cascaded uncounted); a non-empty folder refused by the code and, bypassing it, by the database; a folder move rewriting leaf paths; a GORM query through `directory.User` failing
- [x] 3.11 Equivalence stage 2 prepared: `loadSnapshot` rewritten for the new tables (its own diff, the decision logic untouched); 1.2 green against today's decision code ported to the schema (3.8 only), on all three databases

## 4. The query builder and the performance gate (Decisions 9, 10, 14)

- [x] 4.1 `internal/directory/search.go`: `ObjectQuery`, `UserState`, `Condition`, `Unrestricted()`; `Query(tx, q)` and `Service.Find(ctx, q) (Page, error)`: one statement on `directory_objects` with no join, excluding the admin client; `Q` and `q_rank` on the common keys; user state kind-guarded on the common columns; every fragment wrapped in `( )` by the builder, empty `Condition` SQL → `1 = 0`, nil `Allowed` → error; `Under` as a path range; the cursor read through the filtered query (`ErrUnknownCursor`) and the keyset chain; one count; `Find` refuses more than 500 `IDs`, `Items` chunks by 500 and merges in one common read per chunk; `Item` = common + kind row; `Item.Path` from the common row
- [x] 4.2 `internal/directory/search_test.go`: a `DryRun` test rendering a query with every filter and a multi-line `Condition`, asserting every fragment is bracketed; store tests on all three databases for every filter alone and mixed (`Kinds` × `Q` × `Parent`; `MemberOf` × `Parent`; `Member` with an expired membership; `PrincipalOf` × `Kinds` × `Q`; `IDs` × `Kinds`; each `UserState` on a multi-kind search; `UsersAwaiting`; `Under` at several depths, leaves included; `q` never matching a client's launch URL); paging across kinds without and with `Q` (each cursor position, an exactly full last page); unknown cursor (deleted object, object outside the filters, admin client); `Limit 0`; nil `Allowed` errors; `Condition{SQL: ""}` finds nothing
- [x] 4.3 The performance gate (2.1's harness) on the new code, all three databases, every case and budget of Decision 14 (the wide caller, the ranked page with `q=u05`/`smith`/`al` against today's `Search`, the writes, the large move), "no slower than the larger of 2 × today and the budget" against 2.1's numbers; write the numbers here. A case over budget stops the change until fixed or accepted by the owner

  Numbers (2026-12-06, median ms, the worst of the five callers per case, old = 2.1, over the budget in bold). The harness now runs `ANALYZE` after the bulk load on PostgreSQL and MariaDB (what autovacuum and InnoDB's persistent statistics do on a server after such a load; SQLite gathers none, the binary never runs it). Changes made to meet the budgets: `Holders` in three statements (see 3.8); the kinds rendered as a row filter (`o.kind + 0`) when `q` is set, for a restricted count, and for a restricted page whose count is at most 1,000 (`kindFilter` in `search.go`: without statistics SQLite took `kind = 1` for a few rows and walked every user for a narrow caller, 0.6 → 21 ms); the ranked page and its count in one pass (`COUNT(*) OVER ()` over the narrow columns, cursor and limit outside, the page's rows joined after the limit; a second count only for an empty page after a cursor). "ClientPrincipalRows … first page" is compared with today's unpaged list of 2,000.

| Case (worst caller) | SQLite old → new | PostgreSQL old → new | MariaDB old → new | Budget |
|---|---|---|---|---|
| Can read deep user | 0.1 → 0.3 (many) | 0.5 → 1.1 (many) | 0.5 → 0.6 (many) | 5 |
| CanRecursively read deep user | 0.1 → 0.3 (many) | 0.6 → 0.6 (many) | 0.5 → 0.5 (many) | 5 |
| Can read group | 0.1 → 0.3 (many) | 0.7 → 0.6 (wide) | 0.6 → 0.8 (many) | 5 |
| CanRecursively read group | 0.1 → 0.2 (many) | 0.8 → 0.5 (group) | 0.5 → 0.5 (many) | 5 |
| Can read deep folder | 0.1 → 0.3 (many) | 0.4 → 0.7 (many) | 0.4 → 0.6 (many) | 5 |
| CanRecursively read deep folder | 0.1 → 0.2 (many) | 0.3 → 0.5 (root) | 0.3 → 0.5 (many) | 5 |
| Locate deep user | 0.0 → 0.0 | 0.3 → 0.1 | 0.1 → 0.1 | 5 |
| Item (single load) deep user | 0.1 → 0.0 | 0.3 → 0.2 | 0.3 → 0.1 | 5 |
| Item (single load) client | 0.1 → 0.0 | 0.5 → 0.2 | 0.5 → 0.1 | 5 |
| Effective 50 objects + folders above | 0.2 → 0.8 (many) | 0.6 → 1.8 (many) | 1.2 → 1.4 (many) | 20 |
| Entries deep user | 0.1 → 0.2 | 0.5 → 0.7 | 0.5 → 0.4 | 20 |
| Entries deep folder | 0.1 → 0.2 | 0.4 → 0.8 | 0.3 → 0.3 | 20 |
| Holders read deep user | 31.3 → 11.9 | 24.8 → 12.5 | 21.3 → 9.6 | 20 |
| Holders write deep user (folder principal) | 29.8 → 12.0 | 22.9 → 5.5 | 19.9 → 9.8 | 20 |
| Grants + condition read | 0.3 → 0.2 (many) | 0.4 → 0.3 (root) | 0.3 → 0.3 (many) | 5 |
| Children big folder, first page | 5.2 → 3.8 (many) | 12.6 → 1.4 (root) | 11.1 → 2.0 (root) | 20 |
| Children big folder, count | 3.1 → 2.0 (many) | 4.7 → 1.1 (root) | 2.8 → 1.4 (root) | 50 |
| Children big folder, cursor | 4.6 → 1.9 (root) | 3.0 → 2.0 (root) | 10.1 → 2.3 (root) | 20 |
| Find kind=user, first page | 28.6 → 16.3 (many) | 20.9 → 11.9 (many) | **28.9 → 29.8 (many)** | 20 |
| Find kind=user, count | 13.0 → 10.0 (many) | 5.9 → 5.0 (root) | 17.4 → 16.6 (many) | 50 |
| Find kind=user, deep cursor | 28.9 → 14.0 (many) | 13.3 → 9.6 (many) | **33.2 → 20.5 (many)** | 20 |
| Search q=al across kinds, first page | 39.7 → 18.6 (root) | 28.0 → 11.8 (root) | 26.7 → 19.0 (root) | 20 |
| Search q=al across kinds, count | – → 9.6 (root) | – → 5.0 (wide) | – → 10.1 (root) | 50 |
| Search q=al across kinds, cursor | – → 18.6 (root) | – → 11.9 (root) | – → 19.1 (root) | 20 |
| Find kind=user q=al, first page | 34.5 → 19.0 (root) | 24.4 → 12.9 (root) | 22.8 → 18.4 (wide) | 20 |
| Find kind=user q=al, count | 16.1 → 10.3 (root) | 7.8 → 4.8 (wide) | 12.3 → 10.8 (wide) | 50 |
| Find kind=user q=al, cursor | 39.7 → 19.8 (root) | 17.8 → 9.3 (root) | 23.9 → 18.5 (root) | 20 |
| Search q=u05 across kinds, first page | 34.6 → 11.3 (root) | 21.3 → 9.2 (root) | 19.6 → 15.7 (wide) | 20 |
| Search q=u05 across kinds, count | – → 9.8 (root) | – → 4.5 (root) | – → 10.2 (root) | 50 |
| Search q=u05 across kinds, cursor | – → 11.4 (root) | – → 7.8 (root) | – → 11.2 (root) | 20 |
| Find kind=user q=u05, first page | 35.2 → 11.4 (wide) | 17.3 → 7.6 (root) | 17.3 → 13.6 (root) | 20 |
| Find kind=user q=u05, count | 16.4 → 9.8 (root) | 7.8 → 4.3 (root) | 7.1 → 12.0 (wide) | 50 |
| Find kind=user q=u05, cursor | 34.6 → 12.0 (wide) | 18.4 → 5.3 (root) | 18.0 → 17.0 (wide) | 20 |
| Search q=smith across kinds, first page | 35.7 → 12.9 (root) | 23.4 → 9.0 (root) | 21.9 → 13.4 (root) | 20 |
| Search q=smith across kinds, count | – → 9.7 (root) | – → 4.0 (root) | – → 11.0 (root) | 50 |
| Search q=smith across kinds, cursor | – → 14.5 (root) | – → 10.1 (root) | – → 11.7 (root) | 20 |
| Find kind=user q=smith, first page | 35.0 → 13.1 (root) | 21.2 → 10.7 (root) | 21.9 → 16.6 (wide) | 20 |
| Find kind=user q=smith, count | 16.9 → 10.5 (root) | 9.0 → 4.1 (root) | 8.2 → 12.4 (wide) | 50 |
| Find kind=user q=smith, cursor | 35.8 → 13.7 (root) | 24.7 → 5.8 (root) | 25.6 → 15.1 (root) | 20 |
| member_of big group, first page | – → 11.9 (wide) | – → 6.9 (wide) | – → 14.6 (root) | 20 |
| member_of big group, count | – → 5.4 (wide) | – → 2.2 (wide) | – → 5.6 (wide) | 50 |
| member_of big group, cursor | – → 11.5 (wide) | – → 7.0 (wide) | – → 12.7 (wide) | 20 |
| member member50, first page | – → 0.6 (root) | – → 1.6 (root) | – → 1.5 (root) | 20 |
| member member50, count | – → 0.2 (wide) | – → 0.5 (wide) | – → 0.4 (root) | 50 |
| member member50, cursor | – → 0.3 (root) | – → 1.4 (root) | – → 1.2 (root) | 20 |
| principal_of big client, first page | – → 10.3 (wide) | – → 7.2 (wide) | – → 9.3 (root) | 20 |
| principal_of big client, count | – → 4.9 (wide) | – → 2.1 (wide) | – → 2.9 (wide) | 50 |
| principal_of big client, cursor | – → 12.8 (wide) | – → 5.9 (wide) | – → 10.2 (root) | 20 |
| MemberPage big group, first page | 6.1 → 0.6 (root) | 3.6 → 0.7 (root) | 15.1 → 2.2 (wide) | 20 |
| MemberPage big group, count | 1.4 → 0.3 (wide) | 2.2 → 0.2 (root) | 7.1 → 1.8 (root) | 50 |
| MemberPage big group, cursor | 6.4 → 0.7 (wide) | 4.1 → 1.2 (root) | 14.3 → 2.5 (root) | 20 |
| MemberPage big group q=al, first page | 10.2 → 7.7 (wide) | 8.4 → 9.7 (wide) | 16.6 → 7.4 (wide) | 20 |
| MemberPage big group q=al, count | 5.1 → 6.0 (wide) | 4.0 → 6.3 (wide) | 7.8 → 5.3 (wide) | 50 |
| MemberPage big group q=al, cursor | 9.6 → 8.5 (wide) | 9.3 → 9.4 (wide) | 16.8 → 7.3 (wide) | 20 |
| MembershipPage member50, first page | 0.3 → 0.2 (root) | 1.2 → 0.5 (root) | 1.0 → 0.6 (wide) | 20 |
| MembershipPage member50, count | 0.1 → 0.0 (root) | 0.5 → 0.1 (wide) | 0.5 → 0.2 (wide) | 50 |
| MembershipPage member50, cursor | 0.2 → 0.1 (wide) | 1.8 → 0.5 (root) | 1.1 → 0.5 (wide) | 20 |
| MembershipPage member50 q=al, first page | 0.3 → 0.4 (root) | 2.0 → 1.4 (wide) | 1.2 → 1.2 (wide) | 20 |
| MembershipPage member50 q=al, count | 0.2 → 0.2 (root) | 0.6 → 0.6 (wide) | 0.8 → 0.4 (wide) | 50 |
| ClientPrincipalRows big client, first page | 81.5 → 1.1 (root) | 358.1 → 3.2 (root) | 356.0 → 3.2 (root) | 20 |
| ClientPrincipalRows big client, count | – → 0.9 (root) | – → 1.6 (root) | – → 2.7 (root) | 50 |
| ClientPrincipalRows big client, cursor | – → 1.2 (wide) | – → 2.6 (root) | – → 3.4 (root) | 20 |
| ClientPrincipalRows big client q=al, first page | – → 6.8 (wide) | – → 6.9 (wide) | – → 4.9 (wide) | 20 |
| ClientPrincipalRows big client q=al, count | – → 5.4 (root) | – → 3.0 (wide) | – → 3.4 (root) | 50 |
| ClientPrincipalRows big client q=al, cursor | – → 7.4 (wide) | – → 5.0 (wide) | – → 5.2 (wide) | 20 |
| create user | 0.2 → 0.3 | 0.8 → 1.2 | 0.7 → 0.8 | 20 |
| rename user (50 memberships, 5 entries, 3 adm.) | 0.2 → 0.3 | 0.6 → 0.9 | 0.6 → 0.9 | 20 |
| move user (50 memberships, 5 entries, 3 adm.) | 1.3 → 0.2 | 1.4 → 0.7 | 1.2 → 0.8 | 20 |
| delete user (50 memberships, 5 entries, 3 adm.) | 0.8 → 2.8 | 2.0 → 2.5 | 1.9 → 2.5 | 20 |
| move folder (5,000 users, 20 folders) | 5.7 → 30.4 | 28.0 → 122.9 | 24.6 → 92.9 | 1000 |

  Over the budget: MariaDB, the `many` caller (hundreds of entries), `Find kind=user` first page 29.8 ms (today 28.9) and deep cursor 20.5 ms (today 33.2), within "2 × today" but above 20 ms: **accepted by the owner (2026-12-06)**. Every other case is within its budget on all three databases. The folder move is slower than today (it rewrites every path below on the common table) and far inside its budget.

## 5. Directory callers (Decisions 15, 17, 22)

- [x] 5.1 `internal/directory/memberships.go`: `CurrentMembership(alias, now)`; `GroupsOfTx` uses it; `notExpired` removed
- [x] 5.2 Mapping listings: `MembershipRows(ctx, MappingQuery)` (by group or by user; `Expiring`; `Q` on the related object's common row joined as `o`, with the `read` condition; newest first by `created_at, id`; cursor = membership id) and `ClientPrincipalRows(ctx, …)` (`principal_kind` from the common row; `Kinds` over it; `Q` likewise; newest first; cursor = `principal_id`); `MemberPage`, `MembershipPage`, `relationPage`, `MemberQuery` removed
- [x] 5.3 Remove `FindQuery`, `Reach`, `inReach`, `kindSpec`/`specs`, `rankOf`, `keysOf`, `Service.Search`, `Children`, `items`, `folderPaths`, `ClientPrincipals`; `directory.PathNames(tx, paths)` (folder names for folder lines, one read); callers in `scripts/seed/plan.go`, `scripts/seed/seed_test.go`, `internal/oidc/gate_test.go`, `internal/directory/*_test.go` ported
- [x] 5.4 Store tests for the mapping listings on all three databases: order newest first, cursor, `expiring`, `kind`, `q` matching readable related objects only, unreadable rows present without `q`

## 6. Access: one condition (Decisions 11–13)

- [x] 6.1 `internal/access/condition.go`: `Grants` (the caller's entries with their targets' kind and path, one statement; uncached principal set and in-transaction read for the granting rule); `Condition(p, recursive)`: recursive targets → path ranges, non-recursive → ids, for `read` the folders above every target, the root short-cut (`Unrestricted()`), redundant ranges and ids dropped per rendered (p, recursive), the condition scoped to a `parent`/`under` folder (ranges and ids outside it dropped; "every object" when a range contains it), no entry → `1 = 0`; the invariant in the comment; `Service.Allowed(ctx, userID, p, recursive)`
- [x] 6.2 `check.go`: `Can` (`o.id = X AND <cond>`), `Effective` (path → id via `PathIDs`; one statement per chunk of at most 500 ids, smaller when the conditions are long, so that a statement stays below 30,000 parameters; one `CASE` column per permission), `holds` removed, `Entries` by `target_id` and ancestor ids; `admin.go`: `CanRecursively`, `CanMove` on it, `Reach` removed; `grant.go`: `mayWrite` and the principal's `read` on the in-transaction `Grants`; `holders.go`: `CurrentMembership`
- [x] 6.3 `internal/access/exists_test.go`: oracle 2, the `EXISTS` predicate of Decision 20.4 (test code only)
- [x] 6.4 Equivalence stage 2: 1.2 green on all three databases against the new code, every comparison three-way (condition = `EXISTS` = old code), every `Parent`/`Under` listing with the scoped condition on and off; the old functions gone from production code (kept in `oracle_test.go`); `reach_test.go` and `store_test.go` ported, assertions unchanged

## 7. Admin API (Decisions 16, 17, 22)

- [x] 7.1 `internal/web/admin_objects.go`: `objectQuery` parsing repeatable `kind` and `id` (≤ 100), `q` ≤ 100, `under`/`parent`/`member_of`/`member`/`principal_of` (once each, else 400 naming the parameter), `permission`, `inactive`/`awaiting` → `UserState`, `after`, `limit` 0–200 default 50; named objects missing/unreadable/wrong kind → 403; `search` always `{items, next, total}`; `children` and its route removed
- [x] 7.2 `internal/web/admin.go`: one renderer `rowsOf` for listed objects and references (list record, permissions, folder line through `PathNames`, avatar digests and factors per page; unreadable references by id, kind and name only), replacing `listOf`, `refsOf`, `withAncestors`, `itemPaths`; `objectsOf`'s kind switch kept for single objects (`GET /api/objects/{id}`)
- [x] 7.3 `admin_members.go`: members and memberships answer mapping rows with `q` (readable only) and `expiring`; `admin_creds.go`/`admin.go`: `GET /api/clients/{id}/principals` (read on the client; `kind`, `q`, `after`, `limit`); `objectOf` no longer embeds `principals`
- [x] 7.4 A test in `internal/web` that fails when the package's sources reference `directory.Unrestricted` or build a `directory.Condition{` by hand
- [x] 7.5 `internal/web/admin_test.go`: `/children` assertions moved to `search?parent=` (Children paged across kinds, Default page, Inactive children listed, Folder above only the way down, Child moved between pages); `/children` answers 404; every scenario of the admin-api delta (Search incl. Objects by id, Listed attributes only, Awaiting without inactive, Inactive members only on request, Unreadable folder as filter with carol/`finance`; Memberships over the API; Principals listed, readable or not; Principals filtered by text; Unreadable member; Unreadable principal in a search; Members of an unreadable group); the old `q=ali&limit=5` → 400 case removed

## 8. Admin app (Decisions 18, 22)

- [x] 8.1 `admin/src/app/admin-api.ts`: `SearchQuery` (`kinds`, `ids`, `parent`, `member_of`, `member`, `principal_of`), `search()` always a `Page` of one list-row type (`DirObject` kept for `object()`, `patch`, `create`, `move`), `children()` removed, mapping-row types, `clientPrincipals()`, `resolve(ids)`, `ClientObj.principals` removed; every consumer of search items checked for a field outside the list record; `kind` → `kinds` in `picker.ts`, `overview.ts`, `object-list.ts`, `relations.ts` (still one request per kind in the picker)
- [x] 8.2 `folder-attrs.ts` (`inactive: true`) and `tree-store.ts` (`kinds: ['folder']`, following `next`) on `search({ parent })`; the `children` mocks in `picker.spec.ts`, `folder-field.spec.ts`, `create-page.spec.ts`, `tree-store.spec.ts`, `folder-attrs.spec.ts` replaced
- [x] 8.3 `relations.ts`: pages of mapping rows resolved with one `resolve` per page; unreadable entries as references offering Remove only; `loadCurrentGroups` from `group_id`; `relations.spec.ts` (Unreadable member, the existing scenarios)
- [x] 8.4 `client-editor.ts`: "Who may sign in" as a `Paging` list over `clientPrincipals` resolved per page, kind and text filters, the pager last in its toolbar, unreadable principals as removable references, empty state from `total`; the add picker excludes principals already listed via `search?principal_of=`; `client-editor.spec.ts` (Principals filtered, Unreadable principal shown and removed, Nobody admitted, Many principals)
- [x] 8.5 `search.ts`, `live-search.ts`: `inactive: true` and a `limit`; their specs

## 9. Docs

- [x] 9.1 `backend/migrations/README.md`: the baseline instead of the `00001` no-op paragraph; Go migrations: rules kept, list empty; "the series restarted at 0.3.0; old-series databases are refused"; `directory_objects` is the marker the check relies on; generated columns per dialect in the conventions table; the example table shows the binary-ordered `path`
- [x] 9.2 `docs/development.md`: `development/dev reset` once per `DEV_DB` after pulling this change, then the seed; the note on migration `00028` ending sessions removed; any other mention of old migration numbers (`grep -rn "000[0-9][0-9]" docs deployment`) updated
- [x] 9.3 `CHANGELOG.md` 0.3.0 (Upgrade notes first: **a fresh database is required**, 0.2.x databases are refused at start, no upgrade path, recreate it empty, **no downgrade** to 0.2.x; then the API changes of 9.6) and `docs/admin/operations.md` (a row for the baseline in the upgrade-notes table; how to recreate per database)
- [x] 9.4 `docs/users/admin-app.md`: members, memberships and Who may sign in list newest first; entries you cannot read are shown without a name
- [x] 9.5 `docs/users/applications.md` "Who may sign in": paged and filterable; principals you cannot read are shown by kind and can be removed
- [x] 9.6 `docs/admin/operations.md` upgrade notes and `CHANGELOG.md`: `GET /api/folders/{id}/children` removed (use `GET /api/search?parent={id}&inactive=1`); a client no longer carries `principals` (use `GET /api/clients/{id}/principals`); members and memberships return rows without names (resolve with `GET /api/search?id=…`), newest first; `/api/search` always pages, `kind` and `id` repeatable, items carry the list attributes only (full attributes from `GET /api/objects/{id}`)

## 10. Checks

- [x] 10.1 `development/dev test` (store tests on SQLite, PostgreSQL, MariaDB, the equivalence test and the consistency check included), and again with `IDP_PERF=1` (absolute budgets) at the end of implementation
- [x] 10.2 `development/dev check` (migration parity included)
- [x] 10.3 `development/dev ui-check`
- [ ] 10.4 By hand on the dev stack after `development/dev reset` and the seed: an old 0.2.1 database refused with the message; folder page and tree, Move dialog (a folder with users below it), a group's members and a user's memberships, a client's Who may sign in (as an administrator and as a delegate who cannot read one principal), deleting a user who is a principal and holds entries (the audit shows the client events and the counts), top-bar search and its results page, an object page of each kind

  Partly seen (2026-12-06): the dev stack's 0.2.1 SQLite database was refused at start with the message of Decision 8 ("database was created by PicoIDP 0.2.x or earlier (schema version 29) …"); then `development/dev reset` and `development/dev seed` ran clean. The rest is for the owner, by hand in the browser.
- [x] 10.5 `npx openspec validate object-query --strict`

## 11. Tidy after review (findings/simplification.html; design.md Decision 24)

- [x] 11.1 B1 dead and test-only exports: `LoadUsers`, `LoadClient`, `FoldersWhere`, `take`, `kind`, `FolderLine` (inlined into `SignupClients`), `Service.Group`, `Service.GroupsOf` (tests on `GroupsOfTx`), `Service.FolderNames`, `oidc.Service.Issuer`, `kek.Keyring.KID`, `web.contains` (→ `slices.Contains`), `web.usable` (→ `access.Can`) removed; `KindNumber` → unexported `kindNumbers`; `KindName` is the one function; `access.implying` moved to `permission_test.go`
- [x] 11.2 B2 deletes: `lockAs(tx, id, kind)` (row lock plus kind check) replaces `lockUser`, `lockClient` and the open-coded checks (`lockClientRow` = `lockAs` + `loadClient`); `Service.remove` is the shared tail of `DeleteFolder`, `DeleteUser`, `DeleteGroup`, `DeleteClient` (unadmit records but for a client, count, delete, record); `DeleteGroup` uses the locked row (`DeleteUser` still reads its kind row: the audit detail names the given and family name)
- [x] 11.3 B3 mapping listings: one generic keyset pager `newestFirst` for `MembershipRows` and `ClientPrincipalRows`; `MappingQuery.related` adds the kinds too; `kindNumbers` shared with `ObjectQuery`; `Page` = `Rows[Item]`; the statements unchanged
- [x] 11.4 B4 `Effective` selects the set as one integer (`CASE … THEN <bit>` summed, scanned into `Set`); `uuidOf`, `truthy` removed
- [x] 11.5 B5 one row builder per kind (`folderObject`, `userObject`, `groupObject`, `clientObject`, `clientKind`) and one validated constructor per kind (`newFolder`, `newUser`, `newGroup`, `newClient`) used by the `Create…` functions, `Bootstrap` and `Bulk`; `Bulk.Client` now keeps a client's four lifetimes and refuses an unknown built-in logo; the `insert…` helpers become one `insert(tx, common, kind)`
- [x] 11.6 B7 the join structs embed the kind rows (`userJoin{Obj, K}`, `clientJoin{Obj, K}`, `signInJoin{J}`); the selected columns unchanged
- [x] 11.7 B8 `entryObjects` (locate target and principal, the shape rules) shared by `Grant` and `grantAsSystem`; `Grant` checks `mayWrite` first (403 before 422 as before) and hands the entry it read to `put`; the permission refused through `Parse`
- [x] 11.8 B9 `moveLeaf` and `moveFolder` are one `Move`: the folder-only checks in `fitsIn`, the path rewrite as one range `UPDATE … REPLACE` for every kind
- [x] 11.9 B10 `taken(tx, field, kind, parent, key, id)` replaces `siblingClash`, `groupConflict`, `slugConflict` and `userConflict`'s username half
- [x] 11.10 X1 `directory.ActiveUser(alias, now)`, the SQL of `User.Active`, used by `UsersActive`, `Holders` (keeping its `o.kind + 0` row filter) and auth's session purge (as `NOT …`); the stored kind numbers exported as `KindFolderN`, `KindUserN`, `KindGroupN`, `KindClientN` (with `KindClient` beside the other names in `model.go`) and used for every `kind = <literal>` in `directory`, `access`, `auth`, `oidc`
- [x] 11.11 Small items: `membershipDetail` names the member with `principalRef` (the `member` struct gone); `Item` carries typed `User`/`Client` instead of `Row any`; `FolderByPath` calls `SubFolder`; `directory.FolderIDs(path)` for "the folders above" (`PathNames`, `expand`, `StandsFor`, `entriesOn`); `Holders` builds its ranges per alias instead of rewriting `o.` to `g.`; `Roots` runs on `Grants` (one join less per session load)
- [x] 11.12 O1 and the follow-ups `oidc-common-rows` and `path-names`: `oidc.admission` is the shared prologue of `Admitted` and `Applications`; `directory.NamedPath(names, path)` names a path for the groups claim and for sign-up's `folderPath` (on `PathNames`)
- [x] 11.13 W1 the admin API's query readers in one place (`single`, `flagParam`, `kindsParam`, `textParam`, `pageParams(min)`, `writePage`); `adminFail` maps `ErrUnknownCursor` to 400 naming `after`; `objectQuery` and `mappingQuery` on them
- [x] 11.14 F1 the memberships picker asks the server (`picker.ts` `listedIn` accepts `member`; `relations.ts` passes `{ member: user }`) instead of a client-side list of the user's groups, so a group just left is offered again (`loadCurrentGroups` and `currentGroups` gone); `relations.spec.ts`; admin-ui scenario "A group just left is offered again"
- [x] 11.15 F2 the picker's "already listed" exclusion is exact at any size: a page of 100 candidates first, then which of them are listed (`id` filter, ≤ 100); with a list to exclude, the picker follows `next` while too few unlisted candidates remain, at most 5 pages (the review's two requests alone still said "Nothing found" when the first 100 matches were all listed, e.g. a 150-member group); `picker.spec.ts`; admin-ui scenario "Members on any page not offered"
- [x] 11.17 I2 (`findings/persona-security.html`): a members or memberships row carries the membership's note only when the caller can read the row's other side (`directory.Readable`, one statement per page; `web.relations`); a client's principal rows carry no note; `admin_test.go` (erin's row without the note); admin-api delta "Memberships over the API" and scenario "Unreadable member"
- [x] 11.16 `development/dev test` (three databases, the equivalence test included), `check`, `ui-check`; the performance gate rerun for the cases whose statements changed (Effective, Holders, the writes, the mapping listings), numbers below

  Run 2026-12-06 after section 11, as 4.3 ran it (on the host against the test databases; median ms, worst of the five callers, 4.3's number first). Effective 50 objects: SQLite 0.8 → 0.9, PostgreSQL 1.8 → 1.6, MariaDB 1.4 → 1.4. Holders read deep user: 11.9 → 12.3, 12.5 → 11.3, 9.6 → 12.3; Holders write: 12.0 → 12.5, 5.5 → 8.3, 9.8 → 11.3. create user: 0.3 → 0.3, 1.2 → 0.9, 0.8 → 1.0. rename user: 0.3 → 0.3, 0.9 → 1.0, 0.9 → 0.9. move user: 0.2 → 0.3, 0.7 → 1.0, 0.8 → 0.9. delete user: 2.8 → 2.3, 2.5 → 2.5, 2.5 → 2.2. move folder: 30.4 → 29.7, 122.9 → 117.2, 92.9 → 93.5. MemberPage big group first page: 0.6 → 0.5, 0.7 → 0.6, 2.2 → 2.5; with q=al: 7.7 → 7.2, 9.7 → 8.0, 7.4 → 7.1. ClientPrincipalRows big client first page: 1.1 → 1.1, 3.2 → 2.3, 3.2 → 3.7; with q=al: 6.8 → 6.4, 6.9 → 6.7, 4.9 → 4.8. Find kind=user (UsersActive now a parameter) first page: 16.3 → 15.2, 11.9 → 9.8, 29.8 → 29.1 (MariaDB, the `many` caller: the case the owner accepted, not slower); deep cursor 14.0 → 14.0, 9.6 → 9.5, 20.5 → 18.1. Every other case within its budget. Within run-to-run noise throughout (Holders on MariaDB moved most, still inside 20 ms). The same harness inside the tools container puts SQLite's file on a bind mount that syncs every commit, so its SQLite writes read 4–11 ms there (and the generator takes 4.5 minutes instead of 14 s); that is the mount, not the code: on the host the same tree gives the numbers above. 11.17 adds one statement per page to the members and memberships listings over HTTP (`Readable`, an `IN` on ≤ 200 ids by primary key), outside the harness, which measures the directory calls.

## Follow-ups (separate changes, after this one; design.md Decision 22)

- ~~`oidc-common-rows`~~: done here (11.12, Decision 24)
- ~~`path-names`~~: done here (11.12, Decision 24)
- `audit-one-lookup`: `visibleEvents` and `audit` on one `rowsOf`
- `kind-scoped-checks`: `?user=` effective view and the sign-up folder check as one kind-scoped check
- `fk-tree-lock-scope`: which deletes still need the tree lock once keys refuse concurrent inserts (the deletes share one tail since 11.2: one place to change)
- `picker-one-search`: one cross-kind picker request, if the crowding of M4 can be solved (the exclusion fix F2 is done here, 11.15)
- `session-batching`: `adminSession`'s roots in one read, `profileOf`'s "has any root" as one existence query, `holdsAclAnywhere` as one search
- `purge-batch` (optional): `PurgeExpired` in one join
