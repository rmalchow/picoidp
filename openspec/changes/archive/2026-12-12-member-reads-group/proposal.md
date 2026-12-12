## Why

Today a user who is in a group cannot see that group anywhere in the admin app unless some ACL entry
says so. Membership and permission are two separate things in PicoIDP:

- **Membership** is a row in the `memberships` table: user `alice` is in group `eng-admins`, optionally
  until an expiry date. It decides what alice *counts as* when her permissions are decided (her
  *principals*, see below) and which group names appear in her ID tokens.
- **Permission** comes only from **ACL entries**: rows of `acl_entries`, each saying "this principal (a
  user, group or folder) holds this permission (`read`, `write`, `members`, …) on this target object,
  on the target alone or, for a folder, recursively on everything below it".

The access-control spec says it bluntly in Requirement "Permission check": *"Apart from that, no object,
the user itself included, SHALL grant any permission implicitly."* The "that" is the one existing
exception, **upward read**: whoever holds `read` on an object also holds `read` on every folder above
it, so they can navigate to it (change `read-upwards`, archived 2026-12-03).

So, with the dev data's shape:

```
/ (root folder)
└─ staff
   └─ engineering          users alice, bob, frank …; groups eng-admins, engineering, oncall …
```

alice is a member of `eng-admins` and holds no entry anywhere. Opening
`https://www.idp.acmealias.org/admin/objects/<eng-admins>` answers "not found" (the admin API answers
404 for an object the caller cannot read, exactly as for one that does not exist). Yet My profile's
**Groups** section already lists `eng-admins` for her *with its folders* "Directory › staff ›
engineering": the profile spec had to carve out a special case for that ("Membership alone SHALL list a
group with its folders"), because by the ACL rules she could not read those folders.

**Owner decision (fixed):** *being a member of a group gives `read` on that group.* The owner sees it as
the same rule as, or at least adjacent to, "any permission on an object grants `read` on its ancestors":
both are `read` a user holds without an entry, because of where they stand in the directory.

## What Changes

- **access-control, "Permission check"**: a user holds `read` on every group it is a current member of
  (the same memberships that make it count as the group under Requirement "Principals": not expired,
  changes picked up within 5 seconds). By the existing upward rule that also gives `read` on the folders
  above the group. Nothing else follows from membership: no other permission on the group, nothing on
  the group's other members, nothing on the other objects in those folders. "Apart from that" becomes
  "apart from these" (two stated exceptions).
- **access-control, "Effective permissions"** and **"Applicable entries"**: the effective-permission
  report and the listings of readable objects include the member's read (they already use the same rule
  as the check); the membership is **not** an ACL entry and is not listed as one.
- **admin-api, "ACLs over the API"**: `GET /api/objects/{id}/effective` gains `read_as_member`, true when
  the user reads the group as its current member; `read_from_below` is no longer set in that case.
- **admin-ui, "Access section"**: "Check a user" explains such a read as "read as a member of
  eng-admins", next to the existing "read from access to objects inside staff".
- **profile, "Own groups"**: the special case "Membership alone SHALL list a group with its folders" is
  dropped; the folders are now simply readable. The scenario "Folders of an unreadable group" is renamed
  and reworded: the group is no longer unreadable.
- **User docs** (`docs/users/permissions.md`, `docs/users/caveats-and-faq.md`) and **CHANGELOG.md**.

Not changing: no table, setting, endpoint or migration; the session's **roots** (where the admin app's
tree starts; only ACL entries make roots); audit events; statistics; OIDC claims (they already carry
the user's group names).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `access-control`: Permission check (membership gives `read` on the group), Effective permissions and
  Applicable entries (reported, not listed as an entry).
- `admin-api`: ACLs over the API (`read_as_member` in the effective-permissions answer).
- `admin-ui`: Access section ("Check a user" explains a read held as a member).
- `profile`: Own groups (no special case for the folders of a member's group).

## Impact

- Backend: `backend/internal/access` (principal set, the condition renderer, `ReadsAsMember`, roots),
  `backend/internal/web/admin_acl.go` (the effective answer). Both check paths, the per-object check and
  the SQL condition used by every listing, change together because both are rendered from one place.
- Frontend: `frontend/projects/admin/src/app/access.ts` and `admin-api.ts` (one line of explanation).
- Behaviour visible to users: every member of a group can open it in the admin app (by link or search)
  and see the folders above it. A delegated administrator who is also a member of groups outside their
  delegation now sees those groups in their lists and search.
