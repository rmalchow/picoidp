## Context

### Words used below

- **Entry**: one row of `acl_entries` (`backend/internal/access/access.go`, type `Entry`): `principal_id`
  (a user, group or folder), `permission` (one of eight), `target_id` and `target_path` (the target's
  path, rewritten when the target moves), `inherit` (true for a *recursive* entry: the target folder and
  everything below it).
- **Path**: the materialized path of a directory object, ids from the root folder down, each followed by
  `/`. The root folder is `/00000000-0000-0000-0000-000000000001/` (`directory.RootID`); a folder
  `staff` in it is `/<root>/<staff>/`; a user, group or client gets its folder's path plus its own id
  (`directory.LeafPath`): alice in `staff/engineering` is `/<root>/<staff>/<eng>/<alice>/`. "The folders
  above X" are exactly the strict prefixes of X's path that end in `/` (`access.prefixes`,
  `web.above`). "Below F" means "F's path is a strict prefix of its path". In the API the root folder is
  named `/`; the admin app calls it "Directory".
- **Principal set**: everything an entry may name in order to reach a user: the user, its groups, and
  every folder on the path of the user and of each of those groups (`access.expand`, cached per user for
  5 seconds; flat after `flat-groups`).
- **Implied permissions**: `implies` in `backend/internal/access/permission.go`. Every permission's
  closure contains `read` (`write`, `members`, `create`, `credentials`, `acl` → `read`; `delete` →
  `write` → `read`; `admin` → all). Consequence used throughout: *any* entry on an object, of any
  permission, makes the object readable. "Readable" below means "the user holds `read`".
