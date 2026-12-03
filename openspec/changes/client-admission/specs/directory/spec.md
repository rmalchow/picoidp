## MODIFIED Requirements

### Requirement: Delete
A folder SHALL be deleted only when it contains no folders, users, groups or clients. Deleting a user or
group SHALL remove every membership it takes part in, as member or as group. Deleting a user, group or
folder SHALL remove it from every client's principals, audited as a change of each such client's
principals. Deleting a user or a client SHALL revoke every sign-in of that user or to that client. Deleting
an object SHALL remove every ACL entry naming it as target or as principal, in the same transaction.
Deleted objects SHALL be removed, not marked.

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

### Requirement: Clients
A client SHALL have a client id of 1 to 64 characters from lowercase letters, digits, `.`, `_` and `-`,
starting with a letter or digit and unique across the directory, a name, and a list of principals, each a
user, a group or a folder, at most once per client. A new client SHALL have an empty list. A client SHALL be
confidential or public; its client id and whether it is confidential SHALL NOT change after creation. A
confidential client SHALL have a secret of 256 random bits that is returned only by the write that creates
or rotates it and is stored only as its SHA-256 hash; rotating SHALL replace the secret at once. A public
client SHALL have no secret. Creating and updating a client, rotating its secret and changing its
principals SHALL be directory writes, audited without the secret; adding or removing a principal SHALL be
recorded as one `client.principals` event naming that principal with its kind, and adding one already
listed SHALL change nothing and record nothing. Client settings
SHALL be validated by the directory itself on every write.

#### Scenario: Client id taken
- **WHEN** a client `wiki` is created under `apps` while a client `wiki` exists in the root
- **THEN** the creation is refused as a conflict on the client id

#### Scenario: Secret shown once
- **WHEN** a confidential client is created
- **THEN** the creation returns its secret, the stored row holds only the secret's hash, and the `client.create` event does not contain the secret

#### Scenario: Rotation
- **WHEN** the secret of `wiki` is rotated
- **THEN** the previous secret no longer authenticates `wiki`

#### Scenario: Confidentiality fixed
- **WHEN** the public client `spa` is updated to be confidential
- **THEN** the update is refused naming `confidential`

#### Scenario: New client admits nobody
- **WHEN** the client `crm` is created
- **THEN** its list of principals is empty

#### Scenario: Principal added
- **WHEN** the folder `staff/engineering` is added to the principals of `wiki`, which lists `wiki-editors`
- **THEN** `wiki` lists `wiki-editors` and `staff/engineering`, and one `client.principals` event names `staff/engineering`, kind `folder`, as added

#### Scenario: Principal removed
- **WHEN** `wiki-editors` is removed from the principals of `wiki`
- **THEN** `wiki` no longer lists it, and one `client.principals` event names `wiki-editors`, kind `group`, as removed

#### Scenario: Client as principal
- **WHEN** the client `crm` is to be added to the principals of `wiki`
- **THEN** the change is refused naming `principal_id` and `wiki` is unchanged
