# access-control Specification

## Purpose
Folder-based access control: ACL entries granting permissions on folders to users and groups, inherited down the tree, the permission check and grant rules built on them, and their audit trail.
## Requirements
### Requirement: ACL entries
An ACL entry SHALL grant one permission to one principal on one target object, either on the target
alone or, for a folder target, recursively on the folder and everything below it. A principal SHALL be a
user, a group or a folder; a target SHALL be a directory object. A recursive entry on an object that is
not a folder SHALL be refused. A target, principal and permission SHALL carry at most one entry. Entries
SHALL only allow: there SHALL be no deny entries, and without an entry nobody SHALL hold any permission.

#### Scenario: Recursive entry on a user
- **WHEN** a recursive entry targeting the user `alice` is to be granted
- **THEN** the grant is refused

#### Scenario: Same grant again
- **WHEN** `read` on `apps` is granted to the group `staff-readers` once non-recursively and then again recursively
- **THEN** one entry exists, and it is recursive

#### Scenario: Client as principal
- **WHEN** an entry naming the client `wiki` as principal is to be granted
- **THEN** the grant is refused naming the principal

### Requirement: Permissions
The permissions SHALL be `read`, `write`, `members`, `create`, `delete`, `credentials`, `acl` and
`admin`. Holding a permission SHALL hold every permission it implies, transitively: `write`, `members`,
`create`, `credentials` and `acl` imply `read`; `delete` implies `write`; `admin` implies all others. An
unknown permission SHALL be refused.

#### Scenario: Implication chain
- **WHEN** a user holds `delete` on the group `wiki-editors`
- **THEN** the user holds `write` and `read` on it, and not `members`

#### Scenario: Admin
- **WHEN** a user holds `admin` on a folder
- **THEN** the user holds every permission on it

### Requirement: Principals
When the permissions of a user are decided, the user SHALL count as itself, as every group it is a
member of, and as every folder on the path of itself and of each of those groups.
Expired memberships SHALL NOT count. Changes to memberships or to the tree SHALL affect decisions within
5 seconds; changes to ACL entries SHALL affect them at once.

#### Scenario: Folder principal
- **WHEN** the folder `staff` holds a recursive `read` on `apps`, and `alice` sits in `staff/engineering`
- **THEN** `alice` holds `read` on the folder `apps/tools` below `apps`

#### Scenario: Through a group
- **WHEN** the group `admins` holds `admin` on the root recursively, and `alice` is a member of `admins`
- **THEN** `alice` holds `admin` on every object

#### Scenario: Through a group's folder
- **WHEN** the folder `staff` holds a recursive `read` on `apps`, and `zoe`, who sits in `contractors`, is a member of the group `wiki-editors` in `staff`
- **THEN** `zoe` holds `read` on `apps`

### Requirement: Permission check
A user SHALL hold a permission on an object exactly when an entry for one of the user's principals grants
that permission or one implying it, and the entry targets the object itself or is recursive and targets a
folder above the object. Without an entry, a user SHALL also hold `read` on every group it counts as under
Principals, and nothing else through that membership. A user SHALL also hold `read` on every folder above
an object the user holds `read` on. No other permission SHALL extend to the folders above, and `read` so
held SHALL by itself give no permission on any other object. Apart from these, no object, the user itself
included, SHALL grant any permission implicitly. A user that does not exist SHALL hold no permission.
Self-service profile changes SHALL NOT count as holding a permission.

#### Scenario: Inherited from a folder
- **WHEN** `carol` holds a recursive `credentials` on `staff/engineering`, and `alice` sits in `staff/engineering`
- **THEN** `carol` holds `credentials` on `alice`

#### Scenario: Non-recursive entry
- **WHEN** `dave` holds a non-recursive `create` on the folder `apps`
- **THEN** `dave` holds `create` on `apps` and not on its subfolder `apps/tools`

#### Scenario: No implicit permission on oneself
- **WHEN** `alice` has no entry granting her anything on herself
- **THEN** `alice` does not hold `write` on `alice`

