## 1. Migrations (design Decisions 2, 3, 4, 5)

- [x] 1.1 `backend/migrations/flatten.go` (package `migrations`): `Go(gdb *gorm.DB) []*goose.Migration` returning version 10 as `goose.NewGoMigration(10, &goose.GoFunc{RunTx: …}, nil)`; `RunTx` binds a GORM session to goose's `*sql.Tx` (`Session(&gorm.Session{NewDB: true, Context: ctx})`, `Statement.ConnPool = tx`) and calls `flatten(s, time.Now())`
- [x] 1.2 `flatten`: own row structs (`member_group_id` included; never `directory.Membership`), only `Raw`/`Exec`/`Find` with explicit columns; **skip expired rows only in the walk** (nesting rows and user rows of inner groups); per outer group a widest-path fixpoint (labels = best path expiry, NULL = never, predecessor ties by `name_key`; ends on stored cycles); note `flattened from nested group G1` / `flattened from nested groups G1 > … > Gk` read back along predecessors, cut rune-safe to 1024 characters; then look up u's own row in O **regardless of expiry**: none → insert (UUIDv7, UTC microseconds); unexpired and not earlier → untouched; expired or earlier → renew; finally delete every row with `member_group_id IS NOT NULL`
- [x] 1.3 Audit events in the same transaction (Decision 4): `membership.add` / `membership.update` (with `previous`) / `membership.remove`, actor_id NULL, actor_name `system`, target the outer group, related the member, detail in `membershipDetail`'s shape plus `reason`
- [x] 1.4 `backend/migrations/postgres/00011_flat_memberships.sql`: `ALTER TABLE memberships DROP COLUMN member_group_id`; `ALTER TABLE memberships ALTER COLUMN member_user_id SET NOT NULL`
- [x] 1.5 `backend/migrations/sqlite/00011_flat_memberships.sql`: `DROP TABLE IF EXISTS memberships_flat`, then rebuild as `memberships_flat` (no `member_group_id`, `member_user_id TEXT NOT NULL`, the two foreign keys with `ON DELETE CASCADE`, `UNIQUE (group_id, member_user_id)`), copy every row, drop, rename, `CREATE INDEX memberships_user`, `memberships_expiry`
- [x] 1.6 `backend/migrations/mysql/00011_flat_memberships.sql`: `DROP TABLE IF EXISTS memberships_flat`; create it with `CHAR(36)`, `VARCHAR(1024)` note, `DATETIME(6)`, named table-level foreign keys `memberships_group_fk`, `memberships_user_fk`, `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`; copy; `RENAME TABLE memberships TO memberships_nested, memberships_flat TO memberships`; `DROP TABLE memberships_nested`; the two indexes
- [x] 1.7 `internal/db/migrate.go`: `Migrate(ctx, gdb)` resolves `migrations.FS(dialect)` and `migrations.Go(gdb)` itself (`goose.WithGoMigrations`); unexported `migrate(ctx, gdb, fsys, goMigrations)` for the fixture tests via `export_test.go`; callers updated: `cmd/idp/main.go`, `dbtest.fresh`, the client-admission test at `migrate_test.go:79`; `dbtest.EachUpTo`'s provider registers `migrations.Go(gdb)` too
- [x] 1.8 Migration test on all three dialects (`dbtest.EachUpTo(t, 9, …)`, raw SQL inserts, expiries relative to now) with the cases of design Decision 8: two nestings into `staff-all`; `wiki-editors ← eng-admins` with alice until now+30d; a three-level chain with two expiries; two paths to one user (latest wins; equal → `name_key`-first in the note); a stored cycle; an own row earlier than the path (renewed, `previous` recorded) and one without expiry (untouched); **an own row expired yesterday with a path without expiry → one row, `expires_at` NULL, one `membership.update`, no insert**; an expired nesting row and an expired inner user row (contribute nothing); then `db.Migrate(ctx, gdb)` → exactly the expected rows, notes and events, no `member_group_id` column, inserting a NULL `member_user_id` fails
- [x] 1.9 Guard test: migrate to 9, insert one nesting row, apply the SQL files through a bare goose provider without the Go step → `00011` fails and the row remains, on all three dialects; on mysql, delete the row and run again → succeeds
- [x] 1.10 `backend/migrations/README.md`: when a Go migration is allowed (a data move that portable SQL cannot do: generated ids, per-dialect string functions, graph walks), where it lives (`flatten.go`, `Go(gdb)`), that it is frozen like an SQL file and uses its own row structs and only `Raw`/`Exec`/`Find`, that version numbers are shared with the SQL files (10 has no file), that MariaDB files with several DDL statements must be re-runnable (`DROP TABLE IF EXISTS` of the temporary table, atomic `RENAME TABLE` swap, named foreign keys), and what to do with a leftover `memberships_nested`

## 2. Directory (Decisions 1, 6)

