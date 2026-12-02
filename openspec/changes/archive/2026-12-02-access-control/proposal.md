## Why

After `directory` and `login` the idp has folders, users, groups and memberships, and users can sign in,
but nothing decides **who may do what, where**. The directory service (`backend/internal/directory`)
deliberately trusts its caller; its package comment says "permission checks are access-control's". The
bootstrap administrator created on first start is a member of a group `admins` that, so far, grants
nothing. The next changes need an answer: `oidc` keeps clients as directory objects in folders, so "who may
edit the wiki client" is a folder question, and `admin-api` must refuse every request the caller has no
right to and tell the admin app which buttons to show.

This change adds that answer: **delegated administration** through ACL entries. An *ACL entry* (ACL =
access control list) is one row that reads "principal P holds permission X on target T", where the
*principal* is whoever receives the right (a user, a group, or a whole folder of people) and the *target*
is the directory object it applies to (a folder, user or group; later also a client). An entry on a folder
can be *recursive*: it then also covers everything below that folder. Example: "the group `wiki-admins`
holds `admin` on the folder `/apps/wiki`, recursively" lets the wiki team run their corner of the
directory without being administrators of anything else.

## What Changes

- **Migration `00004_access_control`** in all three dialects (`backend/migrations/{sqlite,postgres,mysql}/`)
  creating one table, `acl_entries`: target id and target *path* (the target's position in the tree as
  stored by `directory`, e.g. `/<root-id>/<apps-id>/<wiki-id>/`), an `inherit` flag (recursive or not),
  principal id and kind, permission.
- **Package `internal/access`**, the access-control service:
  - **Eight permissions** (`read`, `write`, `members`, `create`, `delete`, `credentials`, `acl`, `admin`)
    and the *implications* between them declared in one Go table: holding `delete` also holds `write`
    and `read`; `admin` holds everything.
  - **Principal expansion**: when deciding what alice may do, alice counts as herself, every group she is
    in (transitively), and every folder on the path of herself and of those groups. That set is cached in
    memory for 5 seconds per user.
  - **The check** `Can(user, permission, target)`: one indexed query, with the target's ancestor paths
    computed in Go (no `LIKE`, no SQL string functions, so it is the same SQL on all three databases).
  - **The self rule** `CanUpdateUser(actor, user, patch)`: a signed-in user may always change their own
    display name, given name and family name (and avatar, once the later `profile` change adds it) without
    any ACL entry, like their own credentials; username, email and everything else need `write` on the user,
    their own included. This supersedes the shaping proposal's "no implicit self-edit" (owner decision
    2026-12-02; design.md Decision 4 records the rejected rule). The "My profile" app and "My applications"
    are not part of this change: they come with `profile` and `oidc`.
  - **Effective permissions** for a batch of objects (what the admin app needs for a listing), and the
    **applicable entries** of an object ("who holds what here, via which entry").
  - **Grant and revoke** with the *grant rule*: granting `X` on `T` needs `acl` *and* `X` on `T`, plus
    `read` on the principal; so somebody holding only `acl` cannot hand out `admin`. Creating, removing or
    changing a *recursive* entry needs those rights held recursively too, so rights on one folder object
    cannot be widened into rights on everything below it. Both are audited in the same transaction as the
    write.
- **`internal/directory` keeps entries in step** through hooks that `access.New` installs (the same pattern
  `auth.New` uses for `EndSessions`):
  - **Move** rewrites the target path of every entry targeting the moved object or its subtree, in the move's
    transaction.
  - **Delete** of a folder, user or group removes the entries naming it as target or principal; user and
    group deletes now take the tree lock too, so a concurrent grant cannot slip an entry in.
  - **Bootstrap** grants `admin`, recursively on the root folder, to the `admins` group, inside the bootstrap
    transaction. From this change on, the bootstrap administrator really is one.
  - `directory.Record` gains a `related` argument, so ACL events can name the principal the way membership
    events name the member.
- `cmd/idp` builds the access service before the bootstrap runs. Nothing calls `Can` over HTTP yet; that is
  `admin-api`.

## Capabilities

### New Capabilities

- `access-control`: ACL entries, the permissions and their implications, principal expansion, the
  permission check, the self rule for profile fields, effective permissions, applicable entries, the grant
  rule and the audit of ACL writes.

### Modified Capabilities

- `directory`: *Move* (entries follow the moved object), *Delete* (entries naming a deleted object go
  with it) and *Bootstrap administrator* (the `admin` grant on the root). The split in
  `docs/proposals/idp-core/changes.html` names move and bootstrap; *Delete* is added because leaving entries
  for objects that no longer exist would show ghosts in the "who holds what" listing and is the same kind of
  bookkeeping as move.

## Impact

- New code: `backend/internal/access/` (permissions, principals and cache, check, grants, hooks, tests),
  `backend/migrations/*/00004_access_control.sql`.
- Small changes in `backend/internal/directory/` (three hook fields, `LockTree` and `Locate` exported, tree
  lock in user/group delete, `Record` with `related`), `backend/internal/auth/` (the three `Record` calls),
  `backend/cmd/idp/main.go` (wiring).
- No new dependency, no setting, no endpoint. The cache lifetime is a constant.
- Existing development databases: their `admins` group predates the grant. The project is unreleased;
  `development/dev reset` and a restart give the bootstrap admin its grant (design.md, Migration Plan).
- Later changes rely on this one: `oidc` adds clients as a fourth target kind (one more case in `Locate`),
  `admin-api` enforces every request with `Can` (user updates with `CanUpdateUser`), decorates listings
  with `Effective` and exposes the `acl` endpoints on top of `Grant`, `Revoke` and `Entries`.