- **Effective permissions**: `access.(*Service).Effective(ctx, userID, paths)` returns, per path, the set
  of permissions held there. Every admin API answer uses it: `target()` (the 404-or-not decision for the
  object in the URL), `readable()` (filters folder listings and search results), `objectAnswer()`
  (which folders above an object, and above each client principal, are shown), `adminSession()` (the
  roots' permissions).
- **Per-object check**: `access.(*Service).Can(ctx, userID, p, targetID)` → `holds(tx, principals, p,
  path, recursiveOnly)`, one `SELECT count(*) … LIMIT 1`. Used for objects named in a body or query
  parameter (`web.usable`: a member to add, a client principal, `?user=` of `/effective`, the object of
  the audit filter) and by the grant rule (`read` on the principal, `grant.go:67`).
- **Roots**: `access.(*Service).Roots`: the targets of the caller's entries that do not lie below the
  target of a recursive one. `GET /api/session` returns them; the admin app starts its tree there; the
  profile app shows the "Administration" link when there is at least one (`web/me.go`).

### The dev data used in the examples

From `admin-ux`'s seed (design Decision 16 there), which `development/dev seed` will create. Only the
parts that matter here:

```
/ (root)                         e2e-admin (user), admins (group), wiki, crm (clients)
├── staff                        oncall, wiki-editors (groups)
│   ├── engineering              alice, bob, frank, grace, heidi, ivan, judy, mallory; engineering, eng-admins (groups)
│   ├── sales                    carol, dave, erin, niaj, olivia; sales (group)
│   ├── support                  peggy, rupert, sybil, trent; support (group)
│   ├── hr                       uma, victor; hr (group)
│   └── finance                  walter, xena; finance (group)
└── contractors                  yusuf, zoe, quentin
```

| Principal | Permission | Target | Recursive |
|---|---|---|---|
| group `engineering` | `read` | `staff/engineering` | yes |
| group `eng-admins` | `write`, `credentials` | `staff/engineering` | yes |
| ivan | `members` | groups `engineering`, `eng-admins` | no |
| group `support` | `credentials` | `staff` | yes |
| uma | `write` | `staff` | yes |
| walter | `read` | `/` | yes |
| group `admins` | `admin` | `/` | yes |

bob is a member of `engineering` and `eng-admins`; his principal set is `{bob, engineering, eng-admins,
/, staff, staff/engineering}`. The entries of that set: three, all targeting `/<root>/<staff>/<eng>/`,
all recursive.

### Where `read` is decided today

| Code | What it decides | Changes here |
|---|---|---|
| `access/check.go` `holds` | per-object check, all permissions | yes, for `read` (Decision 3) |
| `access/check.go` `Effective` | batched effective permissions | yes (Decision 3) |
| `access/check.go` `Entries`, `admin.go` `EntriesFor` | entries applying to an object | no (Decision 4) |
| `access/admin.go` `Roots` | where the caller's delegation starts | no (Decision 6) |
| `access/admin.go` `CanRecursively`, `CanMove` | "held recursively" | no: upward read is never recursive |
| `web/admin.go` `target`, `readable`, `objectAnswer` | 404, listing filter, paths | no code change; behaviour follows `Effective` |
| `web/admin_objects.go` `adminSession` | roots | adds `path` (Decision 6) |
| `web/admin_acl.go` `effective` | "why may this user" | adds `read_from_below` (Decision 4) |
| `web/admin_objects.go` audit (`usable(…, Read, object)`, per-event `Effective`) | audit filter | no code change; follows |

No SQL "read scope" exists yet: folder listings load a folder's children and `readable()` drops those
without `read`; search loads up to 200 matches per kind and does the same. `admin-ux` introduces an SQL
scope later (see Dependents).

## Goals / Non-Goals

**Goals**

- Specify the owner's decision precisely: which permission extends, how far, to what.
- Keep every folder listing and search result filtered per object, so that upward read reveals the
  folders on the way and nothing beside them.
- Explain upward read where the admin app explains permissions ("Check a user"), without inventing an
  entry that does not exist.
- One rule, implemented twice (per-object and batched) with a test that they agree, at a cost of at most
  one indexed query more per `Effective` call, and only when a requested object is still unreadable after
  the existing query. A request may call `Effective` more than once: `GET /api/objects/<staff>` runs
  `target()` (is `staff` readable at all?) and then `objectAnswer()` (permissions on `staff` and on the
  folders above it), so for bob it pays the extra query twice; an audit request runs `Can` and then a
  per-event `Effective`. That is accepted (see Decision 3, *Rejected: a request-scoped memo*).

**Non-Goals**

- No new permission (no "traverse" or "list"), no new table, no migration, no setting, no endpoint.
- No change to `roots` as a concept, to the profile app, or to OIDC.
- No change to what any permission other than `read` allows.

## Decisions

### 1. The rule: `read` extends to every folder above, and nothing else does

**Rule.** A user holds `read` on a folder F also when they hold `read` on any object below F. Since
`read` on F is itself `read` on an object below every folder above F, this reaches every folder up to
the root.

What it grants, concretely, with bob:

| Request by bob | Before | After |
|---|---|---|
| `GET /api/objects/<staff>` | 404 | 200, `permissions: ["read"]` |
| `GET /api/objects/<root>` | 404 | 200, `permissions: ["read"]` |
| `GET /api/objects/<alice>` `path` | `[engineering]` | `[/, staff, engineering]` |
| `GET /api/folders/<root>/children` | 404 | `[staff]` |
| `GET /api/folders/<staff>/children` | 404 | `[engineering]` |
| `GET /api/folders/<staff/sales>/children` | 404 | 404 (nothing of bob's lies below `sales`) |
| `GET /api/objects/<wiki-editors>` (group in `staff`) | 404 | 404 (a group is never "above" anything) |
| `GET /api/search?q=sta` | nothing | the folder `staff` |
| `PATCH /api/objects/<staff>` | 404 | 403 (`read` only) |
| `GET /api/audit?object=<staff>` | 403 | `staff`'s own events (rename …); events targeting `sales` etc. stay hidden by the per-event rule |

What it does **not** grant:

- **No other permission.** bob holds `write` on everything in `staff/engineering`; he does not hold
  `write` on `staff`. `credentials`, `acl`, `admin`, … never extend upwards.
- **Not recursively.** Upward read on `staff` is `read` on the folder `staff`, not on what is in it.
  `staff/sales` and the groups `oncall` and `wiki-editors` that lie directly in `staff` stay unreadable,
  because nothing of bob's lies below *them*.
- **Not across.** Siblings and their contents (`contractors`, `staff/hr`) stay as they were.

**Folder contents stay filtered.** Every listing already filters per object: `children` (folder
listing) and `search` both pass their rows through `readable()`, which keeps a row only when
`Effective` gives `read` on *that row's* path. No listing derives its contents from `read` on the
folder: the folder's `read` only decides whether the listing is answered at all (`target()`: 404 or
not). So with this change bob's listing of `staff` contains exactly the children of `staff` that are
readable to him by the new rule: `engineering` (readable directly) — nothing else. The same holds for the
other places that list objects: a group's members (`read` on the group, shows members as relations —
`staff` is no group), a client's principals (shown on `read` on the client, located only when readable),
the ACL listing (needs `acl`, which never extends upwards). Checked in `web/admin.go`,
`web/admin_objects.go`, `web/admin_members.go`, `web/admin_acl.go`.

