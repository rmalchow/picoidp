## Why

Every later change of the idp-core proposal (`docs/proposals/idp-core/`) refers to things that do not exist
yet: `login` signs in a *user*, `access-control` grants permissions to *users, groups and folders* on
*folders*, `oidc` puts *groups* into tokens and keeps *clients* in folders, `admin-api` lists and edits all
of them. This change creates that data: the **directory**, a tree of folders holding users and groups,
with group membership, plus the audit trail every write leaves behind.

After `foundation` the binary migrates an empty schema and answers `/livez` and `/readyz`. After this
change it has its first real tables, a Go service that keeps the directory's rules (a folder is deleted
only when empty, a group can never end up containing itself, a moved folder takes its whole subtree
along), and on first start against an empty database it creates the first administrator account.

What it deliberately does **not** do is decide *who may* do any of this. The directory service is the
trusted inside: it enforces the shape of the data, not permissions. `access-control` (the next change in
the series) wraps it with ACL checks, and only `admin-api` exposes it over HTTP. Until then the only
caller is the bootstrap at start and the tests.

## What Changes

- **Migration `00002_directory`** in all three dialects (`backend/migrations/{sqlite,postgres,mysql}/`),
  creating five tables and one row:
  - `folders`: the tree. Each folder stores its *materialized path*, the ids of all its ancestors and
    itself joined by `/`, e.g. `/<root-id>/<staff-id>/<engineering-id>/`; that is what lets
    `access-control` later answer "is alice under `/staff`?" with an index lookup instead of walking the
    tree. The migration inserts the **root folder** with a fixed, well-known id.
  - `users`: username and email (both unique, case-insensitive), display / given / family name,
    `enabled`, optional `expires_at`. No password column yet; `login` adds it.
  - `user_groups`: a name unique across the whole directory, and a description. (Not `groups`: that word
    is reserved in MySQL 8, see design.md.)
  - `memberships`: a user or a group as member of a group, with an optional expiry date and a comment.
  - `audit_events`: who did what to which object, when, with a JSON detail that never carries secrets.
- **Package `internal/directory`**: the domain service over those tables.
  - Create, read, update and delete for folders, users and groups; delete of a folder only when it is
    empty; the root folder can be neither deleted nor moved nor renamed.
  - **Move** re-parents a folder, user or group; moving a folder rewrites the stored path of every folder
    below it in the same transaction, and refuses a move into its own subtree or beyond the maximum
    depth (16 levels).
  - **Membership**: add (or renew), remove, list; *transitive expansion* ("which groups is alice in,
    directly or through nested groups?") with a cycle guard; a membership that would make a group
    contain itself is refused.
  - **Expiry**: an expired membership counts as absent at once; a background job deletes expired rows
    once a day and audits each removal.
  - **Audit**: every write records an `audit_events` row in the same database transaction as the write
    itself, so there is no write without its audit record and no audit record for a write that rolled
    back.
- **Bootstrap**: when the `users` table is empty at start and `IDP_BOOTSTRAP_ADMIN_USERNAME` and
  `IDP_BOOTSTRAP_ADMIN_EMAIL` are set, the binary creates that user and a group `admins` in the root
  folder, with the user as its member. The ACL entry that makes `admins` actually *admin* on `/` arrives
  with `access-control`; the one-time set-password link arrives with `login`.
- `cmd/idp` wires both in: bootstrap after migrations and before the listener opens; the purge job runs
  until shutdown.

## Capabilities

### New Capabilities

- `directory`: the folder tree, users, groups and memberships and the rules they obey (uniqueness, paths,
  move, delete, cycle refusal, expiry), the bootstrap of the first administrator, and the audit record of
  every directory write.

### Modified Capabilities

None. `platform`'s *Configuration from the environment* already covers the two new `IDP_BOOTSTRAP_ADMIN_*`
settings (validated at start, unknown names warned about); what they *do* is a directory requirement.

## Impact

- New code: `backend/internal/directory/` (model, service, bootstrap, purge job, tests),
  `backend/migrations/*/00002_directory.sql`; small additions to `internal/config` (two settings),
  `internal/db` (`TranslateError`, so a unique or foreign-key violation arrives as the same GORM error on
  all three dialects), `cmd/idp/main.go` (wiring) and `development/docker-compose.yml` (a bootstrap admin
  for the dev stack).
- No new dependencies: GORM, `google/uuid` and `db.Key` from `foundation` cover everything.
- No HTTP surface: nothing in this change is reachable from outside the process. The admin API exposes it
  later (`admin-api`), behind the ACL checks of `access-control`.
- Changes after this one rely on its shapes: `access-control` adds `acl_entries` keyed by the same
  object ids and paths, and extends *move* to rewrite ACL target paths; `login` adds the password column
  to `users`; `oidc` adds clients as a third kind of object in folders.
