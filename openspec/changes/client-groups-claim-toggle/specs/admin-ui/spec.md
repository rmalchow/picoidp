## MODIFIED Requirements

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol and Lifetimes in that order, keep the client id and confidentiality read-only after
creation, show the launch URL as a link opening in a new browsing context, and change the client's
principals as their own operation, offering users, groups and folders. The principals SHALL be listed under
"Who may sign in" as entity chips, the list ending with a row adding a principal. A client without
principals SHALL be shown as admitting nobody. Whether the client sends the groups claim SHALL be a
toggle sharing one field with the groups format, the format disabled while the toggle is off. A client secret returned on creation or rotation SHALL be
shown once with a warning that it cannot be shown again, and SHALL be kept only in the view that shows it:
never in the URL, in browser storage, in navigation history state or in logs. A secret returned on creation
SHALL stay shown until the administrator dismisses it.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types and, in one field, the groups claim toggle and format; Lifetimes the four lifetimes

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on the confidential client `wiki` confirms a secret rotation
- **THEN** the new secret is shown once, and reopening `wiki` does not show it

#### Scenario: Secret on creation
- **WHEN** an administrator creates the confidential client `wiki`
- **THEN** the secret stays shown on the create page until dismissed, and Back or a reload after leaving does not show it

#### Scenario: Principal added
- **WHEN** an administrator holding `write` on `wiki` adds the group `wiki-editors` to its principals
- **THEN** `wiki` admits `wiki-editors` without the rest of the form being saved

#### Scenario: Folder picked from the tree
- **WHEN** an administrator holding `write` on `wiki` picks the folder `staff/engineering` from the tree as a principal
- **THEN** `wiki` lists `engineering` under "Who may sign in", shown with the root folder and `staff` above it

#### Scenario: Nobody admitted
- **WHEN** the client `crm` without principals is opened
- **THEN** the editor states that nobody may sign in to `crm`

#### Scenario: Launch URL
- **WHEN** the client `wiki` with the launch URL `https://wiki.idp.acmealias.org/` is opened
- **THEN** the launch URL is a link to it that opens in a new tab

#### Scenario: Groups not sent
- **WHEN** an administrator edits the client `wiki` and switches off "Send groups claim"
- **THEN** the groups format beside it is disabled, and saving sends `{"send_groups": false}`