A pleasant side effect: a folder readable only through upward read is **never empty** in a listing: the
child on the way down to the readable object is always readable too (it is either that object or a folder
above it). `admin-ux`'s "This folder is empty." cannot be shown for it.

*Rejected:* **every permission extends upwards**. bob would hold `write` and `credentials` on `staff` and
on the root folder: renaming the root, resetting… nothing (credentials on a folder do nothing), but
`write` on folders he was never given. Far beyond "seeing where I am".

*Rejected:* **upward read includes listing everything in the folder** (read on `staff` showing `sales`,
`hr`, `finance`, `oncall`, `wiki-editors`). That is a recursive-ish "list" right: bob would learn the
whole structure of `staff` and, through the root, the whole top level. The owner's reading is the
narrow one; listings stay per object.

*Rejected:* **a separate permission ("traverse"/"list")** granted automatically above every entry.
Same visible result for folders, but a ninth permission every check, the grant form and the
implication table would have to know, and that nobody could grant or revoke meaningfully. The owner
said "READ".

*Rejected:* **names only, no read** (keep `staff` unreadable but name it in alice's `path`). That was the
pre-decision state's "…" workaround in another form; it leaves the tree broken (no node `staff` to
expand) and makes "the readable folders above" a special case in three places.

*Rejected:* **opt-in per entry** (a flag "and show the way up"). A flag on every entry, a migration, a
grant-form checkbox, for a behaviour the owner wants always.

### 2. The equivalent rule the code evaluates

The rule in Decision 1 is about readable objects below F, and "readable" itself depends on entries above
those objects. Evaluated literally, that is a search through the subtree. It collapses to a condition on
the caller's entries alone:

> F is readable ⇔ an entry of one of the user's principals targets F itself, or targets an object below
> F, or is recursive and targets a folder above F.

Why: let X below F be readable through entry *e*. Either *e* targets X — then *e* targets an object below
F; or *e* is recursive on a folder A above X. A lies on X's path, so A is above F, equal to F, or below
F: above or equal means F is readable through *e* by the old rule; below means *e* targets an object
below F. Conversely, an entry targeting F or below makes its target readable, and F lies above it. No
permission filter is needed, because every permission implies `read`.

The first two cases merge into one string test: **an entry's `target_path` starts with F's path**. That
also works for any object, not only folders: nothing lies below a user, group or client, so for those the
prefix test matches only their own path and the rule is the old one. The code never needs to know the
object's kind.

Worked with bob: his entries' target paths are `{/<root>/<staff>/<eng>/}`.

| Object | Path | Old rule | Prefix of a target path? | Readable |
|---|---|---|---|---|
| root | `/<root>/` | no | yes | yes |
| `staff` | `/<root>/<staff>/` | no | yes | yes |
| `staff/engineering` | `/<root>/<staff>/<eng>/` | yes (recursive entry on it) | yes | yes |
| alice | `/<root>/<staff>/<eng>/<alice>/` | yes (recursive above) | no | yes |
| `staff/sales` | `/<root>/<staff>/<sales>/` | no | no | no |
| group `oncall` | `/<root>/<staff>/<oncall>/` | no | no | no |
| `contractors` | `/<root>/<contractors>/` | no | no | no |

### 3. Implementation in `backend/internal/access/check.go`

**Per-object check, `holds`.** For `p == Read` and not `recursiveOnly`, the target-path condition
becomes "starts with the path, or recursive on an ancestor":

```go
case p == Read && !recursiveOnly:
	q = q.Where("(target_path LIKE ? OR (inherit = ? AND target_path IN ?))", path+"%", true, anc)
	// the root has no ancestors: q.Where("target_path LIKE ?", path+"%")
```

The `permission IN implying(read)` filter stays (it lists all eight; harmless). For bob checking `staff`:

```sql
SELECT count(*) FROM acl_entries
 WHERE principal_id IN ('<bob>','<engineering>','<eng-admins>','<root>','<staff>','<eng>')
   AND permission IN ('read','write','members','create','delete','credentials','acl','admin')
   AND (target_path LIKE '/<root>/<staff>/%' OR (inherit = TRUE AND target_path IN ('/<root>/')))
 LIMIT 1
```

