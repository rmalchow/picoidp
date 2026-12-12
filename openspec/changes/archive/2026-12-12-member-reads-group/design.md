## Context

### Words used below

- **Principal**: what a user *counts as* when its permissions are decided (access-control "Principals"):
  the user itself, every group it is a current member of, and every folder on the path of the user and of
  each of those groups. alice in `staff/engineering`, member of `eng-admins` (also in
  `staff/engineering`) and of `wiki-editors` (in `apps/wiki`), counts as: alice, `eng-admins`,
  `wiki-editors`, the root folder, `staff`, `staff/engineering`, `apps`, `apps/wiki`.
- **Current membership**: a row of `memberships` whose `expires_at` is empty or later than now. An
  expired row stays in the table (the admin app shows it as expired) but counts for nothing.
- **ACL entry**: a row of `acl_entries`: principal, permission, target, and `inherit` (recursive, folders
  only). The only source of permissions until now, apart from upward read.
- **Upward read**: `read` on a folder held only because the user reads something below it (change
  `read-upwards`). Not an entry; it disappears with the last thing below.
- **Member read** (new term): `read` on a group held only because the user is a current member of it.
  Not an entry either; it disappears with the membership.
- **Principal cache**: `access.Service` keeps each user's principal set for up to 5 seconds
  (`backend/internal/access/principals.go`, `cacheTTL`). That is why the spec says membership and tree
  changes affect decisions "within 5 seconds", while entry changes act at once (entries are read fresh on
  every decision).
- **The two check paths**: "may alice read X?" is asked in two shapes. (1) For one object: `Can`,
  `Effective`, the granting rule. (2) For a listing: every search, folder listing, count, the approvals
  queue — they add an SQL condition (`directory.Condition`) on the row alias `o` of `directory_objects`
  so that only readable rows come back. Both must give the same answer for the same object, or a list
  would show something that then answers 404, or hide something that opens fine.

### The worked example

```
/ (root folder)
└─ staff
   ├─ engineering               users alice, bob; groups eng-admins, oncall
   └─ sales                     group sales-team
```

- alice: member of `eng-admins` (no expiry). No ACL entry names her or anything she counts as.
- bob: was a member of `eng-admins` until yesterday (expired). No entry either.

| alice asks for … | before | after | why |
|---|---|---|---|
| `eng-admins` | 404 | `read` | member read |
| `staff/engineering`, `staff`, root folder | 404 | `read` | upward read from `eng-admins` |
| `oncall` (same folder) | 404 | 404 | membership says nothing about siblings |
| `bob` (same folder, also once in the group) | 404 | 404 | nothing on other members |
| `sales-team`, `staff/sales` | 404 | 404 | |
| `write`, `members`, … on `eng-admins` | no | no | only `read` |

