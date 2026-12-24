## ADDED Requirements

### Requirement: Folder description
A folder SHALL have an optional description, stored and validated as a group's description is: up to 1024
characters, and searchable by the same key. The root folder SHALL accept a description like any other
folder, its name and placement rules unchanged. Creating a folder with a description and changing a
folder's description SHALL each be audited, in the same transaction, like a group's description change.

#### Scenario: Folder created with a description
- **WHEN** an administrator creates the folder `signups` in `people` with the description "Self-service sign-ups"
- **THEN** the folder carries that description, and its `folder.create` event records it

#### Scenario: Description too long
- **WHEN** a folder's description is set to 1025 characters
- **THEN** the change is refused as a group's over-long description is, and the folder keeps its previous description

#### Scenario: Root folder described
- **WHEN** the description of the root folder is set
- **THEN** the change is accepted and the root folder keeps its name and place