Paths contain only lowercase hex digits, `-` and `/`, so the pattern needs no escaping and SQLite's
case-insensitive `LIKE` cannot match anything a case-sensitive one would not. The same `target_path LIKE
'<path>%'` form already rewrites paths on a move (`grant.go`, `moved`). Cost on the three dialects: the
row set is narrowed by `principal_id IN (…)` through `acl_entries_principal` first (a user's principal
set is a handful of ids, each with few entries); the `LIKE` is then a filter on those rows. It could use
`acl_entries_path` as a range scan on MariaDB (`utf8mb4_nopad_bin`) and not on SQLite (case-insensitive
`LIKE`) or PostgreSQL with a non-C collation, but it does not need to. One query, as today.

**Batched, `Effective`.** The existing query (entries of the principals whose `target_path` is one of the
requested paths or their ancestors, in chunks of 500) stays. After it, the paths whose set still lacks
`read` are collected; if there are none, nothing more happens (an administrator with `admin` on the root
never pays). Otherwise one more query:

```sql
SELECT DISTINCT target_path FROM acl_entries WHERE principal_id IN (…)
```

and, in Go, the set `up` of every strict prefix of every returned path (the folders above the caller's
targets); each still-unreadable requested path that is in `up` gets `read`. For bob listing the root:
requested paths `staff`, `contractors`, `e2e-admin`, `admins`, `wiki`, `crm`; the first query finds
nothing on them or on the root; the second returns `{/<root>/<staff>/<eng>/}`, so `up =
{/<root>/, /<root>/<staff>/}`, and `staff` gets `read`. `readable()` keeps `staff` alone.

Why "all target paths" and not one `LIKE` per requested path: a listing asks about up to a few hundred
paths; one `LIKE` each (or a correlated `EXISTS` against `folders`, which needs a dialect-specific string
concatenation: `||` versus `CONCAT`) is more SQL for the same answer. The returned rows are the
*distinct targets* of the caller's entries, typically a handful; `Roots` already runs the same query on
every session load. The worst case is a principal holding entries on thousands of single objects (a
script granting `credentials` per user): thousands of short strings per request, only when some
requested object is not readable otherwise. Acceptable at this idp's size; recorded under Risks.

*Rejected:* **a stored table of "readable folders" per principal**, maintained on grant, revoke, move and
delete. A new table and four maintenance paths for a query that costs one index lookup.
*Rejected:* **caching the `up` set** with the principal set (5 s). ACL changes take effect at once
(access-control "Principals"), and a revoked entry would keep its upward read for up to 5 seconds.
*Rejected:* **a request-scoped memo of `up`** (computed once per HTTP request and handed to every
`Effective` call of that request). It would save the second extra query on `GET /api/objects/<staff>`
for bob, but needs a value threaded through `context.Context` or every handler, for a query that reads a
handful of rows through an index. Revisit if a profile ever shows it.

**Consistency.** `holds` and `Effective` encode the same rule in two forms (SQL `LIKE` and Go prefix
set). A store test on all three dialects compares them: for each of several users (an administrator, a
delegated one, one with a single non-recursive entry on a group, one without entries) and every object
of a small tree, `Can(read)` equals `Effective(…)[path].Has(read)`.

### 4. Effective permissions and their explanation

