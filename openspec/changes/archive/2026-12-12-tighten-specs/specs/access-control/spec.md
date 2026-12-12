## MODIFIED Requirements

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
