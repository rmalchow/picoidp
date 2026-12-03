## Why

Today a **member** of a group may be a user *or another group*. That is the table `memberships`, created
in `backend/migrations/<dialect>/00002_directory.sql`, where each row has exactly one of two member
columns set:

| `group_id` | `member_user_id` | `member_group_id` | meaning |
|---|---|---|---|
| `eng-admins` | alice | NULL | alice is in `eng-admins` (until 2027-01-31, note "on-call rotation") |
| `wiki-editors` | NULL | `eng-admins` | the group `eng-admins` is in `wiki-editors` |

A group inside a group is called **nesting**. Everything that asks "which groups is alice in?" expands
nesting **transitively**: it follows the second kind of row upwards as far as it goes, so alice counts as a
member of `eng-admins` *and* of `wiki-editors`. The question is asked in many places:

- **access-control**: deciding a user's permissions (`access.expand` → `directory.GroupsOfTx`), the
  **principal set**, i.e. everything an ACL entry may name to reach the user: the user, its groups and the
  folders above them;
- **oidc**: the **client gate** (`oidc.Admitted`, whether a client lets a user sign in) and the `groups`
  claim in ID tokens and userinfo;
- the profile app's **My apps** list, which runs the client gate for every client;
- the admin API's memberships endpoint, which returns a user's or group's direct memberships *and* the
  `all` list of every group reached through nesting, which the admin app shows under "Also through
  nesting".

To keep nesting safe, adding a group to a group runs a **cycle check** (`checkCycle` in
`backend/internal/directory/memberships.go`): `wiki-editors` may not be added to `eng-admins` while
`eng-admins` is in `wiki-editors`, or the expansion would never end.

Two things are wrong with this:

1. **Nobody can see at a glance who is in a group.** `staff-all` in the dev data of the first admin-ux
   draft had no user members at all, only the five department groups `engineering`, `sales`, `support`,
   `hr` and `finance`. Whether alice may edit the wiki depended on a chain several screens away. The first
   usability run of the admin app stumbled exactly there ("wiki-editors under *Also through nesting*"),
   and the redesign in `openspec/changes/admin-ux/` had grown a paged, filterable, readability-checked
   "nested members with `via`" view just to explain it.
2. **Since `client-admission`, folders are principals everywhere.** ACL entries already accepted
   folders; `client-admission` (archived, migration `00009`) made a client admit the users, groups and
   folders listed on it. A folder admits every active user in it or below it, and it follows moves. That is
   what `staff-all` was for: "everyone in staff" is the folder `staff`, and it cannot drift when somebody
   joins engineering, which `staff-all` could only follow because `engineering` was nested in it.

**Owner decision (fixed for this change):** groups do not nest. A group's members are users only.
Folders as principals replace groups of groups.

## What Changes

- **Membership is direct only.** A member of a group is a user. Adding a group (or a folder or a client)
  as a member is refused by the directory as an invalid value naming the member, and by the admin API with
  **422** naming `member_id`. The cycle check for memberships goes; the folder-move cycle check
  (`ErrCycle` for moving a folder below itself) stays.
- **Every walk becomes one lookup.** "The groups of alice" is one query on `memberships` for
  `member_user_id = alice`, unexpired. That serves the access-control principal set, the client gate, the
  `groups` claim, My apps and the memberships endpoint. `Members(group, transitive)` and the breadth-first
  walks in `GroupsOfTx` go.
- **Existing nesting is flattened once, on upgrade** (migration `00010`, a Go step): every user who was
  reached through a nested group becomes a direct member of the outer group, expiring at the earliest
  expiry along the path, with a note naming the nested group. Then every group-in-group membership is
  deleted. Nobody gains or loses a group membership at the moment of the upgrade; what changes is that
  later changes to `engineering` no longer reach `staff-all`.
- **The schema forbids nesting** (migration `00011`): `memberships.member_group_id` is dropped and
  `member_user_id` becomes `NOT NULL`. **`admin-ux` therefore takes `00012`**, not `00011`.
- **Admin API**: `GET /api/principals/{id}/memberships` loses `all` and answers for users only (a group is
  never a member of anything; it answers 404 for a group, as kind-specific routes do). `POST
  /api/groups/{id}/members` refuses a non-user with 422 instead of 409 for cycles.
- **Admin app, minimal**: the Memberships section shows a user's groups and is no longer offered on a
  group; "Also through nesting" goes; the member picker offers users only.
- **Docs**: the upgrade note in `deployment/README.md`; the Go migration convention in
  `backend/migrations/README.md`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `directory`: Memberships (users only, direct only), Membership expiry (no expansion), Delete (wording);
  Transitive membership removed.
- `access-control`: Principals (a user counts as the groups it is a member of, not transitively).
- `oidc`: Client gate (a listed group admits its direct members), Claims by scope (`groups` without
  nesting).
- `admin-api`: Visibility (a user's memberships), Memberships over the API (users only, 422, no `all`).
- `admin-ui`: Directory browser (Memberships for a user only, no nested list), Object editing (members are
  picked among users).
- `profile`: checked, unchanged. My apps applies the client gate; its requirement does not mention
  nesting.

## Impact

- **Data**: databases with nested groups get direct memberships in place of the nesting, audited as the
  `system` actor (design Decision 4). Databases without nesting see only the schema change.
- **Code**: `backend/internal/directory` (`memberships.go`, `browse.go`, `groups.go`, `purge.go`,
  `model.go`), `internal/access/principals.go`, `internal/oidc/gate.go`, `internal/web/admin_members.go`,
  `internal/db` (`Migrate` takes Go migrations), `internal/db/dbtest`, `backend/migrations` (the Go step and
  three SQL files), `cmd/idp/main.go`; admin app `members.ts`, `memberships.ts`, `admin-api.ts`,
  `rules.ts`.
- **API**: `all` removed from the memberships response; 409 `cycle` no longer answers a membership write
  (it still answers a folder move); 422 `member_id` is new for a group, and the field named for a folder or
  client offered as member changes from `member` to `member_id`.
- **Security**: removing a user from a former inner group no longer removes them from the outer one, and
  a group's member listing now shows the flattened usernames to whoever may read the group (design Risks).
- **Operations**: stop every replica before upgrading; a running old binary fails once `00011` commits.
- **`admin-ux`** (in flight, revised in parallel) depends on this change: its migration becomes `00012`;
  (already so in its revision); its seed may not put a group into a group (`AddMember` refuses it); it can assume one level of membership
  everywhere (design.md "Dependents").
