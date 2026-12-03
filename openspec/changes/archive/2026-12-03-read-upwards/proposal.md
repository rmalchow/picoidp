## Why

Today `read` stops where the ACL entries stop. A delegated administrator sees a cut-off directory:

- **bob** is a member of the group `eng-admins`, which holds `write` and `credentials` recursively on the
  folder `staff/engineering` (the dev seed of `admin-ux`; the group `engineering`, which bob is also in,
  holds `read` recursively there). bob can read `staff/engineering` and everything in it, and nothing
  else: `GET /api/objects/<staff>` answers 404, alice's `path` (the folders above her, as
  `GET /api/objects/{id}` returns them) is just `[engineering]`, and the admin app's tree starts at
  `engineering` as if it were the top of the directory. Nothing tells bob that `engineering` lies in
  `staff`, or that `staff` lies in the root folder.
- The same holds for an entry on a single object: **ivan** holds `members` on the group `eng-admins`
  (non-recursive, on the group alone). Without his membership in `engineering` he could open
  `eng-admins` but could not see which folder it lies in.
- The `admin-ux` change (archived after this one) had to invent a leading "…" in breadcrumbs and chips
  ("… › engineering") and a root-id constant in the app to detect a truncated path. Both are workarounds
  for this gap.

**Owner decision (fixed): "READ permissions always extend upwards."** Whoever can read an object can also
read every folder above it, up to the root folder. This change specifies that decision and works out
what follows from it.

A few words used throughout, explained once:

- **Entry**: one row of `acl_entries`: a *principal* (a user, group or folder: "who") holds one
  *permission* on a *target* (any directory object: "on what"), either on the target alone or, for a
  folder target, *recursively*: on the folder and everything below it.
- **Implied permissions**: every permission implies `read`. `write`, `members`, `create`, `credentials`
  and `acl` imply `read` directly, `delete` implies `write`, `admin` implies everything
  (access-control "Permissions"). So "the user holds `read` on X" is the same as "the user holds *any*
  permission on X".
- **Path**: each folder, user, group and client has a materialized path of ids from the root folder down,
  e.g. alice in `staff/engineering` is `/<root>/<staff>/<engineering>/<alice>/`. An entry stores its
  target's path as `target_path`. "Folders above X" are the strict prefixes of X's path.
- **Upward read** (new term): `read` on a folder held *only* because something below it is readable.
  It is not an entry and cannot be revoked as one; it disappears with the last entry below.

## What Changes

- **access-control, Permission check**: a user also holds `read` on every folder above an object they
  hold `read` on. Nothing else extends upwards: no other permission, and not "recursively" (upward read
  on `staff` does not make `staff/sales` readable). The rule "no object grants a permission implicitly"
  keeps this one exception.
- **What upward read reveals**: a folder above a readable object can be opened — its attributes (name,
  timestamps), its own path, its audit events under the existing audit rule — and used wherever an
  operation needs `read` on an object (as a principal of an ACL entry or of a client, see Design
  Decision 5). It does **not** reveal the folder's other contents: folder listings and search already
  filter per object on `read` (`readable()` in `backend/internal/web/admin.go`), and keep doing so. bob
  lists `staff` and sees `engineering` only, not `sales`, `support`, `hr`, `finance`, the groups
  `oncall` and `wiki-editors` that lie directly in `staff`.
- **access-control, Effective permissions and Applicable entries**: upward read is part of the effective
  permissions (bob's effective permissions on `staff` are `read`), and comes from no applicable entry:
  the entries applying to `staff` are unchanged.
- **admin-api**:
  - `GET /api/objects/{id}` returns the *complete* path of every object the caller can read (from the
    root folder), and a client's readable principals with their complete paths. An unreadable principal
    stays unlocated (named by id, kind and name only), as today.
  - `GET /api/objects/{id}/effective` gains `read_from_below`: true when the user holds `read` on the
    object but no listed entry gives it. That is the explanation of upward read ("bob may read `staff`
    because he holds access inside it").
  - `GET /api/session` roots are unchanged in meaning (the topmost targets of the caller's entries,
    "where the caller's delegation starts"), and each root now carries its path, so the app can show
    where it lies and start the tree at the root folder.
- **admin-ui**: the tree starts at the root folder for every caller with roots and opens along the path
  to each root; every readable object is shown with its complete location; "Check a user" says when
  `read` comes from below.
- **profile**: nothing. `admin_url` still depends on whether the caller's principals hold any entry
  (`Roots` non-empty), which upward read does not change.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `access-control`: Permission check (upward read), Effective permissions (scenario), Applicable entries
  (upward read comes from no entry), Granting (scenario: a folder above as principal).
- `admin-api`: Caller identity (roots carry their path), Operation permissions (scenario: a `write`-only
  client owner admits the root folder), Browsing (complete paths), ACLs over the API (`read_from_below`).
- `admin-ui`: Directory browser (tree from the root folder), Object editing ("Check a user" explains
  read from below), Client editor (scenario wording: the folders above a principal are complete).

## Impact

- **Backend**: `backend/internal/access/check.go` (`holds` for `read`, `Effective`), one new unexported
  helper (`prefixes` already exists; the `up` set is built inline); `backend/internal/web/admin_objects.go` (`adminSession` adds `path`), `admin_acl.go`
  (`read_from_below`). No migration, no new table, setting or endpoint; one query more per `Effective`
  call, only when a requested object is still unreadable after the existing query (Design Decision 3).
- **Frontend**: `frontend/projects/admin/src/app/tree-store.ts` (top node: the root folder; `reveal`
  from the root), `app.ts`/`picker.ts` (same top), `access.ts` ("Check a user"), `admin-api.ts`
  (types).
- **Tests**: existing handler tests that expect a folder above a delegation to answer 404 or a short
  `path` change (`backend/internal/web/admin_test.go`: "root for carol", alice's and `eng`'s path).
- **Docs**: `deployment/README.md` admin API paragraph and delegation advice.
- **Order**: after `flat-groups` (its access-control, admin-api and admin-ui deltas are the base where
  both touch a requirement: admin-ui "Directory browser" and "Object editing"), before `admin-ux`, which
  takes this change's text as base for admin-api "Operation permissions", "Browsing" and "ACLs over
  the API" and admin-ui "Directory browser", "Object editing" and "Client editor", and must include upward folders in its SQL read scope
  (Design, Dependents).