#### Scenario: Read extends to the folders above
- **WHEN** `bob`'s principals hold only a recursive `write` on `staff/engineering`
- **THEN** `bob` holds `read` on `staff` and on the root folder, and no other permission on them

#### Scenario: Not to the folders' other contents
- **WHEN** `bob`'s principals hold only a recursive `write` on `staff/engineering`
- **THEN** `bob` holds nothing on `staff/sales` or on the group `oncall` in `staff`

#### Scenario: From an entry on one object
- **WHEN** `dora`'s only entry is a non-recursive `members` on the group `eng-admins` in `staff/engineering`
- **THEN** `dora` holds `read` on `staff/engineering`, `staff` and the root folder, and nothing on `alice` in `staff/engineering`

#### Scenario: Gone with the entry below
- **WHEN** the only entry giving `dora` anything below `staff` is revoked
- **THEN** `dora` no longer holds `read` on `staff`

#### Scenario: Member reads its group
- **WHEN** `alice`, holding no entry, is a member of the group `eng-admins` in `staff/engineering`
- **THEN** `alice` holds `read` on `eng-admins`, `staff/engineering`, `staff` and the root folder, and no other permission on them

#### Scenario: Not the group's surroundings
- **WHEN** `alice`, holding no entry, is a member of the group `eng-admins` in `staff/engineering`
- **THEN** `alice` holds nothing on the group `oncall` in `staff/engineering`, on `bob` in `staff/engineering` or on any other member of `eng-admins`

#### Scenario: Expired membership
- **WHEN** `bob`'s membership in `eng-admins` expired yesterday and he holds no entry
- **THEN** `bob` holds nothing on `eng-admins` or on `staff`

#### Scenario: Gone with the membership
- **WHEN** `alice`, holding no entry, is removed from `eng-admins`
- **THEN** within 5 seconds `alice` no longer holds `read` on `eng-admins` or on `staff`

### Requirement: Self-service profile
A user SHALL be allowed to change their own display name, given name, family name and avatar without
any ACL entry. Any other change to a user, the user's email excepted, SHALL require `write` on that user, and a change of a
user's username SHALL require `admin` on that user, the user's own included; a change of another user's email SHALL require `credentials` on that user as
well. A user's email SHALL be changed only through the admin API; the self-service API SHALL NOT change
it, whatever the user holds. Being the user SHALL confer no other right.

#### Scenario: Own display name
- **WHEN** `alice`, holding no entry, changes her own display name
- **THEN** the change is allowed

#### Scenario: Own email
- **WHEN** `alice`, holding no entry, changes her own display name and email in one update
- **THEN** the update is refused

#### Scenario: Own username with write only
- **WHEN** `alice`, holding `write` on herself and no `admin`, changes her own username
- **THEN** the update is refused

#### Scenario: Own username with admin
- **WHEN** `alice`, holding `admin` on herself, changes her own username
- **THEN** the change is allowed

#### Scenario: Own email through self-service
- **WHEN** `alice`, holding `write` on herself, changes her own email through the self-service API
- **THEN** the update is refused

#### Scenario: Own email through the admin API
- **WHEN** `alice`, holding `write` on herself, changes her own email through the admin API
- **THEN** the change is allowed

#### Scenario: Another user's display name
- **WHEN** `alice`, holding no entry on `bob`, changes `bob`'s display name
- **THEN** the change is refused

#### Scenario: Another user's email with write only
- **WHEN** `dora`, holding `write` but not `credentials` on `dave`, changes `dave`'s email
- **THEN** the change is refused and `dave`'s email is unchanged

#### Scenario: Another user's email with credentials
- **WHEN** `carol`, holding `write` and `credentials` on `dave`, changes `dave`'s email
- **THEN** the change is allowed

### Requirement: Effective permissions
For any set of objects the system SHALL report, per object, the full set of permissions a user holds on
it, decided by the same rule as the permission check. A listing of the objects on which a user holds a
permission SHALL contain exactly the objects on which the permission check grants it.

#### Scenario: Listing a folder
- **WHEN** `carol`'s effective permissions on the users of `staff/engineering` are requested, and she holds a recursive `credentials` there
- **THEN** each user is reported with `credentials` and `read`

