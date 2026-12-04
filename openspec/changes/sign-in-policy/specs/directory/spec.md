## MODIFIED Requirements

### Requirement: Delete
A folder SHALL be deleted only when it contains no folders, users, groups or clients. Deleting a user
SHALL remove every membership it holds; deleting a group SHALL remove every membership in it. Deleting a user, group or
folder SHALL remove it from every client's principals, audited as a change of each such client's
principals. Deleting a user or a client SHALL revoke every sign-in of that user or to that client. Deleting
a client SHALL delete its theme and its sign-in policy. Deleting an object SHALL remove every ACL entry naming it as target or as
principal, in the same transaction. Deleted objects SHALL be removed, not marked.

#### Scenario: Non-empty folder
- **WHEN** a folder containing a user is to be deleted
- **THEN** the deletion is refused and the folder remains

#### Scenario: Folder holding a client
- **WHEN** a folder containing only the client `wiki` is to be deleted
- **THEN** the deletion is refused and the folder remains

#### Scenario: Deleted user leaves its groups
- **WHEN** a user who is a member of two groups is deleted
- **THEN** neither group lists the user any more

#### Scenario: Deleted group loses its grants
- **WHEN** the group `wiki-admins`, which holds `admin` on `apps`, is deleted
- **THEN** no ACL entry names `wiki-admins` any more

#### Scenario: Deleted group leaves the gate
- **WHEN** the group `wiki-editors`, a principal of the client `wiki`, is deleted
- **THEN** `wiki` lists no principal named `wiki-editors`, and a `client.principals` event for `wiki` records the removal

#### Scenario: Deleted user leaves the gate
- **WHEN** the user carol, a principal of the clients `wiki` and `crm`, is deleted
- **THEN** neither client lists carol, and one `client.principals` event for each records the removal

#### Scenario: Deleted folder leaves the gate
- **WHEN** the empty folder `staff/interns`, a principal of the client `wiki`, is deleted
- **THEN** `wiki` lists no principal `staff/interns`, and a `client.principals` event for `wiki` records the removal

#### Scenario: Deleted client
- **WHEN** the client `wiki` is deleted while alice holds a refresh token for it
- **THEN** that refresh token is refused

#### Scenario: Deleted client's theme
- **WHEN** the client `crm`, which has a theme with a logo, is deleted
- **THEN** no theme is stored for crm's id and its theme files answer 404

#### Scenario: Deleted client's sign-in policy
- **WHEN** the client `crm`, whose own policy requires a passkey, is deleted
- **THEN** no sign-in policy is stored for crm's id

