## ADDED Requirements

### Requirement: Clients
A client SHALL have a client id of 1 to 64 characters from lowercase letters, digits, `.`, `_` and `-`,
starting with a letter or digit and unique across the directory, a name, whether it is restricted to its
admitted groups, and a list of admitted groups. A client SHALL be confidential or public; its client id and
whether it is confidential SHALL NOT change after creation. A confidential client SHALL have a secret of
256 random bits that is returned only by the write that creates or rotates it and is stored only as its
SHA-256 hash; rotating SHALL replace the secret at once. A public client SHALL have no secret. Creating and
updating a client, rotating its secret and changing its admitted groups SHALL be directory writes, audited
without the secret. Client settings SHALL be validated by the directory itself on every write.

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

## MODIFIED Requirements

### Requirement: Folder tree
The directory SHALL be a tree of folders with exactly one root folder, created by the schema migration
with a fixed, well-known id. Every user, group and client SHALL sit in exactly one folder. Sibling folders
SHALL have distinct names, compared case-insensitively. A folder name SHALL NOT contain `/`. The tree SHALL
be at most 16 folders deep, the root included. The root folder SHALL NOT be renamed, moved or deleted.

#### Scenario: Sibling name clash
- **WHEN** a folder `Staff` is created in the root while a folder `staff` already exists there
- **THEN** the creation is refused as a conflict on the name

#### Scenario: Same name in different folders
- **WHEN** a folder `archive` is created under `staff` while `apps` already has a folder `archive`
- **THEN** the folder is created

#### Scenario: Tree too deep
- **WHEN** a folder is created under a folder that is already 16 levels deep
- **THEN** the creation is refused

#### Scenario: Root protected
- **WHEN** the root folder is to be deleted, moved or renamed
- **THEN** the operation is refused

### Requirement: Move
Moving a folder, user, group or client SHALL re-parent it to another folder. Moving a folder SHALL take its
whole subtree along, in one transaction. A folder move into the folder itself or into its own subtree,
beyond the maximum depth, or onto a sibling with the same name SHALL be refused. A move to the folder the
object is already in SHALL change nothing. Concurrent folder creations and moves SHALL NOT leave any folder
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

#### Scenario: Client moved
- **WHEN** `carol` holds a recursive `write` on `apps`, and the client `wiki` is moved from the root to `apps`
- **THEN** `carol` holds `write` on `wiki`

### Requirement: Delete
A folder SHALL be deleted only when it contains no folders, users, groups or clients. Deleting a user or
group SHALL remove every membership it takes part in, as member or as group; deleting a group SHALL also
remove it from every client's admitted groups, audited as a change of each such client's admitted groups,
and SHALL NOT change whether a client is restricted. Deleting a user or a client SHALL revoke every sign-in of
that user or to that client. Deleting an object SHALL remove every ACL entry naming it as target or as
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
- **WHEN** the group `wiki-editors`, admitted to the client `wiki`, is deleted
- **THEN** `wiki` lists no admitted group named `wiki-editors`, is still restricted, and a `client.groups` event for `wiki` records the removal

#### Scenario: Deleted client
- **WHEN** the client `wiki` is deleted while alice holds a refresh token for it
- **THEN** that refresh token is refused
