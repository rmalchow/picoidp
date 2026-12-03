## MODIFIED Requirements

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
