## MODIFIED Requirements

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes, keep the client id and confidentiality
read-only after creation, and change the client's principals as their own operation, offering users,
groups and folders. A client without principals SHALL be shown as admitting nobody. A client secret
returned on creation or rotation SHALL be shown once with a warning that it cannot be shown again, and
SHALL be kept only in the view that shows it: never in the URL, in browser storage, in navigation history
state or in logs. A secret returned on creation SHALL stay shown until the administrator dismisses it.

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on the confidential client `wiki` confirms a secret rotation
- **THEN** the new secret is shown once, and reopening `wiki` does not show it

#### Scenario: Secret on creation
- **WHEN** an administrator creates the confidential client `wiki`
- **THEN** the secret stays shown in the create view until dismissed, and Back or a reload after leaving does not show it

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` adds the group `wiki-editors` to its principals
- **THEN** `wiki` admits `wiki-editors` without the rest of the form being saved

#### Scenario: Folder picked from the tree
- **WHEN** an administrator holding `write` on `wiki` picks the folder `staff/engineering` from the tree as a principal
- **THEN** `wiki` lists `engineering`, shown with the readable folders above it

#### Scenario: Nobody admitted
- **WHEN** the client `crm` without principals is opened
- **THEN** the editor states that nobody may sign in to `crm`
