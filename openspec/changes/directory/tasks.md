## 1. Schema

- [ ] 1.1 `backend/migrations/postgres/00002_directory.sql`: tables `folders`, `users`, `user_groups`, `memberships`, `audit_events` (with nullable `related_id` and its index) with keys, foreign keys, the membership `CHECK` and indexes as in design.md Decision 1; insert the root folder (`00000000-0000-0000-0000-000000000001`, name `/`, path `/<id>/`)
- [ ] 1.2 `mysql/00002_directory.sql`: same schema with `CHAR(36)`, `DATETIME(6)`, the `VARCHAR` lengths of Decision 1 and the `utf8mb4_nopad_bin` table options; `sqlite/00002_directory.sql` with `TEXT`/`DATETIME`/`INTEGER`; root timestamp literal per dialect
- [ ] 1.3 `internal/db.Open`: set `TranslateError: true` in the GORM config; store test through `dbtest.Each` inserting a duplicate `username_key` directly through GORM asserts `errors.Is(err, gorm.ErrDuplicatedKey)`

## 2. Model and validation

- [ ] 2.1 `internal/directory/model.go`: `Folder`, `User`, `Group` (table `user_groups`), `Membership`, `AuditEvent` structs with GORM tags; `Actor{ID, Name, system}` and `System` (the only actor with the unexported flag), `RootID`, `MaxDepth = 16`; errors `ErrNotFound`, `ErrConflict`, `ErrNotEmpty`, `ErrCycle`, `ErrTooDeep`, `ErrRoot`, `ErrNoActor`, `*InvalidError{Field}`; `User.Active(now)` with a unit test (enabled/expired)
- [ ] 2.2 `validate.go`: the rules of Decision 4 (names, no Cc/Cf characters, no `/` in folder names, username without `@`/white space, username and email unchanged by NFKC, bare email via `net/mail`, lengths including the `db.Key` length), exported `ValidateUsername` and `ValidateEmail`
- [ ] 2.3 Unit tests for validation: one accepted and one refused value per rule

## 3. Service

- [ ] 3.1 `service.go`: `Service{db, now}`, `New(db)`, the transaction helper, the tree lock (`SELECT … FOR UPDATE` on the root row as first statement), the actor check (`ErrNoActor` unless `System` or non-zero id and name), the audit helper writing `audit_events` from explicit fields (target, `related_id`), mapping of `gorm.ErrDuplicatedKey` / `gorm.ErrForeignKeyViolated` to `ErrConflict` (backstop: no field named) / `ErrNotFound` / `ErrNotEmpty`; `Kind(id)`
- [ ] 3.2 `folders.go`: `CreateFolder` (tree lock, path from parent, depth, sibling name), `UpdateFolder` (rename, sibling name), `DeleteFolder` (tree lock, empty check), `Folder`, `Children`; root refused for rename/move/delete
- [ ] 3.3 `users.go`: `CreateUser` (display name defaults to username), `UpdateUser` with a pointer patch and `changes` in the audit detail, `DeleteUser` (audit counts removed memberships), `User`, `UserByLogin`
- [ ] 3.4 `groups.go`: `CreateGroup`, `UpdateGroup`, `DeleteGroup` (audit counts removed memberships), `Group`
- [ ] 3.5 `Move(id, folderID)`: take the tree lock unconditionally as the first statement, then `Kind` and all other reads; a move to the current folder is a no-op (no write, no event); users and groups change `folder_id`; folders refuse own subtree, depth and sibling name (excluding the moved folder), and rewrite the subtree's paths (`LIKE` old prefix, prefix replaced in Go, update by id)
- [ ] 3.6 `memberships.go`: `AddMember` (tree lock unconditionally as the first statement, then `Kind`; insert or renew; for a group member, the cycle check including expired rows; events target the group with the member as `related_id`), `RemoveMember`, `GroupsOf(memberID, now)` and `Members(groupID, transitive, now)` breadth-first with a visited set, ignoring expired rows
- [ ] 3.7 `purge.go`: `PurgeExpired(ctx, now)` (delete by id with the expiry condition, audit `membership.expire` only when `RowsAffected == 1`), `RunPurge(ctx, interval)` running once at start and then on the interval until ctx is done; a failed run is logged at error level (no row values) and the schedule continues
- [ ] 3.8 Store tests through `dbtest.Each`: root folder readable; root delete/move/rename refused; create in folders with sibling conflict and depth limit; group name conflict across folders; username conflict (case-insensitive) recorded no audit event; update writes a `user.update` event with old and new value; move of a folder subtree with every path checked against a walk of `parent_id`, and a move into own subtree refused; non-empty folder delete refused; user delete removes memberships; `UserByLogin` by email (case-insensitive); nested expansion; membership renewal (one row, new expiry); cycle refused; write with `Actor{}` refused; expired membership absent before purge, then purged with one event

## 4. Bootstrap and wiring

- [ ] 4.1 `internal/config`: `IDP_BOOTSTRAP_ADMIN_USERNAME`, `IDP_BOOTSTRAP_ADMIN_EMAIL` (both or none, values checked with `directory.ValidateUsername` / `ValidateEmail`); config tests for "only one set" and an invalid username
- [ ] 4.2 `bootstrap.go`: `Service.Bootstrap(ctx, username, email)` in one transaction under the tree lock: skip when any user exists (info log if settings given), warn when none and unset, otherwise create user, `admins` group (reused only if in the root folder; elsewhere → error) and membership, audit `directory.bootstrap` as `System` (target the user, `related_id` the group); return the group id
- [ ] 4.3 Store test: bootstrap on an empty database creates user, group and membership; a second call creates nothing; an `admins` group outside the root makes it fail
- [ ] 4.4 `cmd/idp/main.go`: build the service, run `Bootstrap` after migrations and before listening (failure → exit 1), start `RunPurge(ctx, 24*time.Hour)` in a goroutine and wait for it to return before the database is closed
- [ ] 4.5 `development/docker-compose.yml`: pass `IDP_BOOTSTRAP_ADMIN_USERNAME: admin` and `IDP_BOOTSTRAP_ADMIN_EMAIL: admin@${BASE_DOMAIN}` to the `idp` service

## 5. Verification

- [ ] 5.1 `development/dev check`, `development/dev test` and `npx openspec validate directory --strict` pass