`read` from below is held, so it is part of the effective permissions: `Effective` reports it, every
object in a response carries it in `permissions`, and the app shows `staff` to bob with `read`. That is
access-control "Effective permissions" unchanged in wording ("decided by the same rule as the permission
check"); the delta adds a scenario.

**Applicable entries** (access-control) are the entries targeting the object or recursively a folder
above it — the ones that can be revoked *on this object*. An entry targeting `staff/engineering` does
not apply to `staff`; listing it in `staff`'s Access section would offer revoking `eng-admins`' rights on
`engineering` from the page of `staff`. So the applicable entries stay as they are, and the delta says
so explicitly.

**The explanation.** `GET /api/objects/{id}/effective?user=` answers "which permissions, and which
entries give them". For bob on `staff` it would now answer `read` with no entry, which reads like a bug.
It gains one field:

```json
GET /api/objects/<staff>/effective?user=<bob>
{"permissions": ["read"], "entries": [], "read_from_below": true}
```

`read_from_below` is true exactly when `read` is among the permissions and none of the listed entries
gives it. Since every permission's closure contains `read` ("Implied permissions" above), *any* listed
entry gives `read`, so the condition is simply "`read` held and no entry listed": `perms.Has(Read) &&
len(entries) == 0`. Computed in the handler from what it already has; no query, and no closure helper
exported from `access`. When an applying entry gives `read` as well (walter, `read` on the root, asking
about `staff`), it is false: the entries explain everything. The app words it as "read — because
`<user>` holds access to objects inside this folder".

*Rejected:* **listing the entries below** ("read through `eng-admins`' `write` on `engineering`"). The
asker needs `acl` on the object and `read` on the user, nothing below it: with `acl` on `staff` alone
(non-recursive), the entries below name targets the asker cannot read. And for the root folder it is
every entry the user has. A boolean discloses only what the `read` in `permissions` already discloses.
*Rejected:* **naming one object below** ("through alice"). Same disclosure problem, and the choice of
"one" is arbitrary. *Rejected:* **a synthetic entry** (`{"permission": "read", "recursive": false,
"target": staff, "derived": true}`) in `entries`: entries have ids, can be revoked, and are rows in
`acl_entries`; a fake one would leak into every consumer of the shape.

### 5. Every place that requires `read` follows — including principals

The rule changes what `read` means, so every operation that requires `read` on some object now accepts a
folder above the caller's objects. Going through admin-api "Operation permissions":

| Operation | Requires | Effect of upward read |
|---|---|---|
| read an object, list a folder's children, audit events of an object | `read` on it | folders above: answered (listings filtered, Decision 1) |
| add a member | `read` on the member | none: members are users (`flat-groups`), never above anything |
| `effective?user=` | `read` on that user | none: a user is never above anything |
| grant an entry | `acl` + the permission on the target, `read` on the principal | a **folder above** may be named as principal |
| add a principal to a client | `write` on the client, `read` on the principal | a **folder above** may be admitted |

The last two are real widenings:

- Suppose the group `eng-admins` held `acl` and `admin` recursively on `staff/engineering` (in the seed
  it holds `write` and `credentials`). Before, bob could grant rights on `engineering` only to principals
  he could read — those in `engineering`. Now he can also grant them to the folder `staff` (every user in
  or below `staff`) or to the root folder (everybody). He hands out rights only on what he already
  administers (the grant rule's `acl` + permission on the target is unchanged), but to a wider audience.
  (The access-control Granting scenario says the same with `erin`, a name the spec uses for a delegate
  holding `acl`; it is not the seeded `erin` in `sales`.)
- **A client owner** holding only `write` on the client `wiki` (in the root folder) could admit nobody
  before (he could read no principal: `wiki` itself is a client and refused). Now he reads the root
  folder and can admit it: everybody may sign in to `wiki`. Admission controls who may *use* his
  client, not anyone's directory rights.

Both are accepted as consequences of the owner's "read is read": `read` on a principal was required so
that nobody names an object they cannot see (an existence oracle) — and the folders above are now
visible. The deltas pin both, so that nobody "fixes" them by accident: an access-control Granting scenario
(a folder above as principal) and an admin-api "Operation permissions" scenario (a `write`-only owner of
`wiki` admits the root folder);
`deployment/README.md`'s delegation advice gains one line on it.

*Rejected:* **two strengths of `read`** ("read held through an entry" for principals, "read including
upwards" for viewing). Every `read` check would have to pick one, the spec would need a second word for
`read`, and the grant form would offer folders the API then refuses. If the owner wants the widening
closed, the honest form is a separate rule ("a folder principal must be readable through an entry"),
not a second `read`; it is not proposed.

### 6. Session roots: unchanged in meaning, now with their path

`Roots` is computed from entries, not from readability, so upward read does not change it: bob's roots
stay `[engineering]`, carol's stay hers. If roots were recomputed as "the topmost readable objects",
every caller with any entry would have exactly one root, the root folder, and the Overview of `admin-ux`
(which lists each root with what the caller may do there) would say "Directory — read" for bob. Roots
stay "where your delegation starts".

What the app now needs is the root folder: the tree starts there (Decision 7). The session answer gains,
on each root, its `path` (the folders above it, from the root down, as `GET /api/objects/{id}` returns
it), complete by Decision 1:

```json
GET /api/session  (bob)
{"user": {…}, "profile_url": "…",
 "roots": [{"id": "<eng>", "kind": "folder", "name": "engineering", "permissions": ["credentials","read","write"],
            "path": [{"id": "00000000-0000-0000-0000-000000000001", "name": "/"}, {"id": "<staff>", "name": "staff"}], …}]}
```

The app's top node is `roots[0].path[0]`, or `roots[0]` itself when it is the root folder (its `path` is
the empty array `[]` — never `null` or absent, since the app reads `path[0]` — and its `folder_id`
null). `admin-ux`'s Overview chips need the same `path` for their location
line.

*Rejected:* **roots := `[root folder]`** for everyone with an entry (loses the delegation's starting
points, above). *Rejected:* **a root-id constant in the app** (what `admin-ux` had and dropped): the API
already knows the root; the constant is a second source. *Rejected:* **one extra request**
(`GET /api/objects/<first root>`) to learn the path: one round trip on every app load for three
references the session can carry. *Rejected:* **a separate `root` field** on the session: `path` on the
roots says the same and is the shape objects already have.

`profile`: `admin_url` is shown when `Roots` is non-empty; unchanged, no delta.

### 7. Admin app (today's app; `admin-ux` replaces it afterwards)

- `tree-store.ts`: `top` is the root folder as a `DirObject`, loaded with `GET /api/objects/<id>` once the
  session names it (Decision 6); a caller without roots has no tree. `reveal(obj)` expands along `obj.path`
  from its first element (the root folder) instead of from the first element that is a root. On load, the
  tree expands along the path to each root: bob sees `/ › staff › engineering` open, and nothing else under
  `/` or `staff`, because the listings show only what he can read.
- `app.ts` (the shell's tree, `<idp-tree [nodes]>`), `picker.ts`: render `[top]` instead of `roots()`. A folder only readable from below may be
  picked; an operation it cannot serve (move into it without `create`) is refused by the API, as today.
- `access.ts` "Check a user": when `read_from_below`, the line "read — because `<user>` holds access to
  objects inside this folder" follows the entries.
- `admin-api.ts`: `Session.roots` items gain `path?: Ref[]`; `Effective` gains `read_from_below:
  boolean`. Comments that say "the readable folders above" (`admin-api.ts`, `object-pane.ts`,
  `client-editor.ts`) say "the folders above": the list is now always complete.
- `start.ts` (cards per root; a single root opened directly): unchanged.

### 8. Tests

- `access/store_test.go` (all three dialects, `dbtest.Each`): a tree `/ › staff › {engineering › qa,
  sales}` with users and a group in each; a user `dora` whose only entry is a non-recursive `members` on a
  group `eng-admins` in `staff/engineering`; then
  - `Can(read)` true on `eng-admins`, `staff/engineering`, `staff`, `/`; false on `staff/sales`,
    `staff/engineering/qa`, alice, the group `engineering` next to `eng-admins`;
  - `Can(write | members | …)` on `staff`: false (only `read` extends);
  - `Effective` over every object equals `Can(read)` per object, for dora, a recursive delegate, an
    administrator and a user without entries (the consistency test of Decision 3); the fixture also has
    an entry whose principal is a **folder** (the root folder: everybody) and one whose target is a
    **client**, so both encodings run through the folder part of the principal set and through a leaf
    path;
  - **folder contents stay filtered**: `Effective` over the children of `staff/engineering` gives `read`
    on `eng-admins` only; over the children of `staff`, on `engineering` only;
  - revoking dora's entry removes `read` on `staff` at once (no cache);
  - a move: dora's target moved from `staff/engineering` to `staff/sales` → `staff/sales` readable,
    `staff/engineering` not;
  - `Roots` unchanged: dora's roots are `[eng-admins]`;
  - `Entries(staff)` does not contain dora's entry.
- `web/admin_test.go`: carol's existing expectations change (the root folder now 200 for her; alice's
  and `eng`'s paths complete); new: a delegate lists the root and a folder above and sees only the way
  down; `PATCH` on a folder above is 403; the session's roots carry `path`; `effective` has
  `read_from_below` true for the folder above and false where an entry gives `read`; granting on the
  delegated folder to the folder above as principal succeeds; admitting the root folder to a client with
  `write` only succeeds.
- `tree-store.spec.ts`: top node from the session's first root path; `reveal` from the root; `reveal`
  of the root folder itself (empty path: nothing to expand, the top stays selected).

## Dependents

`admin-ux` (`openspec/changes/admin-ux/`, archived after this change) already assumes complete paths,
the tree from the root and unchanged roots. What it must take from here:

- **Base text**: its deltas of admin-api "Operation permissions", "Browsing" and "ACLs over the API" and
  admin-ui "Directory browser", "Object editing" and "Client editor" must start from this change's text (`read_from_below` in the effective
  answer; the tree from the root; "the folders above it"). Its Access section's "permissions a chosen
  user holds … with the entries granting them" should say when `read` comes from below.
- **SQL read scope**: its `access.Scope(read)` / `directory.Find` (design Decision 5 there) lists
  `Prefixes` (recursive targets) and `IDs` (non-recursive targets). It must also admit the folders above
  every target (the `up` set of Decision 3, as folder ids or exact paths), or bob's Folders list, search
  and the Overview's folder count miss `/` and `staff`; its "`Find` against `Effective`" store test
  catches this. Users, groups and clients are never added by upward read.
- **Overview**: roots carry `path` now (Decision 6); bob's folder count becomes 3 (`/`, `staff`,
  `engineering`) rather than 1.
- **Disclosure risk "held through" an unreadable folder**: for folders above the requested object it is
  gone (they are readable); for a user's groups' folders it remains as `admin-ux` describes.

## Risks / Trade-offs

- [Upward read discloses structure] → the names, timestamps and own audit events of every folder above
  anything a user can read, and — through `read` on a folder in `/effective` answers — that a user holds
  something below it. A folder's own audit events include its `folder.move` events, whose `from` names the
  old parent, which the reader may not be able to read; that is the same class of disclosure as today's
  audit of any readable object that was moved. That is the owner's decision; siblings and contents stay hidden.
- [Wider principals for grants and client admission] (Decision 5) → accepted; documented in the
  delegation advice and pinned by a scenario.
- [Two encodings of one rule] → the consistency store test on all three dialects.
- [Cost of the second `Effective` query] → only when something requested is still unreadable; bounded by
  the distinct targets of the caller's entries; same query as `Roots`.
- [`read` on a folder now sometimes means "the way down" only] → an administrator seeing `staff` with
  `read` might expect to see everything in it. The listing shows what is readable, "Check a user" says
  "because … holds access to objects inside", and the grant form never offers anything on `read` alone.
- [`flat-groups` not yet archived] → this change's admin-ui deltas take `flat-groups`' text; archive it
  first.

## Migration Plan

None: no schema change. Deploying the new binary changes answers at once; rollback restores the old
answers. Upgrade note: "Every user who can read an object can now also read the folders above it (not
their other contents)."

