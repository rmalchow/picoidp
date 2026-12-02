## Context

`foundation` left a binary that opens one of three databases (SQLite, PostgreSQL, MariaDB), applies the
embedded goose migrations (numbered SQL files, one directory per dialect, same names in each) and answers
`/livez` and `/readyz`. Its only migration, `00001_init.sql`, is a no-op. It also fixed the conventions
every table follows (`backend/migrations/README.md`): UUID primary keys generated in Go, UTC microsecond
timestamps set by Go, a separate `*_key` column for case-insensitive uniqueness filled by `db.Key`
(Unicode NFC plus case folding), MariaDB tables in `utf8mb4_nopad_bin`, portable SQL only, and the test
harness `dbtest.Each` that runs every store test once per dialect.

This change is the first one with data. The shaping proposal (`docs/proposals/idp-core/`, § 3) describes
the directory as a tree of **folders**; every **user**, **group** and (later, with `oidc`) **client**
sits in exactly one folder. Throughout this document the word **object** means any of those: a thing
with an id that lives in a folder (a folder is itself an object, living in its parent). Objects matter
because the next change, `access-control`, attaches permissions to them: an *ACL entry* ("principal P
holds permission X on target T") names a target object and a principal object (a user, group or
folder).

What `access-control` needs from this change shapes most decisions below, so here is its central query,
from proposal § 4, in short. To decide "may carol reset alice's password?", it takes alice's position in
the tree, cuts it into its prefixes (`/root/`, `/root/staff/`, `/root/staff/engineering/`, and alice's own
path) and asks the database whether any ACL entry for carol targets one of those prefixes. That only works
if every folder *knows its own position as a string*. That string is the **materialized path**.

## Goals / Non-Goals

**Goals:**

- The five tables in all three dialects, with constraints that hold the data's invariants even if Go code
  is wrong (foreign keys, unique keys, a check on memberships).
- One Go service, `internal/directory`, through which every directory write goes, so that the rules (folder
  delete only when empty, no membership cycles, path rewrite on move) and the audit record live in one
  place.
- Transitive group expansion that `oidc` (the `groups` claim, the client gate) and `access-control` (the
  principal set) can call.
- First start against an empty database yields a usable first administrator account, without a manual SQL
  step.

**Non-Goals:**

- **Permission checks.** The directory service trusts its caller. `access-control` decides who may call
  what; until `admin-api` exists, no request from outside the process reaches this code.
- **Any HTTP endpoint.** Listing, search and the audit view are `admin-api`.
- **Passwords and sign-in.** `login` adds the password hash column to `users`, the set-password link for
  the bootstrap admin, and the meaning of "this user may sign in".
- **Clients.** `oidc` adds them as a third kind of object in folders (and its own `MODIFIED directory`
  delta).
- **URL settings.** The owner's decision to rename `IDP_PUBLIC_URL` to `IDP_BASE_URL` and add an optional
  `IDP_ADMIN_URL` is carried by `admin-api`; nothing here builds a URL.
- **ACL entries**, including the bootstrap grant of `admin` on `/` to `admins`, and rewriting ACL target
  paths on move: `access-control`.

## Decisions

### 1. Five tables, one row

The migration is `00002_directory.sql` in each of `backend/migrations/{sqlite,postgres,mysql}/`. The
PostgreSQL version, in full, as the reference the other two are adapted from. The adaptation is the type
mapping of the conventions table in `backend/migrations/README.md`: `UUID` becomes `CHAR(36)` on MariaDB
and `TEXT` on SQLite, `TIMESTAMPTZ` becomes `DATETIME(6)` / `DATETIME`, `BOOLEAN` becomes `INTEGER` on
SQLite, and `TEXT` stays `TEXT` on SQLite but becomes `VARCHAR(n)` on MariaDB, with the lengths listed
below the block (MariaDB cannot index a column without a length, and `utf8mb4` tables need the table
options from the README):

