## MODIFIED Requirements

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
