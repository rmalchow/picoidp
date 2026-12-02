## 1. Schema

- [ ] 1.1 `backend/migrations/postgres/00004_access_control.sql`: table `acl_entries` with the unique key `(target_id, principal_id, permission)` and the indexes `acl_entries_path`, `acl_entries_principal` (design.md Decision 1)
- [ ] 1.2 `mysql/00004_access_control.sql` (`CHAR(36)`, `VARCHAR(640)` path, `VARCHAR(16)` kind and permission, `DATETIME(6)`, table options) and `sqlite/00004_access_control.sql` (`TEXT`, `INTEGER`, `DATETIME`)

## 2. Directory support

- [ ] 2.1 `internal/directory`: export `LockTree`; add `Object`, `Locate(tx, id)` (folder path, or folder path + id for users and groups via one join; name; `ErrNotFound`) and `LeafPath(folderPath, id)`
- [ ] 2.2 `Service.Record` gains `related *uuid.UUID`; update the three callers in `internal/auth` to pass `nil`
- [ ] 2.3 `Service.ACL` hook struct (`Moved`, `Deleted`, `Bootstrapped`); call `Moved` from `moveFolder` (old path, new prefix) and `moveLeaf` (old and new leaf path); call `Deleted` from `DeleteFolder`, `DeleteUser`, `DeleteGroup` and add `acl_entries_removed` to their audit detail; `DeleteUser` and `DeleteGroup` take the tree lock first; call `Bootstrapped` in `Bootstrap` after the membership. Nil hooks are skipped

## 3. Access service

- [ ] 3.1 `internal/access/permission.go`: the eight permissions, the `implies` table, `closure`/`implying` derived at init, `Set` bit mask with `Has` and `List`, `Parse` refusing unknown names with `*directory.InvalidError{Field: "permission"}`
- [ ] 3.2 `access.go`: `Entry` (table `acl_entries`), `Applied`, `ErrForbidden`, `Service` with `now`, `New(gdb, dir)` installing the three hooks; `prefixes(path)` returning the ancestor paths
- [ ] 3.3 `principals.go`: principal set (user id, `GroupsOf` at now, folder ids from the paths of the user's folder and each group's folder) cached per user for 5 seconds, expired entries swept when the map exceeds 1,000
- [ ] 3.4 `check.go`: `Can` (Locate, prefixes, one query; no ancestor clause for the root), `Effective(paths)` (one query per 500 paths, closure assigned in Go), `Entries(targetID)` ordered root-down with `Inherited`; `CanUpdateUser` (self with only `DisplayName`, `GivenName`, `FamilyName` set: true without a query; otherwise `Can(write)`; `System` never self) (design.md Decision 4)
- [ ] 3.5 `grant.go`: `Grant` and `Revoke` under `LockTree` with the grant rule (`acl` + the permission on the target, `read` on the principal; revoke: `acl` + the entry's permission; held recursively, i.e. `inherit = true AND target_path IN (ancestors + path)`, for a recursive grant, a recursive revoke and any `inherit` flip), the actor's principals computed fresh inside the transaction (no cache), missing target or principal answered `ErrForbidden` like an unusable one, `System` refused, `inherit` only on folders, insert-or-update by read-then-write, `acl.grant` / `acl.revoke` events with the principal as `related_id`; hook bodies: `Moved` (`LIKE` old prefix, rewrite in Go, update by id), `Deleted` (by target or principal, return count), `Bootstrapped` (ensure recursive `admin` on the root for the group, event as `System`)

## 4. Wiring

- [ ] 4.1 `cmd/idp/main.go`: build `access.New(gdb, dir)` after `directory.New` and before `dir.Bootstrap`

## 5. Basic tests

- [ ] 5.1 `permission_test.go`: `closure(delete)` = delete, write, read; `implying(credentials)` = credentials, admin; `admin` closure is all eight; `prefixes` of a user path and of the root
- [ ] 5.2 `store_test.go` through `dbtest.Each`, with the hooks installed: the check (inherited recursive entry yes, non-recursive entry not below its folder, folder principal through the user's folder, nothing without an entry); `Effective` for a folder's users; `Entries` lists an inherited entry; self rule (alice may change her own display name without an entry, not her own email, not bob's display name); grant rule (`acl` alone cannot grant `admin`, non-recursive `acl` + `admin` on `apps` cannot grant recursive `admin` on `apps`, unreadable principal refused, revoke of a stronger entry refused) and an `acl.grant` event; recursive entry on a user refused; the same triple granted again keeps one entry with the new `inherit`; `Can` for an unknown user is false without error; a folder move keeps an inherited grant working; deleting a group removes its entries; bootstrap creates the root `admin` entry and the bootstrap user can `Can(credentials)` on any user

## 6. Verification

- [ ] 6.1 `development/dev reset` if the local database predates this change (design.md, Migration Plan); `development/dev check`, `development/dev test` and `npx openspec validate access-control --strict` pass
