## Context

`directory` built the data: the tables `folders`, `users`, `user_groups`, `memberships` and `audit_events`
(`backend/migrations/*/00002_directory.sql`) and the service `internal/directory`, through which every
directory write goes in one transaction together with its audit event. `login` added the password hash,
sessions and the server-rendered pages (`00003_login.sql`, `internal/auth`, `internal/web`). The bootstrap
creates, on first start against an empty database, the user named by `IDP_BOOTSTRAP_ADMIN_USERNAME`, a group
`admins` in the root folder and the membership; `login` mails that user a set-password link.

What does not exist is any notion of *permission*. The directory service's package comment says it
outright: "The service trusts its caller: permission checks are access-control's." `directory`'s design
recorded what it left for this change: the bootstrap grant of `admin` on `/` to `admins` (to be made "inside
the same bootstrap transaction", never by looking the group up by name later), and rewriting ACL target
paths on move ("sso forgot the ACL half, and inherited grants silently broke"; sso is the older internal
system this directory model comes from).

Vocabulary used throughout, each with the example it stands for. The example tree is the shaping
proposal's, with short letters standing in for 36-character UUIDs:

```
folder / object               stored path (folders) or derived path (users, groups)
/ (root)            R         /R/
├─ staff            S         /R/S/
│  └─ engineering   E         /R/S/E/
│     ├─ alice (user)   A     /R/S/E/A/
│     └─ engineering-leads (group)  L   /R/S/E/L/
├─ groups           G         /R/G/
│  └─ wiki-editors (group)  W /R/G/W/
└─ apps             P         /R/P/
   └─ tools         T         /R/P/T/
```

- An **object** is anything with an id that lives in the tree: a folder, a user, a group (with `oidc`, also
  a client).
- The **path** of an object is its position in the tree as a string of ids. Folders store theirs in
  `folders.path` (the *materialized path* of `directory`'s Decision 2); a user's or group's path is its
  folder's path plus its own id and a slash, computed in Go: alice is `/R/S/E/` + `A/` = `/R/S/E/A/`.
- An **ACL entry** is one row of the new `acl_entries` table: "principal P holds permission X on target T".
  The **target** is the object the right applies to. The **principal** is who receives it: a user, a group,
  or a folder (meaning everyone placed below that folder; see Decision 3).
- An entry is **recursive** (column `inherit`, because `recursive` is a reserved word in MariaDB, see
  `backend/migrations/README.md`) when it also covers everything below a folder target. A non-recursive
  entry on a folder covers the folder object itself: its name, and creating things directly in it.
- A permission **implies** others: whoever holds `delete` also holds `write` and `read` (Decision 2).
- The **principal set** of a user is everything the user "counts as" when a permission is decided: alice's
  own id, her groups', and her folders' (Decision 3).
- **Effective permissions** of a user on an object are all permissions the user holds there, through any
  entry, after implications: for example `{read, write, delete}` (Decision 5).

## Goals / Non-Goals

**Goals:**

- One table and one Go service, `internal/access`, answering "may this user do X on that object?" with one
  indexed query that is the same SQL on SQLite, PostgreSQL and MariaDB.
- A batch form of the same answer for listings, so the admin app can show and hide buttons with the server's
  own rule instead of a second mapping (sso's per-resource `OPTIONS` handlers drifted from what the code
  enforced).
- A grant rule that makes delegation safe: nobody can hand out, through a grant, more than they hold, and
  nobody can widen rights on one object into rights on its subtree. (Acting *as* another user, through
  `write` + `credentials` on them, is a different path; see Decision 2 and Risks.)
- Entries that stay correct when the tree changes: moves rewrite them, deletes remove them, in the same
  transaction as the directory write.
- A bootstrap administrator who actually is one.
- The *self rule*: what a user may change about themselves without any entry (Decision 4).

**Non-Goals:**

- **HTTP.** No endpoint checks anything yet; `admin-api` will call `Can` on every request, `Effective` for
  listings, and expose `Grant`, `Revoke` and `Entries` under `/api/objects/{id}/acl`.
- **Which operation needs which permission.** The meaning of each permission is fixed here (Decision 2's
  table) so that `admin-api` has one reference; enforcing it per endpoint, including "may view the ACL of an
  object" (`acl`) and "may add alice to a group" (`members` on the group, and whether `read` on alice is also
  needed), is `admin-api`'s spec.
- **Clients as targets.** `oidc` adds clients as objects in folders; this change's `directory.Locate`
  (Decision 4) gets one more case then. Nothing else here changes.
- **User-facing self-service pages.** The "My profile" app and the avatar (storage, upload, serving) come
  with `profile`, "My applications" with `oidc`. This change states the self rule and provides
  `CanUpdateUser` (Decision 4); nothing calls it yet.
- **The client gate** (which users may sign in to which client). That is a group question owned by `oidc`,
  not an ACL entry.
- **Deny entries, entries with an expiry, permission sets per client.** See *Rejected* under Decisions 1–2.

## Decisions

### 1. One table, `acl_entries`

Migration `00004_access_control.sql` in each of `backend/migrations/{sqlite,postgres,mysql}/`. PostgreSQL
in full; MariaDB and SQLite follow the type mapping of `backend/migrations/README.md` (`CHAR(36)` / `TEXT`
for ids, `VARCHAR(640)` for `target_path` on MariaDB (see below), `VARCHAR(16)` for the two short
text columns, `DATETIME(6)` / `DATETIME`, `BOOLEAN` / `INTEGER`, the `utf8mb4_nopad_bin` table options):

```sql
-- Access control: ACL entries. See openspec/specs/access-control and ../README.md (conventions).

-- +goose Up
CREATE TABLE acl_entries (
  id              UUID PRIMARY KEY,
  target_id       UUID        NOT NULL,              -- a folder, user or group; no foreign key
  target_path     TEXT        NOT NULL,              -- the target's path, rewritten on move
  inherit         BOOLEAN     NOT NULL,              -- recursive: also everything below (folders only)
  principal_id    UUID        NOT NULL,              -- a user, group or folder; no foreign key
  principal_kind  TEXT        NOT NULL,              -- 'user' | 'group' | 'folder'
  permission      TEXT        NOT NULL,              -- 'read' … 'admin'
  created_at      TIMESTAMPTZ NOT NULL,
  updated_at      TIMESTAMPTZ NOT NULL,
  UNIQUE (target_id, principal_id, permission)
);
CREATE INDEX acl_entries_path      ON acl_entries (target_path);
CREATE INDEX acl_entries_principal ON acl_entries (principal_id);
```

The proposal's four example entries, as rows (paths shortened as above):

| `target_path` | `inherit` | `principal_kind` / `principal_id` | `permission` |
|---|---|---|---|
| `/R/` | true | group `admins` | `admin` |
| `/R/S/E/` | true | user `carol` | `credentials` |
| `/R/P/` | true | folder `S` (staff) | `read` |
| `/R/G/W/` | false | user `dave` | `members` |

Why each column:

- **`target_path` is stored, not joined.** The check (Decision 4) must match entries against a target's
  ancestors without walking the tree or joining three tables; a stored path makes it a plain `IN` on one
  indexed column. The cost is that a move must rewrite it (Decision 7), exactly as it rewrites
  `folders.path`. Its length: a folder path is at most 16 × 37 + 1 = 593 characters (`directory`'s
  Decision 2), and a user or group in a folder at depth 16 adds one more level, 630. So MariaDB's column is
  `VARCHAR(640)` (2,560 bytes in `utf8mb4`, inside InnoDB's 3,072-byte index limit); the other two dialects
  use `TEXT`.
- **`target_id`** is what "the entries of this object" (`Entries`, deletes, the leaf part of a move) look
  up, through the unique key's leading column.
- **`principal_kind`** saves a three-table lookup per row when entries are listed, and lets the audit and
  `admin-api` say "group wiki-editors" instead of a bare id. Ids never change kind, so it cannot go stale.
- **The unique key** `(target_id, principal_id, permission)`: a principal holds a permission on an object
  through at most one entry. Granting the same triple again with the other `inherit` value updates the row
  instead of adding a second (Decision 6). `inherit` is not part of the key: "read on apps" and "read on apps
  and below" for the same group are one question with two answers, not two rights.
- **Indexes.** `target_path` serves the check and the subtree rewrite on move; `principal_id` serves deletes
  of a principal and, later, `admin-api`'s "what does this group hold". The check's other conditions
  (`principal_id IN`, `permission IN`) filter the handful of rows a path matches.
- **No foreign keys** on `target_id` and `principal_id`, because each points into one of three tables
  (four with clients). The service keeps them clean instead: deletes remove the entries in the same
  transaction (Decision 7), and grants verify both objects exist under the tree lock.

*Rejected:*

- *Nullable columns per kind* (`principal_user_id`, `principal_group_id`, `principal_folder_id`, and the same
  for targets), each with a foreign key and `ON DELETE CASCADE`, as `memberships` does for its two member
  kinds. Six columns and two `CHECK` constraints, and `oidc` would have to rewrite the target check to add
  `target_client_id`, in three dialects, on a table that then already holds data. Memberships have two kinds
  that will never grow; ACL targets will.
- *A `deny` flag.* Deny entries need precedence rules (does a deny on `/staff` beat an allow on
  `/staff/engineering`?), and nobody can explain the result afterwards. The shaping proposal rejects them;
  small folders and allow-only entries cover the cases.
- *An `expires_at` per entry*, mirroring memberships. Time-limited access is expressible today: grant to a
  group and give the *membership* an expiry. A second expiry mechanism would need its own purge and audit.
- *`created_by`.* The audit trail (Decision 8) records who granted what, with the actor's name preserved
  after the actor is deleted.

### 2. Permissions and implications: one Go table

The permissions, what they mean on a target (the reference for `admin-api`), and what each implies:

| Permission | Allows on the target | Implies |
|---|---|---|
| `read` | See the object, its attributes, members and memberships | |
| `write` | Edit attributes (rename, profile fields; a user's own self-service fields need nothing, Decision 4); enable or disable a user | `read` |
| `members` | Add and remove members of a group | `read` |
| `create` | Create objects in a folder | `read` |
| `delete` | Delete the object | `write` |
| `credentials` | Send password resets; remove a user's TOTP and passkeys | `read` |
| `acl` | View and edit the ACL entries on the target | `read` |
| `admin` | Everything | all of the above |

**A move needs `admin` on the moved object (held recursively, in Decision 7's sense, when it is a folder)
and `create` on the destination folder.** `admin-api` enforces it, but the rule is fixed here because it is
part of what the permissions mean. A first draft said `delete` on the object plus `create` on the
destination ("deleting here and creating there is all a move is"). That is wrong, because a move changes who
holds what on the object: after it, the recursive entries on the destination's ancestors apply to it. Example:
`frank` holds `delete` on the user `alice` (in `/staff/engineering`) and recursive `admin` on `/apps`, which
gives him `create` in `/apps`. With the `delete`-based rule he moves alice into `/apps`, now holds
`credentials` on her, and resets her password: `delete` has become an account takeover. Requiring `admin` on
the moved object means the move gives the mover nothing on it they did not already hold; for a folder the
`admin` must cover the subtree, or a non-recursive `admin` on a folder could be turned into `admin` on
everything in it by moving it under one's own recursive entry.

*Rejected for moves:* `delete` on the object (the escalation above); `acl` on the object (`acl` lets you
hand out only what you hold, but a move hands the destination's whole rights over the object to its
holders, which `acl` does not bound).

**`write` + `credentials` on a user is acting as that user.** `write` changes the user's email, and
`credentials` sends a password reset (to that email); holding both lets the holder set the user's password
and sign in as them, with every right the user holds, including through `admins` or any other group. This
is intended and is what these two permissions mean: a helpdesk that can reset passwords can, by nature,
become the user. The consequence for operators: **never place a privileged user in a folder that is
delegated** (where someone else holds recursive `write` and `credentials`, or `admin`). The bootstrap puts
the first administrator and `admins` in the root folder, where only root administrators reach them.

*Rejected:* refusing an email change or password reset when the target user holds rights the actor lacks.
It would need the target's effective rights over the whole tree (every entry any of their principals holds,
compared with the actor's) on every such request, and the refusal would be hard to explain ("you may reset
alice's password, but not bob's, because bob is in a group that holds `members` on some group in
`/finance`"). Keeping privileged accounts out of delegated folders is simpler and visible in the tree.

In Go, `internal/access/permission.go`:

```go
type Permission string

const (
	Read Permission = "read"; Write = "write"; Members = "members"; Create = "create"
	Delete = "delete"; Credentials = "credentials"; ACL = "acl"; Admin = "admin"
)

// implies is the one declaration. Everything else is derived from it at init.
var implies = map[Permission][]Permission{
	Write: {Read}, Members: {Read}, Create: {Read}, Credentials: {Read}, ACL: {Read},
	Delete: {Write},
	Admin:  {Read, Write, Members, Create, Delete, Credentials, ACL},
}
```

Two tables are derived from it once, at package init, by following `implies` transitively:

- `closure(p)`: everything holding `p` gives, `p` included. Used to turn matched entries into effective
  permissions.
- `implying(p)`: every permission whose closure contains `p`. Used by the check's `permission IN (…)`.

| `p` | `closure(p)` | `implying(p)` |
|---|---|---|
| `read` | read | all eight |
| `write` | write, read | write, delete, admin |
| `delete` | delete, write, read | delete, admin |
| `members` | members, read | members, admin |
| `credentials` | credentials, read | credentials, admin |
| `admin` | all eight | admin |

Effective permissions are a `Set`, a bit mask over the eight permissions (`uint8`), with `Has(p)` and
`List()` (in the table's order, for stable JSON later). Parsing a string that is not one of the eight gives
`*directory.InvalidError{Field: "permission"}`.

*Rejected:*

- *Implications in the database* (a `permissions` table with an `implies` column). They change only with the
  code that enforces them, so a table would be a second copy to keep in step, and the check would need a
  join or a recursive query.
- *Storing implied permissions on the entry* (writing `admin` as eight rows). Revoking would have to know
  which rows came from which grant.
- *Finer permissions* (per attribute, a separate `enable` permission). `write` covers a user's profile and
  enabled flag; the proposal settled the eight, and a later change can split one if a real case appears.

### 3. Principals, and their cache

When the system decides what alice may do, she counts as:

1. her own id `A`;
2. every group she is in, transitively, at this moment (`directory.Service.GroupsOf(ctx, A, now)`, which
   already skips expired memberships): say `engineering-leads` (L) and, through it, `wiki-editors` (W);
3. every folder on the path of herself and of each of those groups: alice's path `/R/S/E/A/` gives R, S, E;
   L's path `/R/S/E/L/` gives nothing new; W's path `/R/G/W/` adds G.

So alice's principal set is `{A, L, W, R, S, E, G}`.

**A user that does not exist holds nothing.** If the user's row is gone (deleted while a request was in
flight, or an id that never existed), the expansion returns the empty set instead of an error: `GroupsOf`
finds no memberships and the folder lookup finds no user row. `Can` then returns `false` and `Effective` an
empty `Set` per path; no error reaches the caller, so `admin-api` answers 403, never 500. Folder ids come out of the paths by splitting on `/`;
the only query beyond `GroupsOf` is one `SELECT id, path FROM folders WHERE id IN (…)` for the folders that
alice and her groups sit in.

What folder principals buy: "everyone under `/staff` may read `/apps`" is the single entry `(target /R/P/,
inherit, principal folder S, read)`, and nobody maintains a group for it. Because `R` is in every principal
set, an entry with the root folder as principal means "every user". Point 3's "and of each of those groups"
is the shaping proposal's rule: a folder principal also reaches the members of groups placed in that
folder. That lets an operator say "members of any role group under `/apps/wiki/roles` may read
`/apps/wiki`" with one entry. The consequence is listed under Risks.

Principal ids never change on a move (only paths do), so entries naming principals need no rewrite; a moved
user simply has a different set of folder principals at the next computation.

**The cache.** The set is computed per user and kept in memory for **5 seconds**:

```go
type principalCache struct {
	mu sync.Mutex
	m  map[uuid.UUID]cachedSet // user id → {ids []uuid.UUID, until time.Time}
}
```

A lookup returns the entry if `until` is in the future; otherwise the set is computed (outside the lock;
two concurrent misses compute twice, harmlessly) and stored. When an insert finds more than 1,000 entries it
first drops the expired ones, so memory stays bounded by the users active in the last 5 seconds. Tests build
the service with the clock they need (`now` field, as in `directory`).

Why 5 seconds: a single admin-app request makes several checks for the same user (a move: `admin` on the
object, `create` on the destination; a listing: one `Effective` plus a `Can`), and a page load makes
several requests. Five seconds turns those into one expansion while keeping revocation prompt: a removed
membership stops granting anything within 5 seconds. ACL entries themselves are **not** cached; each check
queries them, so a revoke is effective at once.

*Rejected:*

- *Principals baked into tokens or sessions* (sso's `principal_ids`). Stale until the token expires, and
  tokens grow with every group. The proposal rejects it.
- *No cache.* Correct but wasteful: `GroupsOf` costs one query per nesting level, plus the folder query, per
  check.
- *Invalidating the cache on directory writes* (hooks on `AddMember`, `RemoveMember`, `Move`, deletes). Three
  more hooks, and it would only clear this process's cache: with several replicas the TTL would still be the
  real bound. The TTL alone is simple and honest.
- *A configurable TTL.* Nobody will tune it; a setting needs a reason (AGENTS.md).

### 4. The check: one query, prefixes in Go

`Can(ctx, userID, p, targetID) (bool, error)`:

1. **Locate the target.** New in `internal/directory`, exported because `access` needs it inside its own
   transactions:

   ```go
   // Object is an object's kind, name and path.
   type Object struct { ID uuid.UUID; Kind, Name, Path string }

   // Locate finds id among folders, users and groups. ErrNotFound if it is none of them.
   func Locate(tx *gorm.DB, id uuid.UUID) (Object, error)
   ```

   A folder's path is read from its row; a user's or group's is its folder's path plus its id and `/`, read
   with one join (`users JOIN folders ON folders.id = users.folder_id`). `oidc` adds the client case. A
   helper `directory.LeafPath(folderPath string, id uuid.UUID) string` builds the same string for callers
   that already hold the folder (listings).
2. **Cut the path into prefixes** in Go. For alice, `/R/S/E/A/`:
   - ancestors `/R/`, `/R/S/`, `/R/S/E/`: these match only recursive entries;
   - the path itself, `/R/S/E/A/`: matches any entry.
3. **Principals** from the cache (Decision 3).
4. **One query**:

   ```sql
   SELECT count(*) FROM (SELECT 1 FROM acl_entries
    WHERE principal_id IN (:principals)
      AND permission   IN (:implying_p)
      AND (target_path = :path OR (inherit = :true AND target_path IN (:ancestors)))
    LIMIT 1)
   ```

   (as GORM builds it from `Model(&Entry{}).Where(…).Limit(1).Count(&n)`, the pattern `directory`'s `exists`
   helper already uses). For the root folder there are no ancestors, and the `OR` branch is left out rather
   than sending an empty `IN ()`, which MariaDB and PostgreSQL reject. `inherit` is compared with a bound Go
   `true`, never a literal, because SQLite stores it as `1`.

Worked through with the four rows of Decision 1:

| Question | Path and prefixes | Principals | Permissions | Match |
|---|---|---|---|---|
| may carol reset alice's password? | `/R/S/E/A/`; ancestors `/R/`, `/R/S/`, `/R/S/E/` | carol's id, R, S, … | credentials, admin | row 2 (`/R/S/E/`, inherit, carol) → yes |
| may alice read `/apps/tools`? | `/R/P/T/`; ancestors `/R/`, `/R/P/` | A, L, W, R, S, E, G | all eight | row 3 (`/R/P/`, inherit, folder S) → yes |
| may dave add members to `wiki-editors`? | `/R/G/W/`; ancestors `/R/`, `/R/G/` | dave's id, … | members, admin | row 4 (`/R/G/W/`, the path itself) → yes |
| may dave add members to `wiki-readers`, which sits in `/groups`? | `/R/G/D/`; ancestors `/R/`, `/R/G/` | dave's id, … | members, admin | row 4 targets `/R/G/W/`, not an ancestor → no |
| may alice change her own email? | `/R/S/E/A/` | A, L, W, R, S, E, G | write, delete, admin | no row → no |

The last row is half of the *Self* rule. **What a user may change about themselves without any entry**
(owner decision, 2026-12-02, superseding the earlier "no implicit self-edit" rule; see *Rejected* below):

| alice changes, on herself … | needs | why |
|---|---|---|
| password, sessions (later TOTP, passkeys) | nothing | credentials: `/account`, owned by `login` and `mfa`, never consults ACLs |
| `display_name`, `given_name`, `family_name`, avatar | nothing | *self-service profile fields*: how she is shown, not who she is |
| `username`, `email` | `write` on alice | they identify her and receive her password resets (Decision 2: `write` + `credentials` is acting as the user), so an administrator decides them |
| `enabled`, `expires_at` | `write` on alice | administrative state, like any other user's |

Like credentials, the self-service fields are **not an ACL matter**: no entry grants them, `Can(alice,
write, alice)` stays false, and `Effective` does not report `write` on alice's own row. So the permission
check keeps its one rule ("an entry, or nothing"), and the self rule sits next to it as a separate,
fixed decision about one operation, updating a user. It lives in `internal/access`, because the
directory service trusts its caller and should not learn who the caller is:

```go
// CanUpdateUser reports whether actor may apply p to the user userID: always when actor is that user
// and p sets only self-service fields, otherwise exactly when actor holds write on the user.
func (s *Service) CanUpdateUser(ctx context.Context, actor directory.Actor, userID uuid.UUID,
	p directory.UserPatch) (bool, error)
```

Worked through, with alice holding no entry on herself and carol holding recursive `admin` on `/staff`:

| actor | patch on user | result |
|---|---|---|
| alice | alice: `DisplayName: "Alice B."` | yes, without a query |
| alice | alice: `DisplayName` and `Email` | no: `Email` needs `write`, and one patch is one decision |
| alice | bob: `DisplayName` | no: not herself, and no `write` on bob |
| carol | alice: `Email` | yes, through `write` (implied by `admin`) on alice |
| `directory.System` | anyone | no: System is never "the user", and has no principal set |

The self-service set is a fixed list in code (`DisplayName`, `GivenName`, `FamilyName`), not a setting:
the list is the owner's decision, and one more knob would only let an operator weaken it. A field added to
`directory.UserPatch` later is therefore **not** self-editable unless it is added to that list. The avatar
does not exist yet: the later `profile` change adds its storage, upload and serving, puts an avatar field
on the user, and adds it to the list. Likewise the user-facing pages that call `CanUpdateUser` for a
self-edit (the "My profile" app, "My applications") belong to `profile` and `oidc`; this change only
fixes the rule and provides the function, and `admin-api` uses the same function for user updates, so an
admin editing their own display name through the admin app needs no entry either.

An operator who wants users to edit more of each other (or their own email) still grants it explicitly,
e.g. `write` on `/staff`, recursive, to the folder `staff`; there is deliberately no "on yourself"
principal (rejected below).

*Rejected for the self rule:*

- *No implicit self-edit at all* (the shaping proposal's rule, and this change's first draft): profile
  fields change only with `write` on the user, and an operator who wants self-service grants it. Superseded
  by the owner on 2026-12-02. Granting it would take `write` on the user, which also covers email and
  username, so "let people fix their display name" could not be granted without "let people change the
  address their password resets go to".
- *An "on yourself" principal* (an entry meaning "every user, on themselves"). It would put a special case
  into the check, the principal expansion and `Entries`, and with `write` it would again cover email and
  username. A fixed field list next to the check is smaller and cannot be widened by mistake.
- *A `self` permission or a ninth permission for profile fields.* The proposal settled eight permissions
  (Decision 2, *Finer permissions*); a permission nobody grants is not a permission.
- *Self-editable email.* It would let anyone who briefly controls a session redirect the account's password
  resets to themselves; the owner's decision keeps email and username with `write`.

The check does not look at whether the user is active. Inactive users have no sessions (`login` deletes
them when a user is disabled or expires), and `admin-api`'s authentication will refuse them before any
check runs.

*Rejected:*

- *`LIKE` matching* (`:path LIKE target_path || '%'`). String concatenation differs between dialects (`||` is
  logical OR on MariaDB), and the `LIKE` would run against the column side, so no index could serve it. Go
  knows the ≤ 16 prefixes; an `IN` on them is an index lookup.
- *A recursive query over `folders.parent_id`* to find ancestors. A recursive CTE per check, when the path
  already lists them.
- *Loading all of a user's entries and deciding in Go.* Fine for one check, but an administrator's principal
  set matches every entry under the root.

### 5. Effective permissions for listings

`Effective(ctx, userID, paths []string) (map[string]Set, error)`. It takes paths, not ids, because a listing
already has them: a child folder's row carries its path, and the users and groups of a folder `F` are
`LeafPath(F.Path, id)`. No `Locate` per object.

One query fetches every entry that could matter:

```sql
SELECT target_path, inherit, permission FROM acl_entries
 WHERE principal_id IN (:principals) AND target_path IN (:all_distinct_prefixes)
```

and Go assigns them: for each listed path, the union of `closure(permission)` over rows at the path itself
and recursive rows at its ancestors. Listing the 40 users of `/R/S/E/` sends 3 ancestors + 40 own paths, not
40 × 4. The paths are sent in chunks of 500 so the statement stays far below every dialect's parameter limit
(SQLite's 32,766 is the lowest), even with a principal set of several hundred groups.

Example: carol lists `/staff/engineering`. Row 2 (`/R/S/E/`, inherit, `credentials`) matches every user's
ancestor `/R/S/E/`, so each user is reported with `{read, credentials}`; the folder `engineering` itself
(path `/R/S/E/`) also gets `{read, credentials}` from the same row. `admin-api` will hide objects whose set
lacks `read` and send the set along with each object, so the admin app shows only the buttons the server
will accept.

`Can` and `Effective` share the prefix function and the closure table, so they cannot disagree.

### 6. Who holds what: `Entries`

`Entries(ctx, targetID) ([]Applied, error)` returns every entry that applies to the object: those targeting
it, and recursive ones targeting a folder above it. Each `Applied` is the `Entry` plus `Inherited bool`
(true when the entry targets an ancestor, so the admin app can say "from `/staff`"). Order: from the root
down, then by permission. For alice:

| target | inherit | principal | permission | inherited |
|---|---|---|---|---|
| `/` | yes | group `admins` | `admin` | yes |
| `/staff/engineering` | yes | user `carol` | `credentials` | yes |

This is the Access tab's data. It does not resolve principal names (that is three tables, and `admin-api`
already reads objects); it is not filtered by the caller's rights (`admin-api` requires `acl` on the object
to show it). "Why may carol do this?" is answered by the same list filtered to carol's principal set; no
separate function.

### 7. Grant and revoke

```go
func (s *Service) Grant(ctx context.Context, actor directory.Actor, targetID, principalID uuid.UUID,
	p Permission, inherit bool) (Entry, error)
func (s *Service) Revoke(ctx context.Context, actor directory.Actor, entryID uuid.UUID) error
```

**The grant rule.** Adding an entry "P holds X on T" needs the granting user to hold, on T:

- `acl`, and
- X itself (or something implying it),

and `read` on P. So `acl` alone cannot hand out `admin`: this closes sso's escalation hole, where a delegate
with ACL-editing rights granted themselves full control. Example, with `erin` holding `acl` recursively on
`/apps`:

| erin grants … | erin holds on target | result |
|---|---|---|
| `read` on `/apps/tools` to `wiki-editors` | `acl` (implies `read`) | allowed, if she can read `wiki-editors` |
| `admin` on `/apps` to her own group | `acl` only | refused |
| `acl` on `/apps/tools` to `frank` | `acl` | allowed: she can pass on what she has |

**Recursive entries need recursive holding.** The plain rule is not enough for a recursive grant, because a
recursive entry on T hands out X on everything *below* T too. Take `erin2`, who holds `acl` and `admin` on
the folder `/apps` through **non-recursive** entries. By Decision 1's vocabulary those cover the folder object
`apps` itself (its name, creating things directly in it), and nothing below it. If the plain rule applied,
she could grant herself `admin` on `/apps`, recursive, and would then hold `admin`, `credentials` included,
on every user under `/apps`: an account takeover of the whole subtree from rights on one folder object.

So a user holds X on T **recursively** when an entry for one of their principals grants X (or something
implying it), **is recursive**, and targets T itself or a folder above it. In the check's terms (Decision 4)
the path condition is `inherit = true AND target_path IN (:ancestors + :path)` instead of `target_path =
:path OR (inherit = true AND target_path IN (:ancestors))`; the same internal `holds` function takes a
`recursiveOnly` flag. Every write that creates, removes or changes the subtree part of an entry needs `acl`
and X held recursively on T:

| write | needs on T |
|---|---|
| grant a new non-recursive entry | `acl` + X (plain check) |
| grant a new recursive entry | `acl` + X, both held recursively |
| re-grant that flips `inherit` false → true (widens to the subtree) | `acl` + X, held recursively |
| re-grant that flips `inherit` true → false (strips the subtree part) | `acl` + X, held recursively |
| revoke a non-recursive entry | `acl` + X (plain check) |
| revoke a recursive entry | `acl` + X, held recursively |

`read` on P is required for every grant, as above. Worked through: `erin2` (non-recursive `acl` + `admin` on
`apps`) may grant `read` on `apps` non-recursively to a group she can read; she may not grant recursive
`admin` on `apps` to anyone, herself included; and she may not revoke, or downgrade to non-recursive, the
recursive `admin` entry a root administrator gave `wiki-admins` on `/apps`, which would strip their rights
across the subtree. A root administrator (recursive `admin` on `/`) passes every row, because their entry is
recursive and targets an ancestor of every T.

The principal must be readable so that nobody can reference objects outside their part of the directory.

**Revoking** needs `acl` and the entry's permission on the entry's target (held recursively for a recursive
entry, per the table): you can remove exactly the entries you could have created on that target. Without
the permission half, erin above could delete the `admin` entry a root administrator gave `wiki-admins` on
`/apps/wiki`: no escalation, but destructive. The principal need not be readable to revoke.

**Shape rules.** `inherit` on a target that is not a folder is refused (`*directory.InvalidError{Field:
"inherit"}`): nothing sits below a user or group, and a stored recursive flag there would only confuse the
Access tab. An unknown permission is refused the same way (`Field: "permission"`). A refused rule is the new
`access.ErrForbidden`. `actor` must be a user (`directory.System` has no principal set and gets
`ErrForbidden`); the bootstrap grant does not go through `Grant` (Decision 9).

**Missing and unreadable look the same.** A target or principal that does not exist gives `ErrForbidden`,
exactly like one that exists but that the actor may not use (no `acl` + X on the target, no `read` on the
principal). Otherwise `Grant` would be an existence oracle: anyone holding `acl` anywhere could tell, from
`ErrNotFound` versus `ErrForbidden`, whether an arbitrary id is a user, group or folder somewhere in the
directory. The order of checks follows from it: the target is located, and if it is missing the actor
holds nothing on it, so the answer is `ErrForbidden` before the principal is even looked at. `Revoke` with
an entry id that does not exist gives `directory.ErrNotFound`: entry ids are learned only from `Entries`,
which `admin-api` shows only to holders of `acl`, and an entry id says nothing about which objects exist.

**Same triple again.** If `(target, principal, permission)` already has an entry: with the same `inherit`
nothing changes and no event is written (the plain grant rule is still checked, so a no-op cannot probe);
with the other, the row's `inherit` and `updated_at` change, the recursive rule of the table above applies,
and the event records `{"inherit": [old, new]}`. This is an insert-or-update done as read-then-write under
the tree lock, because upserts differ per dialect (README). The unique key backstops it.

**Transaction.** Both take `directory.LockTree(tx)` (today's unexported `lockTree`, exported) as their first
statement, then do every read, check and write inside it. The lock is what makes the entry's stored
`target_path` trustworthy: a concurrent folder move holds the same lock, so a grant either sees the tree
before the move (and its new row is rewritten by the move, which runs after) or after it.

**Fresh principals for grant and revoke.** `Can` and `Effective` use the 5-second cache (Decision 3);
`Grant` and `Revoke` do not. They compute the actor's principal set inside the transaction, after taking the
tree lock, and neither read nor fill the cache. The reason is what a stale set could do here: a user removed
from `admins` (or whose membership just expired) keeps `admin` everywhere for up to 5 seconds under the
cache, and within that window could grant themselves a direct, permanent `admin` entry. That would turn 5
seconds of stale rights into permanent ones, and defeat the advice to express time-limited access through
membership expiry (Decision 1). Grants are rare administrative writes, so one uncached `GroupsOf` plus the
folder query each is cheap.

*Rejected:*

- *`acl` alone suffices to grant anything* (sso). The escalation hole above.
- *Requiring `admin` to grant.* Defeats delegation: a team lead with `acl` + `members` on their groups could
  not let a deputy manage members.
- *Revoke with `acl` only.* Destructive, as shown.
- *The plain check for recursive grants* (a non-recursive entry on T counts). The escalation shown under
  "Recursive entries need recursive holding": rights on one folder object would become rights on its
  subtree.
- *Treating a re-grant with `inherit` false as harmless.* It removes the subtree part of a recursive entry,
  which is a revoke in effect, so it is gated like one.
- *`ErrNotFound` for a missing principal or target.* Simpler for callers, but the existence oracle above.
- *Replacing an entry on a re-grant by delete and insert.* A new id each time, and two events for one
  change.

### 8. Audit

Grant and revoke write `acl.grant` / `acl.revoke` into `audit_events` through `directory`'s helper, in the
same transaction. Target is the target object (so the event shows on its Audit tab), `related_id` is the
principal (so it shows on the principal's too), and the detail names everything an auditor needs after
either object is gone:

```json
{"entry": "0193…", "permission": "read", "inherit": true,
 "principal": {"id": "0193…", "kind": "folder", "name": "staff"}, "target": {"id": "0193…", "name": "apps"}}
```

`directory.Service.Record(tx, actor, action, target, kind, detail)` gains a `related *uuid.UUID` parameter
for that; its three callers in `internal/auth` pass `nil`. Names come from `Locate`.

### 9. Keeping entries in step with the directory: three hooks

`directory` must not import `access` (`access` imports `directory`), so `directory.Service` gets one field
that `access.New` fills, like `EndSessions` filled by `auth.New`:

```go
// ACL, set by access.New, keeps ACL entries in step with directory writes, inside their transaction.
// Unset (directory's own tests), the writes leave ACL entries alone.
ACL struct {
	Moved        func(tx *gorm.DB, oldPath, newPath string) error
	Deleted      func(tx *gorm.DB, id uuid.UUID) (int64, error)
	Bootstrapped func(tx *gorm.DB, groupID uuid.UUID) error
}
```

- **`Moved`** is called by `moveFolder` with the folder's old path and new prefix, and by `moveLeaf` with
  the user's or group's old and new path (`LeafPath(from.Path, id)` → `LeafPath(to.Path, id)`). It reads the
  entries `WHERE target_path LIKE :old%` (the parameter bound, as `moveFolder` does for folders; paths
  contain no `LIKE` wildcard) and updates each by id with `new + rest`. One function covers both kinds,
  because a leaf's path has nothing below it. Moving engineering under apps:

  | entry | `target_path` before | after |
  |---|---|---|
  | carol, credentials | `/R/S/E/` | `/R/P/E/` |
  | someone on alice | `/R/S/E/A/` | `/R/P/E/A/` |

  Without this, carol's grant would keep pointing at `/R/S/E/`, a path no object has any more, and she would
  silently lose her rights (sso's bug); worse, nothing would show it.
- **`Deleted`** is called by `DeleteFolder`, `DeleteUser` and `DeleteGroup` with the object's id, and
  deletes `WHERE target_id = :id OR principal_id = :id`. The count goes into the delete's audit detail as
  `acl_entries_removed`, next to the existing `memberships_removed`. `DeleteUser` and `DeleteGroup` now take
  the tree lock first (today only folder delete does), so a grant naming the object cannot commit after the
  delete has removed its entries. A deleted folder is always empty, so only its own entries go.
- **`Bootstrapped`**: Decision 10.

All three run inside the directory write's transaction: a move whose ACL rewrite fails rolls back
entirely.

*Rejected:*

- *`directory` writing `acl_entries` itself.* It would spread one table's rules over two packages.
- *Rewriting on read* (resolving `target_id` to a current path at check time). Every check would need the
  target's path anyway, but every *ancestor* entry would need its own lookup, and the single-query check is
  gone.
- *Leaving entries of deleted objects in place* ("UUIDs are never reused, so they are harmless"). They are
  harmless to the check but show as ghosts in `Entries`, and the delete's audit event would not say what
  access went with the object.

### 10. Bootstrap grant

`Bootstrap` calls `ACL.Bootstrapped(tx, g.ID)` after creating the membership and before recording
`directory.bootstrap`. The hook ensures the entry `(target root, inherit, principal group admins, admin)`:
inserts it if missing, sets `inherit` if a non-recursive one exists, and records an `acl.grant` event as
`directory.System`. It uses the same internal insert-or-update as `Grant`, minus the rule check (the system
holds no principal set and needs none).

It runs only when `Bootstrap` creates the user, which is only on an empty directory: never on a later start,
and never by looking `admins` up by name (that is `directory`'s Decision 9: the group then called `admins`
might be anyone's). After it, the dev stack's `admin` (`IDP_BOOTSTRAP_ADMIN_USERNAME=admin` in
`development/docker-compose.yml`) holds every permission everywhere:
`Can(admin, credentials, alice)` is true through `(admins → admin on /R/, inherit)`.

### 11. Package and wiring

```
backend/internal/access/
  permission.go       Permission, implies, closure/implying, Set, Parse
  access.go           Service, New (installs the hooks), Entry, Applied, ErrForbidden, prefixes
  principals.go       principal expansion and the 5-second cache
  check.go            Can, Effective, Entries, CanUpdateUser (the self rule)
  grant.go            Grant, Revoke, the insert-or-update, the hook bodies
  permission_test.go  closure and implying; prefixes
  store_test.go       dbtest.Each: check, effective, self rule, grant rule, move, delete, bootstrap
```

`New(gdb *gorm.DB, dir *directory.Service) *Service`. In `cmd/idp/main.go` it is built right after
`directory.New` and **before** `dir.Bootstrap`, or the bootstrap would run without its hook. Until
`admin-api` uses the service, `main` keeps it in a variable passed nowhere (`_ = access.New(gdb, dir)` with
a comment), which is enough to install the hooks.

Changes in `internal/directory`, all small: `LockTree` exported; `Object`, `Locate`, `LeafPath` added; the
`ACL` hooks field and its three call sites; the tree lock in `DeleteUser` and `DeleteGroup`; `Record` with
`related`.

*Deviation found during implementation:* `directory.Service.GroupsOf` runs on the service's own connection
pool, not inside a caller's transaction, so `Grant` and `Revoke` could not compute the actor's groups "inside
the transaction, after taking the tree lock" (Decision 7) with it; on a pool of one connection it would even
wait on itself. `directory` therefore also exports `GroupsOfTx(tx, memberID, now)`, the same walk on a given
transaction, and `GroupsOf` is now a one-line wrapper around it. The principal expansion uses `GroupsOfTx`
everywhere (on the plain pool for the cached path), so there is still one expansion function.

## Risks / Trade-offs

- **Hooks unset means silent drift.** A `directory.Service` used without `access.New` moves objects without
  rewriting entries. → `main` is the only production constructor and wires it before anything else runs;
  `access`'s store tests drive moves and deletes through the directory service with the hooks installed.
- **Folder principals reach group members.** A group placed in `/apps/wiki/roles` gives its members every
  right granted to the folder `roles` or its ancestors as principal. So `create` on a folder that is a
  principal somewhere, or `admin` on a group plus `create` in such a folder (a move), is a way to hand
  rights on.
  → It is the proposal's rule and the reason folder principals are useful; the Access tab (`Entries`) shows
  every entry on an object, and operators should keep principal folders and target folders apart. The same
  holds for `members` on a group that holds `admin` somewhere: it is effectively `admin`. That is inherent in
  group grants, in any ACL system.
- **5-second staleness** for membership and tree changes. → Accepted for checks (Decision 3); ACL entries
  themselves apply at once, and `Grant`/`Revoke` compute the actor's principals fresh (Decision 7), so stale
  rights cannot be turned into permanent entries.
- **`write` + `credentials` on a user is a takeover of that user.** A delegated administrator of
  `/staff/engineering` with recursive `admin` there can change the email of, and reset the password of, any
  user in that folder; if a member of `admins` sits there, that delegate becomes a root administrator. →
  Decided as the permissions' meaning (Decision 2); operators keep privileged users out of delegated
  folders, and the bootstrap places the first administrator in the root.
- **Moves change rights.** A moved object comes under the entries of its new ancestors. A move rule of
  `delete` + `create` would let `delete` on an object become `admin` on it. → Moves need `admin` on the
  moved object (recursively for a folder) plus `create` on the destination (Decision 2).
- **No foreign keys** on `acl_entries`. → Deletes clean up under the tree lock; a grant checks both objects
  exist under the same lock.
- **Large principal sets.** A user in 300 groups sends ~300 ids per check. → Well below every parameter
  limit; `Effective` chunks the paths, not the principals.
- **The tree lock serialises grants with every create, move and delete.** → ACL writes are rare
  administrative actions; the lock is held for a few statements.

## Migration Plan

- `00004_access_control.sql` creates an empty table; nothing else in the schema changes, and the parity test
  (`go test ./migrations/`) requires the file in all three directories.
- The project is unreleased. A development database created before this change has a bootstrap `admin` and
  an `admins` group but no grant, because the bootstrap ran before the hook existed. `development/dev reset`
  followed by `dev up` recreates it with the grant. This is noted in the task list, not handled in code.

*Rejected:* a migration that inserts the grant for an existing root `admins` group. It would need a UUID
generated in SQL (dialect-specific) and would look the group up by name, which `directory`'s Decision 9
forbids; and there is no installation to migrate.

## Open Questions

None.
