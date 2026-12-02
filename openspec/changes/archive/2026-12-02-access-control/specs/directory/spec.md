## MODIFIED Requirements

### Requirement: Move
Moving a folder, user or group SHALL re-parent it to another folder. Moving a folder SHALL take its whole
subtree along, in one transaction. A folder move into the folder itself or into its own subtree, beyond
the maximum depth, or onto a sibling with the same name SHALL be refused. A move to the folder the object
is already in SHALL change nothing. Concurrent folder creations and moves SHALL NOT leave any folder
recorded under a former position of an ancestor. ACL entries targeting the moved object or anything below
it SHALL follow it, in the same transaction, and concurrent grants SHALL NOT leave an entry recorded under
a former position.

#### Scenario: Subtree follows its folder
- **WHEN** `engineering`, containing the folder `qa` and the user `alice`, is moved from `staff` to `apps`
- **THEN** `engineering`, `qa` and `alice` are all below `apps` and none of them is below `staff`

#### Scenario: Move into own subtree
- **WHEN** `staff` is moved into its descendant `engineering`
- **THEN** the move is refused and nothing changes

#### Scenario: Grants follow the moved folder
- **WHEN** `carol` holds a recursive `credentials` on `staff/engineering`, and `engineering` is moved to `apps`
- **THEN** `carol` still holds `credentials` on `alice` in `apps/engineering`

### Requirement: Delete
A folder SHALL be deleted only when it contains no folders, users or groups. Deleting a user or group
SHALL remove every membership it takes part in, as member or as group. Deleting an object SHALL remove
every ACL entry naming it as target or as principal, in the same transaction. Deleted objects SHALL be
removed, not marked.

#### Scenario: Non-empty folder
- **WHEN** a folder containing a user is to be deleted
- **THEN** the deletion is refused and the folder remains

#### Scenario: Deleted user leaves its groups
- **WHEN** a user who is a member of two groups is deleted
- **THEN** neither group lists the user any more

#### Scenario: Deleted group loses its grants
- **WHEN** the group `wiki-admins`, which holds `admin` on `apps`, is deleted
- **THEN** no ACL entry names `wiki-admins` any more

### Requirement: Bootstrap administrator
When the binary starts and the directory has no users, it SHALL create the user named by
`IDP_BOOTSTRAP_ADMIN_USERNAME` and `IDP_BOOTSTRAP_ADMIN_EMAIL` in the root folder, a group `admins` in
the root folder unless the root folder already has one, the user's membership in it, and an ACL entry
granting that group `admin` recursively on the root folder unless one exists, before serving and in one
transaction. A group named `admins` outside the root folder SHALL make the bootstrap fail and
the binary refuse to start. Setting only one of the two variables, or a value the user rules refuse, SHALL be a
configuration error. When the directory has users the settings SHALL be ignored; when it has none and
the settings are unset, the binary SHALL log a warning and start. Concurrent starts SHALL create the user
at most once.

#### Scenario: First start
- **WHEN** the binary starts against an empty database with `IDP_BOOTSTRAP_ADMIN_USERNAME=admin` and `IDP_BOOTSTRAP_ADMIN_EMAIL=admin@example.org`
- **THEN** the user `admin` exists as a member of the group `admins`, `admins` holds `admin` recursively on the root folder, and a `directory.bootstrap` event names the system as actor

#### Scenario: Directory already populated
- **WHEN** the binary starts with both settings and the directory already has a user
- **THEN** no user, group, membership or ACL entry is created

#### Scenario: admins taken elsewhere
- **WHEN** the binary starts with both settings, the directory has no users, and a group `admins` exists under `apps`
- **THEN** it refuses to start and creates nothing

#### Scenario: Only one setting
- **WHEN** the binary starts with `IDP_BOOTSTRAP_ADMIN_USERNAME` set and `IDP_BOOTSTRAP_ADMIN_EMAIL` unset
- **THEN** it refuses to start and the message names `IDP_BOOTSTRAP_ADMIN_EMAIL`