- [x] 2.1 `internal/directory/model.go`: `Membership.MemberGroupID` and `MemberID()` removed, `MemberUserID` a `uuid.UUID` (`bootstrap.go` sets it from `u.ID`); `CycleError` removed; `ErrCycle` comment says folder moves; package comment drops "nested"
- [x] 2.2 `memberships.go`: `AddMember` refuses any non-user with `InvalidError{Field: "member_id", Reason: "must be a user"}` (lock first, as today); `checkCycle` and `member.col()` removed; `RemoveMember` on `member_user_id`; `GroupsOf`/`GroupsOfTx(tx, userID, now)` as one join query ordered by `name_key`; `Members` removed
- [x] 2.3 `browse.go`: `Memberships(group)` lists users only; `MembershipsOf(user)` user only
- [x] 2.4 `groups.go` `DeleteGroup`: count `group_id = ?` only; `purge.go`: the member is a user
- [x] 2.5 Store tests (`dbtest.Each`): group, folder and client as member → `InvalidError` on `member_id`; renewal into one row; `GroupsOf` direct, an expired row not counting; `TestMemberships` without nesting and cycle; the bootstrap test uses `Memberships`; `DeleteGroup`'s `memberships_removed`; the folder-move `ErrCycle` tests stay

## 3. Access control and OIDC (Decision 6)

- [x] 3.1 `internal/access/principals.go` `expand`: comment "its groups at now (direct memberships)"; behaviour unchanged
- [x] 3.2 `internal/oidc/gate.go` `Admitted`: comment without "transitively"; `claims.go` unchanged
- [x] 3.3 `internal/oidc/gate_test.go`: case "group, nested" and the `leads` fixture removed; a listed group admits its direct member and not a member of another group; `groups` claim cases unchanged

## 4. Admin API (Decisions 1, 6)

- [x] 4.1 `internal/web/admin_members.go` `memberships`: `h.target(…, directory.KindUser)` (a group → 404); response `{"direct": […]}` without `all`; `GroupsOf` call removed; comment updated
- [x] 4.2 `addMember`: unchanged order (members on the group, read on the member → 403); the directory's `InvalidError` answers 422 naming `member_id`; `admin.go` keeps `ErrCycle` → 409 for folder moves (comment says so)
- [x] 4.3 `internal/web/admin_test.go`: readable group as member → 422 `member_id`, nothing written; unreadable group → 403; memberships of alice without `all`; of a group → 404

## 5. Admin app (Decision 7)

- [x] 5.1 `frontend/projects/admin/src/app/memberships.ts`: "Also through nesting" and `nested` removed; component comment updated
- [x] 5.2 `rules.ts`: Memberships tab for `user` only; `rules.spec.ts`: a group has no Memberships tab
- [x] 5.3 `members.ts`: picker label "User", kinds `['user']`; `admin-api.ts`: `Memberships.all` removed
- [x] 5.4 `object-actions.ts`: group delete text "Its members and access entries go with it." 

## 6. Docs

- [x] 6.1 `deployment/README.md`: upgrade note for migrations 00010/00011: back up and **stop every replica** first (stated once, generally, for all migrations); groups no longer contain groups; users reached through a nested group become direct members (earliest expiry on the path, note `flattened from nested group …`), audited as `system`; **removing a user from a former inner group no longer removes them from the outer group** (review memberships noted `flattened from`); a group's member listing now shows those usernames to whoever may read the group; groups that stood for "everyone in a folder" are better replaced by the folder as principal
- [x] 6.2 `deployment/README.md` admin section and `docs/development.md`: no wording that offers groups as members (check, change if present)
- [x] 6.3 Archive commit, explicit step: after `/opsx:archive` merges the deltas, the same commit changes the directory spec's Purpose line ("group memberships (nested, optionally expiring)" → "group memberships of users, optionally expiring") and its message records it as the one edit a delta cannot express

## 7. Verification

- [x] 7.1 `development/dev check` passes
- [x] 7.2 `development/dev test` passes on sqlite, postgres and mysql, the migration tests of 1.8 and 1.9 included
- [x] 7.3 `development/dev ui-check` passes
- [x] 7.4 `npx openspec validate flat-groups --strict` passes
- [x] 7.5 A grep of `backend/`, `frontend/projects/` and `openspec/specs/` (after archive) for `nested`, `transitive`, `member_group`, `MemberGroup`, `CycleError` finds only the frozen `00002` migrations, `postgres/00011_flat_memberships.sql`, `flatten.go`, the migration tests of 1.8 and 1.9, and the folder-move cycle
- [x] 7.6 Dev stack by hand: a database at 9 with `wiki-editors ← eng-admins` upgrades; the admin app shows bob in `wiki-editors` with the flattening note, no "Also through nesting", no Memberships tab on a group, and refuses a group in the member picker
  - 2026-12-03, Playwright as e2e-admin on the dev stack (scenario `staff-all ← eng-admins, sales`): `staff/staff-all` Members lists bob, carol, dave, erin as users with notes "flattened from nested group eng-admins/sales", no group rows, no "nesting" text; group tabs are Attributes, Members, Access, Audit (no Memberships); picker search "sales"/"eng" shows "Nothing found" though groups `sales` and `eng-admins` exist (`/api/search` returns them), "al" offers users only; carol's Memberships shows `sales` and `staff-all` (flattening note) only; adding alice to `staff-all` POST 204 and removing her DELETE 204 restored the list. Screenshots in the session scratchpad `e2e/fg/` (03, 10-12, 13, 18, 21, 22)
