## MODIFIED Requirements

### Requirement: Permission check
A user SHALL hold a permission on an object exactly when an entry for one of the user's principals grants
that permission or one implying it, and the entry targets the object itself, or is recursive and targets
a folder above the object. A user SHALL also hold `read` on every folder above an object the user holds
`read` on; no other permission SHALL extend to the folders above, and `read` so held SHALL by itself give no
permission on any other object. Apart from that, no object, the user itself included, SHALL grant any
permission implicitly. A user that does not exist SHALL hold no permission. Self-service profile changes
SHALL NOT count as holding a permission.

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

### Requirement: Effective permissions
For any set of objects the system SHALL report, per object, the full set of permissions a user holds on
it, decided by the same rule as the permission check.

#### Scenario: Listing a folder
- **WHEN** `carol`'s effective permissions on the users of `staff/engineering` are requested, and she holds a recursive `credentials` there
- **THEN** each user is reported with `credentials` and `read`

#### Scenario: Folder above reported
- **WHEN** `bob`'s effective permissions on the children of `staff` are requested, and his principals hold only a recursive `write` on `staff/engineering`
- **THEN** `staff/engineering` is reported with `write` and `read`, and every other child with no permission

### Requirement: Applicable entries
For any object the system SHALL list the entries that apply to it: those targeting it and the recursive
ones targeting a folder above it, each naming its principal, its permission and the object it targets.
An entry targeting an object below a folder SHALL NOT apply to that folder, also where it gives `read`
on it.

#### Scenario: Inherited entry listed
- **WHEN** the entries applying to `alice` are listed while the group `admins` holds a recursive `admin` on the root
- **THEN** the list contains that entry, naming the root as its target

#### Scenario: Entry below not listed
- **WHEN** the entries applying to `staff` are listed while `eng-admins` holds a recursive `write` on `staff/engineering`
- **THEN** that entry is not among them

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