```sql
-- +goose Up
CREATE TABLE folders (
  id          UUID PRIMARY KEY,
  parent_id   UUID REFERENCES folders (id),          -- NULL for the root only
  path        TEXT         NOT NULL UNIQUE,          -- "/<root-id>/…/<own-id>/", see Decision 2
  name        TEXT         NOT NULL,
  name_key    TEXT         NOT NULL,                 -- db.Key(name)
  created_at  TIMESTAMPTZ NOT NULL,
  updated_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (parent_id, name_key)                       -- sibling folders have distinct names
);

CREATE TABLE users (
  id            UUID PRIMARY KEY,
  folder_id     UUID NOT NULL REFERENCES folders (id),
  username      TEXT        NOT NULL,
  username_key  TEXT        NOT NULL UNIQUE,
  email         TEXT         NOT NULL,
  email_key     TEXT         NOT NULL UNIQUE,
  display_name  TEXT         NOT NULL,
  given_name    TEXT         NOT NULL,               -- '' when unknown
  family_name   TEXT         NOT NULL,
  enabled       BOOLEAN NOT NULL,
  expires_at    TIMESTAMPTZ,                         -- NULL: never
  created_at    TIMESTAMPTZ NOT NULL,
  updated_at    TIMESTAMPTZ NOT NULL
);
CREATE INDEX users_folder ON users (folder_id);

CREATE TABLE user_groups (
  id           UUID PRIMARY KEY,
  folder_id    UUID NOT NULL REFERENCES folders (id),
  name         TEXT         NOT NULL,
  name_key     TEXT         NOT NULL UNIQUE,         -- unique across the whole directory
  description  TEXT          NOT NULL,
  created_at   TIMESTAMPTZ NOT NULL,
  updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX user_groups_folder ON user_groups (folder_id);

CREATE TABLE memberships (
  id               UUID PRIMARY KEY,
  group_id         UUID NOT NULL REFERENCES user_groups (id) ON DELETE CASCADE,
  member_user_id   UUID REFERENCES users (id) ON DELETE CASCADE,
  member_group_id  UUID REFERENCES user_groups (id) ON DELETE CASCADE,
  expires_at       TIMESTAMPTZ,                      -- NULL: never
  note             TEXT          NOT NULL,           -- '' when none
  created_at       TIMESTAMPTZ NOT NULL,
  updated_at       TIMESTAMPTZ NOT NULL,
  CHECK ((member_user_id IS NULL AND member_group_id IS NOT NULL)
      OR (member_user_id IS NOT NULL AND member_group_id IS NULL)),
  UNIQUE (group_id, member_user_id),
  UNIQUE (group_id, member_group_id)
);
CREATE INDEX memberships_user  ON memberships (member_user_id);
CREATE INDEX memberships_group ON memberships (member_group_id);
CREATE INDEX memberships_expiry ON memberships (expires_at);

CREATE TABLE audit_events (
  id           UUID PRIMARY KEY,                     -- UUIDv7: time-ordered, so also the sort key
  occurred_at  TIMESTAMPTZ NOT NULL,
  actor_id     UUID,                                 -- NULL: the system itself; no FK, see Decision 8
  actor_name   TEXT         NOT NULL,
  action       TEXT        NOT NULL,                 -- e.g. "user.create"
  target_id    UUID NOT NULL,                        -- no FK either
  target_kind  TEXT        NOT NULL,                 -- folder | user | group
  related_id   UUID,                                 -- the other side, see Decision 8; no FK
  detail       TEXT NOT NULL                         -- JSON, never secrets
);
CREATE INDEX audit_events_target  ON audit_events (target_id, occurred_at);
CREATE INDEX audit_events_related ON audit_events (related_id, occurred_at);
CREATE INDEX audit_events_time   ON audit_events (occurred_at);

INSERT INTO folders (id, parent_id, path, name, name_key, created_at, updated_at)
VALUES ('00000000-0000-0000-0000-000000000001', NULL,
        '/00000000-0000-0000-0000-000000000001/', '/', '/',
        '2026-01-01 00:00:00+00', '2026-01-01 00:00:00+00');
```

Notes on the choices visible here:

- **`user_groups`, not `groups`.** `GROUPS` became a reserved word in MySQL 8.0.2 (window frames:
  `ROWS | RANGE | GROUPS`). MariaDB, PostgreSQL and SQLite accept it today, so the foundation's identifier
  rule ("no word reserved in any of the three") is technically met. But foundation's design says MySQL 8
  "will very likely work"; a table named `groups` would make that untrue in every hand-written statement.
  The Go type is still `directory.Group`; only the table carries the prefix.
- **`note`, not `comment`** on memberships, and **`occurred_at`, not `at`**, on audit events: both
  `COMMENT` and `AT` are keywords in MariaDB (non-reserved, so they would work, but the rule is cheaper to
  keep than to argue).
- **The root's timestamp is a literal.** The conventions forbid SQL date functions (`now()` differs per
  dialect and per session time zone), so the root carries a fixed creation time, written per dialect in
  the form that dialect's driver reads back into a `time.Time`: `'2026-01-01 00:00:00+00'` on
  PostgreSQL, `'2026-01-01 00:00:00'` on MariaDB, and on SQLite the text form the `glebarez/sqlite`
  driver itself writes (`'2026-01-01 00:00:00+00:00'`). Reading the root folder through GORM is part of
  the basic store test, so a literal the driver cannot parse fails on that dialect.
- **Lengths live in Go, and in MariaDB's column types.** PostgreSQL and SQLite store `TEXT` (the
  foundation convention); MariaDB needs a length on every indexed text column. The MariaDB lengths are
  exactly the Go limits of Decision 4, so Go refuses a too-long value before any dialect could:

  | Column | MariaDB type |
  |---|---|
  | `folders.path` | `VARCHAR(600)` (Decision 2) |
  | `folders.name`, `name_key`; `user_groups.name`, `name_key`; `users.display_name`, `given_name`, `family_name`; `audit_events.actor_name` | `VARCHAR(128)` |
  | `users.username`, `username_key`; `audit_events.action` | `VARCHAR(64)` |
  | `users.email`, `email_key` | `VARCHAR(254)` |
  | `user_groups.description`, `memberships.note` | `VARCHAR(1024)` |
  | `audit_events.target_kind` | `VARCHAR(16)` |
  | `audit_events.detail` | `TEXT` (not indexed) |

  Lengths are in characters. MariaDB's index limit (3072 bytes, at 4 bytes per `utf8mb4` character) is
  met by every index, the widest being `folders.path` at 2400 bytes. A `*_key` column gets the same
  length as its source: case folding can lengthen a string (`ß` → `ss`), so Go checks the length of the
  key too and reports it against the source field.
- **`given_name` / `family_name` / `note` are `NOT NULL` with `''` for "none".** A nullable string means
  two spellings of "nothing" (`NULL` and `''`); one is enough. `expires_at` stays nullable because a
  zero time is not "never".

*Rejected:*

- *One `objects` table* holding id, kind, folder and path for every object, with per-kind tables for the
  attributes. It would give `access-control` one place to resolve any id, but every create, move and
  delete would touch two tables, and the only reader that needs "what kind is this id?" (the admin API's
  `/api/objects/{id}`) can ask three primary-key lookups instead (Decision 3).
- *Storing a path on users and groups too.* Their path is their folder's path plus their own id, which Go
  computes after reading the folder. Storing it would mean that moving a folder with 500 users below it
  rewrites 500 user rows, for nothing a join cannot give.