Listing `staff` (the admin app's folder view, `GET /api/search?parent=<staff>`) gives alice exactly
`engineering`; listing `engineering` gives exactly `eng-admins`; searching groups gives exactly
`eng-admins`. bob gets 404 everywhere: an expired membership counts for nothing, as in "Principals".

If an administrator removes alice from `eng-admins`, her read on it and on `staff` disappears within 5
seconds, the same delay as every other effect of a membership change.

## Goals / Non-Goals

**Goals**

- One rule, stated in the access-control spec next to upward read, decided identically by both check
  paths and by the effective-permission report.
- Same membership source and timing as the principal set: what makes alice count as `eng-admins` is
  exactly what makes her read it.
- The admin app's "Check a user" explains the read, as it explains upward read today.
- No new table, setting, endpoint or migration.

**Non-Goals**

- Reading fellow members. A group's member list remains a *relation listing*: rows naming each member by
  id and kind only, unless the caller reads the member (admin-api "Visibility").
- Making the admin app a destination for every member (see Decision 4).
- Changing what OIDC clients receive: ID tokens and userinfo already carry the user's group names.

## Decisions

### 1. The rule: a current member holds `read` on its group, nothing more

Spec text (access-control "Permission check"): *"A user SHALL also hold `read`, without an entry, on every
group it counts as under Principals, and nothing else through that membership."* "Counts as under
Principals" is deliberate: it pins expiry ("Expired memberships SHALL NOT count") and timing ("within 5
seconds") to the existing requirement instead of restating them. The folders above follow from the
existing sentence about upward read, which applies to any `read`, however held. The closing sentence
becomes "Apart from **these**, no object … SHALL grant any permission implicitly": two named exceptions,
still no implicit permission on oneself (alice does not read her own user object through this).

### 2. Implementation: the member read is a synthetic non-recursive `read` grant, from the principal set

Before this change, both check paths already came from one place. `access.Grants` reads the entries of
the caller's principals once and renders, in Go, the condition "the caller holds p on o"
(`backend/internal/access/condition.go`, `Grants.Scoped`):

- recursive entry on folder at path X → `o.path >= X AND o.path < PathEnd(X)`;
- non-recursive entry on T → `o.id IN (…T…)`;
- for `read`, any entry on a target at path Y → also `o.id IN (folders strictly above Y)`.

The per-object check is the same condition with `o.id = X` added (`Service.holds`), and `Effective`
evaluates the same conditions in one `CASE WHEN` per permission. So both paths agree by construction.

The member read joins this as one more grant per current membership: `{target: group, perm: read,
inherit: false, member: true}`, added in `readGrants` from the principal set's groups. alice's read
condition becomes:

```
o.id IN (<eng-admins>, <root>, <staff>, <engineering>)
```

— the group itself plus its upward read, rendered by the existing code without a new branch. To have the
groups' paths at hand, the principal set (`principalSet` in `principals.go`) now keeps, next to the
principal ids, the `(id, path)` of each current membership's group; `expand` already loaded them
(`directory.GroupsOfTx`), it simply stops throwing the paths away. Because the set is the cached one, the
member read follows memberships with exactly the cache's ≤ 5 s delay, and the granting rule, which
deliberately decides on an *uncached* set (`txGrants`), sees the membership as of its own transaction.

**Rejected: a correlated `EXISTS` on `memberships` in the SQL condition**, i.e. `OR (o.kind = group AND
EXISTS (SELECT 1 FROM memberships m WHERE m.group_id = o.id AND m.member_user_id = ? AND (m.expires_at IS
NULL OR m.expires_at > ?)))`. It would be fast (the unique key on `(group_id, member_user_id)` serves it; commit
924e02a shows what an `IN (SELECT …)` over memberships costs instead: 5 s against 4 ms), but it reads
memberships *live* while the rest of the decision reads them through the 5-second cache. For up to 5
seconds after alice's removal, she would no longer read `eng-admins` yet still count as it for every
entry naming it — two answers to "is alice in eng-admins?" in one decision. It would also need a second
rendering of the upward read for the folders above each group, which the Go side already does. The ids
are known in Go; sending them as a list is both simpler and consistent.

**Measured** on a copy of the dev database (20 140 users, 3 966 groups, 56 781 memberships, SQLite), for
users whose principals hold no entry:

| caller | group list (`Find`, kind group, page 50) before | after |
|---|---|---|
| member of 10 groups (the most in the data) | 0 items, 0.016 ms (`1 = 0`) | 10 items, 0.18 ms |
| member of 3 groups (typical) | 0 items, 0.015 ms | 3 items, 0.10 ms |

The condition is an `o.id IN (…)` of the groups plus their folders (16 ids for the 10-group member), served
by the primary key. A delegate with entries gets the same few ids appended to the list they already had.

### 3. Explaining it: `read_as_member` next to `read_from_below`

`GET /api/objects/{id}/effective?user=` answers what a user holds on an object and through which entries.
It already sets `read_from_below` when `read` is held but no listed entry gives it — upward read. On
`eng-admins` for alice that would now be wrong: she holds `read`, no entry gives it, but nothing is below
a group. So the answer gains `read_as_member` (from `access.Service.ReadsAsMember`, the same cached set),
and `read_from_below` is set only when `read_as_member` is not. The admin app's "Check a user" shows:

```
alice holds read — read as a member of eng-admins
```

and, on `staff`, as before: `alice holds read — read from access to objects inside staff`.

The membership is **not** listed as an entry (access-control "Applicable entries"): it has no id, cannot
be revoked from the Access section, and is managed in the group's Members section instead.

**Rejected: one field `read_because` with values `below` / `member`**. It reads nicer, but it would
change the type of an existing field the app depends on; two booleans keep `read_from_below` as it is.

### 4. Roots stay entries only

`GET /api/session` returns the caller's *roots*: the targets of their entries, where the admin app's tree
starts; My profile shows the admin-app link only when there is at least one (`GET /api/me`'s
`admin_url`). The member read does not make roots (`Roots` skips the synthetic grants). Otherwise every
user in any group — that is nearly every user — would get an admin-app link in My profile and an admin
app showing a tree with one group in it. A plain member reaches the group in the admin app by link; a
delegate who is also a member sees their groups in lists and search wherever they browse.

### 5. Profile "Own groups": spec simplified, code already equivalent

The profile spec had "Membership alone SHALL list a group with its folders" because, by the old rules, a
member often could not read those folders. The code (`groupPaths` in `backend/internal/web/me_groups.go`)
always named every folder above a listed group without asking access; after this change that *is* the
set of readable folders above it, so the code stays and only its comment and the spec change.

`POST /api/me/groups/{id}/request` still checks "reads the group **or** is a current member": the
membership check there is live, the read through the 5-second cache, and an extension request made
seconds after being added must not answer 404. That sentence of the spec stays as it is.

### Rejected alternatives

- **Read on the members as well, or on fellow members.** "Who else is in my group" is a reasonable thing
  to want, but it makes every group a way to read users: whoever can add alice to a group they manage
  would give her read on everyone in it, and through upward read on their folders. The owner's rule is
  about the group; the members stay behind their own ACLs.
- **An ACL entry created automatically on membership.** Every add would write an `acl_entries` row
  (`eng-admins` ← alice: `read`), every removal and every expiry would have to delete it — and expiry
  happens without any write, at a time nobody acts. The entries would show up in Access sections as if
  someone had granted them, could be revoked there while the membership stays, and would double the
  write and audit traffic of membership changes. A derived rule has none of these problems.
- **Profile only.** Keep the profile's special case and leave the admin API as it was. That keeps two
  answers to "may alice see eng-admins" (yes in My profile, 404 in the admin app) and is exactly the
  special case the owner asked to turn into a rule.

## Risks / Trade-offs

- **What `read` on a group shows.** `read` on a group lets the caller open it, list its member *rows*
  (ids and kinds; names only of members the caller reads), and its audit events. Audit event *details*
  are recorded data and carry names: a `membership.add` event of `eng-admins` names the added user and
  the membership's note. So a member now sees, through the group's audit trail, who was added to and
  removed from it. This is what `read` on a group has always meant for anyone holding it; it is called out
  here because it is the one way a member learns fellow members' names. Narrowing the audit view for
  member-only readers would be a separate change.
- **Delegates see more groups.** carol, a delegate on `staff/sales`, who is also a member of
  `eng-admins`, now sees `eng-admins`, `engineering` and `staff` in her search and tree. She holds no
  other permission there, so nothing becomes changeable.
- **The granting rule.** "`read` on the principal" now holds for one's own groups: erin, holding `acl`
  and `read` on `apps`, may grant `read` on `apps` to her group `sales-team` even if she holds nothing
  in `staff`. She could already name the group to anyone; she still needs `acl` and the permission on
  the target.

## Migration Plan

None: no schema change, no data change. The rule applies from the first decision after the upgrade.