#### Scenario: Folder above reported
- **WHEN** `bob`'s effective permissions on the children of `staff` are requested, and his principals hold only a recursive `write` on `staff/engineering`
- **THEN** `staff/engineering` is reported with `write` and `read`, and every other child with no permission

#### Scenario: Listing agrees with the check
- **WHEN** the objects on which `dora`, whose only entry is a non-recursive `members` on the group `eng-admins` in `staff/engineering`, holds `read` are listed
- **THEN** the listing holds exactly `eng-admins`, `staff/engineering`, `staff` and the root folder, the objects on which the permission check grants her `read`

#### Scenario: Listing a member's groups
- **WHEN** the groups on which `alice`, holding no entry and a member of `eng-admins` only, holds `read` are listed
- **THEN** the listing holds exactly `eng-admins`

### Requirement: Applicable entries
For any object the system SHALL list the entries that apply to it: those targeting it and the recursive
ones targeting a folder above it, each naming its principal, its permission and the object it targets.
An entry targeting an object below a folder SHALL NOT apply to that folder, also where it gives `read`
on it. A group's membership SHALL NOT be listed as an entry applying to the group.

#### Scenario: Inherited entry listed
- **WHEN** the entries applying to `alice` are listed while the group `admins` holds a recursive `admin` on the root
- **THEN** the list contains that entry, naming the root as its target

#### Scenario: Entry below not listed
- **WHEN** the entries applying to `staff` are listed while `eng-admins` holds a recursive `write` on `staff/engineering`
- **THEN** that entry is not among them

#### Scenario: Membership not listed
- **WHEN** the entries applying to `eng-admins` that come from `alice`'s principals are listed while `alice`, holding no entry, is its member
- **THEN** the list is empty

### Requirement: Granting
Granting an entry SHALL require the granting user to hold `acl` and the granted permission on the target,
and `read` on the principal. Revoking an entry SHALL require the revoking user to hold `acl` and the
entry's permission on its target. Granting or revoking a recursive entry, and changing whether an existing
entry is recursive, SHALL require `acl` and the permission to be held recursively on the target: through
recursive entries targeting the target or a folder above it. A grant or revoke SHALL be decided on the
granting user's current memberships, not cached ones. A target or principal that does not exist SHALL be
refused exactly as one the granting user may not use. A refused grant or revoke SHALL change nothing.

#### Scenario: acl alone cannot hand out admin
- **WHEN** `erin` holds `acl` but not `admin` on `apps` and grants `admin` on `apps` to a group
- **THEN** the grant is refused

#### Scenario: Non-recursive rights cannot be granted recursively
- **WHEN** `erin` holds `acl` and `admin` on `apps` through non-recursive entries only, and grants herself `admin` on `apps` recursively
- **THEN** the grant is refused

#### Scenario: Non-recursive rights cannot revoke a recursive entry
- **WHEN** `erin` holds `acl` and `admin` on `apps` through non-recursive entries only, and revokes, or re-grants non-recursively, a recursive `admin` entry on `apps`
- **THEN** the change is refused and the entry remains recursive

#### Scenario: Unreadable principal
- **WHEN** `erin` holds `admin` on `apps` but not `read` on the group `sales-team`, and grants `read` on `apps` to it
- **THEN** the grant is refused

#### Scenario: Revoking a stronger entry
- **WHEN** `erin` holds `acl` but not `admin` on `apps` and revokes an entry granting `admin` on `apps`
- **THEN** the revoke is refused and the entry remains

#### Scenario: Folder above as principal
- **WHEN** `erin` holds a recursive `admin` on `staff/engineering` and nothing else, and grants `read` on `staff/engineering` to the folder `staff`
- **THEN** the entry is granted

### Requirement: ACL audit
Every grant and revoke SHALL record an audit event naming the actor, the target, the principal, the
permission and whether the entry is recursive, in the same transaction as the write.

#### Scenario: Grant recorded
- **WHEN** an administrator grants a recursive `read` on `apps` to the folder `staff`
- **THEN** an `acl.grant` event names the administrator, `apps`, `staff`, `read` and the recursion