## Implementation notes

- **Task 1.4, `Entries(staff)`.** Read as "does not contain dora's entry": the bootstrap entry of
  `admins` (recursive `admin` on the root folder) applies to every object, `staff` included, so the
  list is never empty. `EntriesFor(dora, staff)` is empty, as written.
- **Store-test fixture names.** The test builds on the package's existing fixture, which already has a
  group `sales` in `staff`; the sibling folder is therefore `staff/market` (user `mia`, group `mkt`),
  dora sits in `apps`, and the recursive delegate is `carol` (recursive `write` on `staff/eng`). The
  folder-principal/client-target entry is `read` on a client in `staff/eng/qa` granted to the root
  folder; the consistency check runs before and after it.
- **Handler tests** (`TestReadUpwardsAPI`) use carol as the delegate (recursive `write` on
  `staff/eng`), alice (recursive `acl` on `staff/eng`) for the grant to `staff`, and erin (`write`
  on a client in the root folder, nothing else) for admitting the root folder.
- **`TreeStore`.** `top` is set by a public `start(roots)`, which an `effect` on the session's roots
  calls; `nodes` (`[top]` or `[]`) is what `app.ts` and `picker.ts` render. The picker's own
  expansion state starts as a copy of the main tree's, so the way down to the caller's roots is
  open there too (before, the roots were the picker's top level).
- **Hand check (5.5).** `admin-ux`'s seed has not landed; the dev stack's existing data was used:
  bob, delegated through `eng-admins` (`write` + `credentials` recursively on `staff/engineering`).
  As bob the tree shows `/ › staff › engineering` and nothing else, `staff` opens with Attributes
  and Audit only (no Edit), its contents list `engineering` alone; as `e2e-admin`, "Check a user"
  on `staff` for bob says "bob holds read" and "read — because bob holds access to objects inside
  this folder".