### 2. The materialized path

Each folder stores the ids of all its ancestors and itself, joined and enclosed by `/`. The tree from the
shaping proposal, with short names standing in for UUIDs (real ids are 36 characters):

| Folder | `parent_id` | `path` |
|---|---|---|
| `/` (root) | NULL | `/R/` |
| staff | R | `/R/S/` |
| engineering | S | `/R/S/E/` |
| sales | S | `/R/S/L/` |
| apps | R | `/R/A/` |

A user `alice` in engineering has no stored path; when `access-control` needs it, it is
`/R/S/E/` + alice's id + `/`. Both slashes matter: with the trailing `/`, the prefix `/R/S/` of staff can
never accidentally match a sibling whose id merely *starts* with staff's id.

The path is derived data: `parent_id` is the truth, the path a cache of the walk to the root, kept in
step by the service on every folder create and move (Decision 5). The parent link stays because it is
what the foreign key protects, and what "list the children of this folder" queries by.

**Maximum depth: 16 folders including the root.** One level costs 37 characters (an id plus `/`), so 16
levels fit in 1 + 16 × 37 = 593 characters, under the column's 600. The limit exists because the column
needs a length (MariaDB index) and because `access-control`'s check sends one query parameter per
ancestor; no real directory nests 16 deep. A create or move that would exceed it is refused with
`ErrTooDeep`.

**The root has a fixed id**, `00000000-0000-0000-0000-000000000001`, created by the migration, exported as
`directory.RootID`. A fixed id lets the bootstrap, tests and `access-control`'s bootstrap grant name the
root without a lookup, and it is the same on every installation, which makes support conversations and
fixtures simpler. Its name is `/`. It cannot be renamed, moved or deleted (`ErrRoot`).

*Rejected:*

- *Adjacency list only, with a recursive query* (`WITH RECURSIVE`, which all three dialects actually
  support). It would remove the path rewrite on move, but every permission check would then run a
  recursive query to find a target's ancestors, on every request. The path gives the ancestors from the
  row itself, and moves are rare.
- *Paths of names* (`/staff/engineering/`). Readable, but a rename would rewrite the subtree's paths and
  every ACL entry below, and names would need escaping. Ids never change.

### 3. Objects, ids and kinds

All objects get UUIDv7 ids from Go (`uuid.NewV7`), so ids are unique across the three tables even though
no constraint says so. `Service.Kind(ctx, id)` answers "folder", "user", "group" or `ErrNotFound` with up
to three primary-key lookups. The service needs it itself (`Move` and `AddMember` take a bare id and must
know which table it is in), and the admin API's `/api/objects/{id}` will use it later.

**Inside `Move` and `AddMember`, `Kind` runs after the tree lock, never before it.** Both methods take the
tree lock (Decision 5) unconditionally as the first statement of their transaction, whatever the kind of
the id turns out to be, and only then call `Kind` and read anything else. The reason is MariaDB's snapshot
rule, explained in Decision 5: a plain `SELECT` before the lock would fix the transaction's snapshot at a
moment *before* the lock was granted, and every later read in that transaction (the subtree scan of a
folder move, the graph walk of the cycle check) would see the tree as it was before the previous lock
holder committed. A worked example on MariaDB, had `Kind` run first:

1. Admin A starts `Move(engineering, apps)`; `Kind(engineering)` reads `folders` → snapshot fixed now.
2. Admin B, holding the lock, creates `qa` under engineering and commits.
3. A gets the lock, reads the subtree with `path LIKE '/R/S/E/%'` from its old snapshot, does not see
   `qa`, and rewrites only engineering. `qa` keeps `/R/S/E/Q/`: the exact stale path the lock exists to
   prevent.

The cost of locking unconditionally is that moving a *user*, and adding a *user* member, also wait for
the tree lock in these two methods. Both are rare admin actions, and the lock is held for milliseconds.

*Rejected:* running `Kind` in its own short transaction before the locked one (an object's kind never
changes, so the answer cannot go stale). It would work, and would spare user moves the lock, but it puts
two transactions in one operation and a rule ("this read must not be in that transaction") that the next
person to touch the method has to know. "Lock first, always" has no exceptions to remember.

The Go model is one struct per table (`Folder`, `User`, `Group`, `Membership`, `AuditEvent`) with GORM
tags naming the table and columns; no GORM associations, no `gorm.Model` (it adds `deleted_at`, i.e. soft
delete, which Decision 6 rejects). Timestamps are filled by the service with
`now().UTC().Truncate(time.Microsecond)`, the convention from `foundation`.

### 4. Validation: what a name, username and email may be

All validation happens in Go, in the service, before any SQL; the database constraints are the backstop,
not the user-facing check. Every validation error is an `*InvalidError` naming the field, so the admin API
can later map it to a form field.

| Field | Rule |
|---|---|
| Folder name, group name | 1–128 characters, no control or format characters (below), no leading or trailing white space; a folder name also contains no `/`. Stored as given; uniqueness on `db.Key(name)`. |
| Username | 1–64 characters, no white space, no control or format characters, **no `@`**, unchanged by NFKC (below). Uniqueness on `db.Key`. |
| Email | Required. At most 254 characters; `net/mail.ParseAddress` must accept it and return exactly the input (so `Alice <a@x.org>` and other display forms are refused: the field holds an address, nothing else); unchanged by NFKC. Uniqueness on `db.Key`. |
| Display name | 1–128 characters, no control or format characters. When a user is created without one, it defaults to the username. |
| Given / family name | 0–128 characters, no control or format characters. |
| Group description, membership note | 0–1024 characters (new lines allowed in descriptions and notes). |
| `expires_at` (user, membership) | Any time, or none. A time in the past is allowed: it is how an admin expires something *now*. |

Why **no `@` in usernames**: the login form takes "username or email" in one field (proposal § 5). If
`bob@example.org` could be a username, it could also be another user's email, and the form could not
tell which account is meant. With `@` excluded, the presence of `@` decides it.

Why **email is required**: password reset sends a link by email (`login`), and the `email` claim is part of
the `oidc` scope set. A user without an address could not recover their password without an operator. An
installation that has a technical user without a mailbox can give it a role address.

Why **no `/` in folder names**: the admin app will show a folder's position as its names joined by `/`
(`/staff/engineering`). A folder named `staff/engineering` would print the same as two nested ones.
Group names never appear in such a path, so they keep `/` (`wiki/editors` is a legitimate group name).

**Control or format characters** means the Unicode categories Cc (control: tab, new line, `NUL`, …) and
Cf (format: invisible characters such as the zero-width space U+200B and the bidirectional override
U+202E), tested with `unicode.Is(unicode.Cc, r) || unicode.Is(unicode.Cf, r)`. Go's `unicode.IsControl`
covers only Cc, which would let `admin` followed by an invisible U+200B through as a second, different
`admin` (`db.Key` does not remove it), and let U+202E make a name display reversed in the admin app and
the audit view. Descriptions and notes allow new lines and tabs (Cc) but not Cf.

**Unchanged by NFKC** means `norm.NFKC.String(v) == v` (`golang.org/x/text`, already a dependency of
`db.Key`). NFKC is the "compatibility" normal form: it maps lookalike forms to their plain letter, e.g.
fullwidth `ａｄｍｉｎ` → `admin`, the ligature `ﬁ` → `fi`, superscript `²` → `2`. `db.Key` uses NFC, which
keeps those distinct, so without this rule `ａｄｍｉｎ` would be a valid second account that looks like
`admin`, and relying parties that key on `preferred_username` would see two lookalikes. Refusing such
input in the two identifying fields is enough; ordinary umlauts (`jürgen`) are unchanged by NFKC.

*Rejected:* switching `db.Key` to NFKC for `username_key` and `email_key`. `db.Key` is foundation's one
key function for every `*_key` column; giving two columns a different one splits the convention, and it
would still *store* the lookalike username as given. Refusing the input is simpler and visible.

*Rejected:* a username character whitelist (`[a-z0-9._-]`). Internal directories have umlauts in user
names (`jürgen`), and `db.Key` already folds them for uniqueness. The rules above exclude only what breaks
something.

### 5. One transaction per operation, and the tree lock

Every service method that writes runs in one database transaction (`db.Transaction`) holding the write,
its audit record (Decision 8), and any rewrite it implies. Two kinds of write need more than that, because
they read the tree's shape and then change it based on what they read:

1. **Folder create, move and delete.** A new folder's path is computed from its parent's path. If a
   concurrent move rewrites that parent's path between the read and the insert, the new folder gets a
   stale path, and `access-control` would then check it against the wrong ancestors.
2. **Adding a group as a member of a group.** The cycle check (Decision 7) reads the membership graph.
   Two concurrent adds, "G into H" and "H into G", can each pass their check against a graph that does not
   yet contain the other, and together create a cycle.

Both take the **tree lock** as the *first* statement of their transaction:
`SELECT id FROM folders WHERE id = :root FOR UPDATE` (GORM: `clause.Locking{Strength: "UPDATE"}`), a row
lock on the root folder. Every such transaction waits for the previous one to commit.

Concretely, the methods that take it are `CreateFolder`, `DeleteFolder`, `Bootstrap`, and `Move` and
`AddMember` **for every kind of id**: those two learn the kind only by reading, and that read must come
after the lock (Decision 3).

A walkthrough of case 1 without the lock, with PostgreSQL's default isolation (READ COMMITTED: each
statement sees what was committed when it started):

1. Admin A creates folder `qa` under `engineering`. A's transaction reads engineering's path, `/R/S/E/`.
2. Admin B moves `engineering` from `staff` to `apps`. B's transaction rewrites engineering and everything
   whose path starts with `/R/S/E/`; `qa` is not committed yet, so B does not see it. B commits.
3. A inserts `qa` with path `/R/S/E/Q/` and commits. engineering is now at `/R/A/E/`; `qa` claims to be
   under staff. A permission granted on `/apps` does not reach it, one granted on `/staff` does.

With the lock, B's transaction starts by waiting for A's to commit (or A waits for B's), and the later one
reads the current paths.

**Why the lock is the first statement**: on MariaDB (default REPEATABLE READ) a transaction's snapshot is
taken at its first ordinary read. Taking the lock first means that snapshot is taken after the previous
holder committed. On SQLite the statement is a no-op (the dialect drops `FOR UPDATE`), and none is needed:
`foundation` opens every SQLite transaction with `BEGIN IMMEDIATE`, so writers are already serialised.

Users and groups do not store paths, so creating or editing them needs no tree lock (moving them takes it
only because `Move` locks before it knows the kind). What protects
them is the foreign key: a user created into a folder that a concurrent transaction is deleting makes one
of the two fail on `folder_id`, and the service maps that to `ErrNotFound` or `ErrNotEmpty`.

*Rejected:*

- *SERIALIZABLE isolation for these transactions.* It works differently on each dialect (PostgreSQL aborts
  with a serialization failure to be retried; MariaDB turns plain reads into shared locks and deadlocks
  instead), so each would need its own retry handling.
- *Finer locks* (lock only the folders an operation touches). In case 1, A would lock engineering (the
  parent it reads) and B would lock engineering (the folder it moves), so they would serialise. But if B
  instead moves `staff`, engineering's *parent*, B locks staff and A locks engineering: different rows,
  the same race, and `qa` ends up with a stale path again. Correct fine locking means locking every
  ancestor of every folder read, in a fixed order to avoid deadlocks. Folder operations and group nesting
  happen a few times a day; one lock is simple and costs nothing measurable.

### 6. Create, update, delete

Methods (signatures abbreviated; every one takes `ctx` and an `Actor`, Decision 8):

```
CreateFolder(parentID, name)            UpdateFolder(id, name)              DeleteFolder(id)
CreateUser(folderID, UserInput)         UpdateUser(id, UserPatch)           DeleteUser(id)
CreateGroup(folderID, name, descr)      UpdateGroup(id, GroupPatch)         DeleteGroup(id)
Move(id, newFolderID)                   Folder(id) / User(id) / Group(id)   Children(folderID)
UserByLogin(usernameOrEmail)            Kind(id)
```

A *patch* is a struct of pointers: a nil field is "unchanged", so a caller sets only what it changes and
the audit detail lists exactly that.

- **Uniqueness conflicts** (`ErrConflict`, naming the field) are detected by a lookup on the `*_key` column
  inside the transaction, and the unique index is the backstop for the race between two concurrent creates;
  the service maps a unique violation to the same `ErrConflict`. GORM's `TranslateError` option turns each
  driver's unique-violation error into `gorm.ErrDuplicatedKey` on all three dialects; `foundation`'s
  `db.Open` gets that option. The service's own conflict test never reaches the index (the lookup refuses
  first), so one store test inserts a duplicate `username_key` directly through GORM, bypassing the
  service, and asserts `errors.Is(err, gorm.ErrDuplicatedKey)` on each dialect.

  **A backstop conflict does not name the field.** `gorm.ErrDuplicatedKey` is a bare sentinel on SQLite
  and MariaDB (the constraint name is lost in translation), and re-running the `*_key` lookups to find out
  is impossible on PostgreSQL, where a failed statement aborts the rest of the transaction. So the backstop
  returns `ErrConflict` with an empty field and the message "already exists". Two admins racing to create
  the same username within milliseconds is the only way to see it.

  **Database errors in the debug log.** `foundation`'s GORM logger (`gormLogger.Trace`) attaches a failed
  statement's error to its debug line. Without `TranslateError`, MariaDB's duplicate-key error reads
  `Duplicate entry 'alice@example.org' for key 'email_key'`, i.e. it carries the value; with it, the
  logged error is the bare `gorm.ErrDuplicatedKey`. Errors the drivers do not translate (e.g. "data too
  long") name the column, not the value. The rule this leaves for later changes: no column holding a
  secret (a token or code hash) may carry a unique index whose violation could reach that log line
  untranslated; such columns are looked up by hash, and their uniqueness comes from their randomness.
- **Folder delete** succeeds only when the folder has no child folders, users or groups (`ErrNotEmpty`).
  The foreign keys (`ON DELETE` default, i.e. restrict) refuse the delete anyway if a concurrent create
  slipped something in; the service maps that error to `ErrNotEmpty` too.
- **User delete** removes the user's memberships with it (`ON DELETE CASCADE`). **Group delete** removes
  the memberships *of* the group and those it has *in* other groups, the same way. The audit event of the
  delete records how many memberships went with it; each one does not get its own event.
- **Hard delete.** Rows are gone after delete. The audit trail is the history (Decision 8).
- **Move** of a user or group changes `folder_id` only (its path, which nothing stores, changes with it;
  `access-control` will rewrite ACL entries targeting the moved user or group in the same transaction). Move of a folder takes the tree lock, refuses a
  target that is the folder itself or inside it (`ErrCycle`: the new parent's path starts with the
  folder's own path) or that would exceed the depth limit (`ErrTooDeep`, measured as the target's depth
  plus the height of the moved subtree), refuses a sibling name clash at the target (`ErrConflict`; the moved folder itself is
  excluded from that check), and rewrites paths. **A move to the folder the object is already in is a
  no-op**: it succeeds, writes nothing and records no audit event (otherwise a folder "moved" to its own
  parent would find itself as the clashing sibling and be refused). For a folder:

  Moving engineering (`/R/S/E/`, with a child `qa` at `/R/S/E/Q/`) under apps (`/R/A/`):

  | Folder | before | after |
  |---|---|---|
  | engineering | `/R/S/E/` | `/R/A/E/` |
  | qa | `/R/S/E/Q/` | `/R/A/E/Q/` |

  The subtree is read with `WHERE path LIKE :prefix` (the old path plus `%`, bound as a parameter). That is
  portable: the problem `foundation` warned about was *concatenating* in SQL (`||` vs `CONCAT`), which this
  avoids, and paths contain only hex digits, `-` and `/`, none of which is a `LIKE` wildcard. Go replaces
  the old prefix with the new one and updates each row by id. `access-control` will add "and every ACL
  entry targeting this subtree" to the same transaction.
- **`UserByLogin`** returns the user whose `email_key` equals `db.Key(input)` when the input contains `@`,
  otherwise whose `username_key` does. `login` will use it; it lands here because it is a directory query.
- **`User.Active(now)`**: enabled and not expired (`expires_at` NULL or after `now`). The directory defines
  it; `login` and `oidc` decide what an inactive user may not do.

*Rejected:*

- *Soft delete* (`deleted_at`). Every query would need the filter, unique keys would block reusing a
  deleted user's name, and nothing in the proposal asks to restore a deleted object.
- *A single `UPDATE … SET path = :new || SUBSTR(path, :n)` for the subtree.* One statement instead of one
  per folder, but `||` is string concatenation on PostgreSQL and SQLite and logical OR on MariaDB. A
  subtree is a handful of rows.
- *Moving a non-empty folder only when its subtree is small*, or refusing moves of non-empty folders
  altogether. sso (the system this directory model comes from) allowed moves and forgot to rewrite ACL
  paths, which is the bug to avoid, not the feature.

### 7. Memberships: two member columns, transitive expansion, no cycles

A member is either a user or a group. The table has **two nullable member columns**, each with its own
foreign key, and a check that exactly one is set:

| `group_id` | `member_user_id` | `member_group_id` | `expires_at` | `note` |
|---|---|---|---|---|
| wiki-editors | alice | NULL | NULL | |
| wiki-editors | NULL | engineering-leads | NULL | |
| engineering-leads | carol | NULL | 2027-03-31 00:00:00Z | "until the reorg" |

With real foreign keys the database deletes a user's memberships when the user is deleted, and refuses a
membership naming a user who does not exist. `member_user_id` and `member_group_id` each have a unique
index together with `group_id`, so a member is in a group at most once; NULLs never collide in a unique
index on any of the three dialects, so the user rows and the group rows do not block each other.

**Add** (`AddMember(groupID, memberID, expiresAt, note)`) finds out the member's kind, then either inserts
the row or, if the member is already in the group, *renews* it: replaces `expires_at` and `note`
(`membership.update` in the audit). Renewing an expired membership is how an admin extends access without
first removing it. **Remove** deletes the row (`ErrNotFound` if there is none).

Two concurrent adds of the same member to the same group cannot both insert: `AddMember` takes the tree
lock first (Decision 3), so the second waits, then finds the first one's row and renews it, as the spec
requires. The unique index `(group_id, member_user_id)` stays as the backstop; if it ever fires, the
result is `ErrConflict`.

*Rejected:* letting user members skip the tree lock and retrying the whole transaction once when the
insert hits the unique index. It would keep user adds lock-free, but a retry loop is more code than one
lock that `AddMember` already takes for the kind lookup.

**Expansion** walks the graph breadth-first, one query per level:

- `GroupsOf(memberID, now)`: the groups a user or group is in, directly or through nesting. Level 0 is
  the direct groups (`WHERE member_user_id = ?`); each next level asks for the groups those are members
  of (`WHERE member_group_id IN (…)`). Every query ignores rows whose `expires_at` is at or before `now`.
- `Members(groupID, transitive, now)`: the same walk downwards, collecting users. Without `transitive`, the
  direct members of both kinds.

Each walk keeps a *visited* set and never revisits a group. Cycles are refused on write (below), so the
set is a guard against a cycle that got into the data anyway (an operator's manual SQL), not the
mechanism.

Example: alice is in engineering-leads, which is in wiki-editors. `GroupsOf(alice)` asks level 0 →
{engineering-leads}, level 1 → {wiki-editors}, level 2 → {} and stops: {engineering-leads, wiki-editors}.

**Cycle refusal.** Adding group G as a member of group H creates a cycle exactly when H is G or H is
already (transitively) a member of G, i.e. when the downward walk from G reaches H. The check runs under
the tree lock (Decision 5) and *includes expired rows*: an expired membership can be renewed without a
new cycle check, so it must count as an edge here. `ErrCycle` names the path found, e.g.
`wiki-editors → engineering-leads → wiki-editors`, so the admin sees why.

**Expiry** is decided at read time: every expansion and listing compares `expires_at` with `now`, so an
expired membership stops counting at the second it expires, not when the purge runs. The **purge job**
(`PurgeExpired(ctx, now)`) only cleans up: it lists memberships with `expires_at <= now`, deletes each by
id with `expires_at` still in the condition (so a renewal that happened in between survives), and records
`membership.expire` with the system as actor for each row it actually deleted (`RowsAffected == 1`, the
"consume once" convention, so two replicas purging at once do not audit a row twice). `cmd/idp` runs it
once shortly after start and then every 24 hours until shutdown.

*Rejected:*

- *One `member_id` column plus `member_kind`.* No foreign key is possible on a column that points into two
  tables, so deleting a user would leave dangling memberships unless every delete path remembered to clean
  up, and nothing would stop a membership naming an id that does not exist.
- *A recursive SQL query for expansion.* Portable in principle, but MariaDB and SQLite differ in how they
  bound recursion and detect cycles, and the depth of real group nesting is two or three levels: a few
  short indexed queries.
- *Checking cycles without the lock*: see the race in Decision 5.
- *A membership history table.* The audit trail records who added and removed whom, and when; the
  proposal settled this.

### 8. Audit in the same transaction

Every service write records one `audit_events` row inside its own transaction, through one helper:

```go
tx.record(actor, "user.update", user.ID, "user", uuid.Nil, map[string]any{
    "username": user.Username,
    "changes":  map[string][2]any{"display_name": {"Alice", "Alice Smith"}},
})
```

| Action | Detail (JSON) |
|---|---|
| `folder.create`, `user.create`, `group.create` | the new object's attributes, its folder |
| `folder.update`, `user.update`, `group.update` | `changes`: field → `[old, new]` |
| `folder.move`, `user.move`, `group.move` | `from`, `to` (folder ids and names) |
| `folder.delete`, `user.delete`, `group.delete` | the object's last attributes; for users and groups the number of memberships removed with it |
| `membership.add`, `membership.update`, `membership.remove`, `membership.expire` | group and member (ids and names), `expires_at`, `note` |
| `directory.bootstrap` | the user and group created |

**What an event targets.** `target_id` is the object the event is *about*, and `audit_events_target`
(`target_id, occurred_at`) is the index behind the admin app's per-object Audit tab. A membership row's
own id is useless there: it is internal, never shown, and gone after a remove or purge. So:

| Action | `target_id` / `target_kind` | `related_id` |
|---|---|---|
| `folder.*`, `user.*`, `group.*` | the object | NULL |
| `membership.add`, `.update`, `.remove`, `.expire` | the group / `group` | the member (user or group id) |
| `directory.bootstrap` | the created user / `user` | the `admins` group |

`related_id` is the one extra column, indexed with `occurred_at`, so that the *member's* Audit tab can
also show "added to wiki-editors by carol" with an indexed query (`WHERE target_id = :id OR related_id =
:id`, two index ranges). Without it, the member side would need a JSON query into `detail`, which the
conventions forbid as non-portable. It is added now because the table is being created now; adding it
later would leave every earlier membership event unfindable from the member's side.

*Rejected:* one event per side (a `membership.add` on the group and a second on the member). Twice the
rows for one action, and the trail would no longer read as "one write, one event".

**Who the actor is.** `directory.Actor{ID uuid.UUID, Name string}` is passed into every write; the caller
(`admin-api`) fills it from the session. `directory.System` acts for the bootstrap and the purge job; its
`actor_id` is stored as NULL. The name is stored next to the id because users get deleted: the audit trail
must still say "deleted by alice" after alice is gone. For the same reason neither `actor_id`,
`target_id` nor `related_id` has a foreign key.

**A forgotten actor is refused, not audited as the system.** If `System` were simply the zero `Actor{}`,
a caller that forgot to fill in the actor (an `admin-api` handler bug) would pass `Actor{}` and its write
would be recorded, silently, as done by the system. So `Actor` carries an unexported flag,
`Actor{ID, Name, system bool}`, which only the package-level `directory.System` sets (`Name: "system"`).
Every write checks its actor first: `System`, or a non-zero `ID` with a non-empty `Name`; anything else
fails with `ErrNoActor` before any SQL. Code outside the package cannot construct a second system actor.

A user may be named `system`, so the name alone does not identify the system: the audit view tells them
apart by `actor_id IS NULL` (the admin app can render it as "system" in a distinct style). That is the
rule `admin-api` inherits; the directory does not reserve the username.

**No secrets** (spec): the directory holds none today, but `login` will add password hashes to `users`.
The helper builds `detail` from explicit fields, never by serialising a whole row, so a later column cannot
leak into the trail by accident.

**Same transaction** means: if the write rolls back, so does its record; if the audit insert fails, the
write fails. There is no "written but not audited" state.

*Rejected:*

- *Writing audit events to the log instead.* Logs rotate and are not queryable by the admin app's Audit
  tab; the table is what `admin-api` lists.
- *A retention job.* At the scale this IdP targets (thousands of users, a few admin actions a day) the
  table stays small for years. Added when it is needed.

### 9. Bootstrap of the first administrator

Two settings, read by `internal/config`:

| Variable | Example | Meaning |
|---|---|---|
| `IDP_BOOTSTRAP_ADMIN_USERNAME` | `admin` | Username of the first administrator |
| `IDP_BOOTSTRAP_ADMIN_EMAIL` | `admin@example.org` | Their email address |

Setting one without the other is a configuration error (both are named). `internal/config` checks the
values with the directory's own validators (`directory.ValidateUsername`, `directory.ValidateEmail`), so
`IDP_BOOTSTRAP_ADMIN_USERNAME=admin@example.org` fails before serving, inside the one message that names
every bad setting (platform's *Configuration from the environment*). `config` importing `directory` is
fine: `directory` imports only `db`, GORM and `uuid`.

**Dev stack.** `development/docker-compose.yml` passes `IDP_BOOTSTRAP_ADMIN_USERNAME: admin` and
`IDP_BOOTSTRAP_ADMIN_EMAIL: admin@${BASE_DOMAIN}` to the `idp` service, so every fresh dev database gets
the account (`admin@idp.acmealias.org` with the default `.env`). Nothing secret is involved, so no `.env`
entry is needed; `login` will print the set-password link to `dev logs`.

After migrations, before the listener opens, `cmd/idp` calls `svc.Bootstrap(ctx, username, email)` (the two settings, empty when unset). In one
transaction, holding the tree lock:

1. If any user exists: do nothing. If the settings are set, log at info
   `msg="bootstrap settings ignored: the directory already has users"`, so the operator knows they can be
   removed.
2. If no user exists and the settings are unset: log a warning
   `msg="the directory has no users; set IDP_BOOTSTRAP_ADMIN_USERNAME and IDP_BOOTSTRAP_ADMIN_EMAIL"` and
   continue (the binary is still useful to check health and migrations).
3. Otherwise create, in the root folder, the user (display name = username, enabled, no expiry), the group
   `admins` (description "Administrators of this idp") unless the root folder already holds a group of
   that name, and the membership; audit `directory.bootstrap` as `system`. Log
   `msg="bootstrap administrator created" username=…`. If a group named `admins` (case-insensitively)
   exists but in another folder, Bootstrap fails and the binary exits 1 with
   `bootstrap: a group named "admins" exists outside the root folder; rename or move it`.

**Why only an `admins` group in the root is reused.** Group names are unique across the whole directory,
so "unless one exists" could only ever find one group, but that group might not be the administrators'
group. The recovery case (no users left, groups remain) is exactly where this matters: the original
administrators' group may have been renamed long ago, and the group now called `admins` may be an
application-level group in a delegated folder such as `/apps/wiki`, with other groups nested in it. Adding
the new administrator to it, and then (with `access-control`) granting it `admin` on `/`, would make every
future member of every nested group a root administrator, and the delegated folder's own admins can add
those members. A group sitting in the root folder can only have been put there by a root administrator,
so reusing it is safe; anything else is the operator's call, hence the refusal.

`Bootstrap` returns the `admins` group's id, and `access-control` grants `admin` on `/` to that id inside
the same bootstrap transaction. It must never look the group up by name on a later start.

*Rejected:* creating the group under a non-colliding name (`admins-2`). It starts silently, and the
operator finds out only when looking for why the new admin has no rights in an unexpected group.

The tree lock makes two replicas starting together against an empty database safe: the second waits for
the first to commit, then finds a user and does nothing.

What this change's bootstrap **cannot** do yet, stated so nobody mistakes it for complete: the user has no
password (`login` adds the column and prints a one-time set-password link), and `admins` is just a group
(`access-control` adds the entry granting it `admin` on `/`). Until both land, the bootstrap admin exists
but can neither sign in nor do anything.

"The directory has no users" rather than "the database is new" is deliberate: an installation whose last
user was deleted can recover by setting the variables and restarting. Anyone who could delete every user
already held full admin rights, so this opens nothing.

*Rejected:*

- *One variable `IDP_BOOTSTRAP_ADMIN="admin <admin@example.org>"`*, as the shaping proposal sketched. It
  needs its own parsing rules and error messages for a value two variables express without either.
- *An `idp bootstrap` subcommand.* A second entry point to document, and awkward in a container where the
  binary's only job is to serve.
- *A superuser flag on users.* Being an administrator is an ACL entry like any other (proposal § 4); a flag
  would be a second permission system next to the first.

### 10. Wiring and packages

```
backend/internal/directory/
  model.go       Folder, User, Group, Membership, AuditEvent, Actor, RootID, errors
  validate.go    the rules of Decision 4
  service.go     Service{db, now}; the tree lock; the audit helper
  folders.go  users.go  groups.go  memberships.go
  bootstrap.go   Bootstrap
  purge.go       PurgeExpired, RunPurge(ctx, interval)
  *_test.go      all through dbtest.Each, i.e. on all three dialects
```

`Service.now` is a `func() time.Time`, so tests pin time for expiry instead of sleeping.

`cmd/idp/main.go` gains a few lines of wiring: build the service, `Bootstrap` (failure → exit 1, before
the listener), and the purge goroutine:

```go
purged := make(chan struct{})
go func() { defer close(purged); svc.RunPurge(ctx, 24*time.Hour) }()
// … serve until the signal context is done …
<-purged // before the deferred sqlDB.Close()
```

Waiting on `purged` before the database is closed means a purge in flight at shutdown finishes (or is
cancelled through `ctx`) against an open pool, instead of failing against a closed one and logging a
spurious error.

**`RunPurge` never stops on an error.** When `PurgeExpired` fails (database unreachable, an audit insert
refused), `RunPurge` logs `msg="membership purge failed"` at error level with the error but no values
from the rows, and keeps its schedule: the next run is still one interval later. It returns only when
`ctx` is done. A purge that stopped silently would not be an authorization hole (reads treat expired
memberships as absent regardless), but expired rows would accumulate with nothing telling the operator.

## Risks / Trade-offs

- [The tree lock serialises folder writes, every move and every membership add across the whole
  directory] → these are rare admin operations held for milliseconds; user and group creates and edits,
  membership removal, the purge, and all reads take no lock.
- [Depth limit of 16 folders] → generous for any real directory; raising it later is a column change in
  three dialects plus a constant.
- [Paths are a cache of `parent_id`, and could drift if a bug skips the rewrite] → a store test moves
  subtrees on every dialect and checks every path against a walk of `parent_id`; the same check can become
  a startup assertion later if it is ever needed.
- [The audit table grows without bound] → small at the intended scale; retention is a later change.
- [MariaDB enforces `CHECK` constraints only since 10.2] → the supported floor is 10.11 (foundation).
- [`TranslateError` depends on each driver mapping its error codes] → all three pinned drivers do
  (checked in the module sources: PostgreSQL `23505`/`23503`, MariaDB `1062`/`1451`/`1452`,
  `glebarez/sqlite` `SQLITE_CONSTRAINT_UNIQUE`/`_FOREIGNKEY` → `gorm.ErrDuplicatedKey` /
  `gorm.ErrForeignKeyViolated`); the store test that inserts a duplicate key directly through GORM runs on
  every dialect and would show a driver upgrade that breaks the unique-violation mapping.

## Migration Plan

`00002_directory.sql` runs automatically at the next start of any existing installation; there are none
outside the dev stack yet. The dev databases (sqlite file, postgres and mariadb volumes) migrate on the
next `dev up`. No down migration (foundation's rule).

## Open Questions

None. `email_verified` (an OIDC claim) is left to `oidc`: addresses are entered by administrators, and
whether that counts as verified is a claims question, not a directory one.

## Implementation notes

Small deviations made while implementing, each the smallest sound one:

- **`New(db, log)`, not `New(db)`.** `Bootstrap` and `RunPurge` log (the info/warn lines of Decision 9,
  the error line of Decision 10), and the binary has no global logger; the service takes the
  `*slog.Logger` `cmd/idp` already built.
- **Typed errors for conflicts and cycles.** `ErrConflict` "naming the field" is a `*ConflictError{Field}`
  and the cycle path is a `*CycleError{Path}`; both satisfy `errors.Is(err, ErrConflict)` /
  `errors.Is(err, ErrCycle)`, so callers can test either way. The backstop conflict has `Field == ""`.
- **Descriptions and notes allow only new line, carriage return and tab among the Cc characters**, not
  every Cc: Decision 4 names "new lines and tabs" as the reason to allow Cc there, and a `NUL` in a
  `TEXT` column is refused by PostgreSQL anyway.
