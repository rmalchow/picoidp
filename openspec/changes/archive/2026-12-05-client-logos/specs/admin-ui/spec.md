## MODIFIED Requirements

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Grant types, Protocol and Lifetimes in that order, keep the client id and confidentiality read-only after
creation, show the launch URL as a link opening in a new browsing context, and change the client's
principals as their own operation, offering users, groups and folders. The principals SHALL be listed under
"Who may sign in" as entity chips, the list ending with a row adding a principal. A client without
principals SHALL be shown as admitting nobody. The grant types SHALL be shown under their heading as one
row of toggles, one per grant type, in the same places whether viewed or edited; a grant type the client
cannot be given SHALL be shown, in both modes, as a disabled toggle whose reason is both shown on pointing
and part of its accessible name.
The device authorization grant SHALL be shown among them as not supported. Whether the client sends the groups claim SHALL be a
toggle sharing one field with the groups format, the format disabled while the toggle is off. A client secret returned on creation or rotation SHALL be
shown once with a warning that it cannot be shown again, and SHALL be kept only in the view that shows it:
never in the URL, in browser storage, in navigation history state or in logs. A secret returned on creation
SHALL be shown on the create page until the administrator continues to the client's page.
The editor SHALL show the client's logo, or the generic application icon, and what it is, and SHALL offer
a caller holding `write` on the client to change it as its own operation, applied at once: a grid of
"None" and the built-in logos by title, filtered by a search over their titles and names, and an upload
of a PNG, JPEG or WebP image.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Grant types the grant types; Protocol, in one field, the groups claim toggle and format; Lifetimes the four lifetimes

#### Scenario: Grant types in one row
- **WHEN** an administrator holding `write` on the confidential client `wiki` chooses to edit it
- **THEN** `authorization_code`, `refresh_token`, `client_credentials` and Device flow stand side by side in one row under "Grant types", each in the place it had while viewed, the first three now operable

#### Scenario: Device flow not supported
- **WHEN** an administrator edits the client `wiki`
- **THEN** Device flow is a disabled toggle named as not supported, and it cannot be switched on

#### Scenario: Grant type the client cannot have
- **WHEN** an administrator edits the public client `spa`
- **THEN** `client_credentials` is shown as a disabled toggle named as needing a confidential client

#### Scenario: Rotation
- **WHEN** an administrator holding `credentials` on the confidential client `wiki` confirms a secret rotation
- **THEN** the new secret is shown once, and reopening `wiki` does not show it

#### Scenario: Secret on creation
- **WHEN** an administrator creates the confidential client `wiki`
- **THEN** the secret stays shown on the create page until "Continue" opens the page of `wiki`, and Back or a reload after leaving does not show it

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

#### Scenario: Logo searched and picked
- **WHEN** an administrator holding `write` on `ha` opens its logo choice, types `home` and picks Home Assistant
- **THEN** `ha` has the built-in logo `homeassistant` without the rest of the form being saved

#### Scenario: Logo read-only
- **WHEN** carol, holding `read` but not `write` on `wiki`, opens `wiki`
- **THEN** she sees its logo and is offered no way to change it

### Requirement: Entity chip
Wherever the app names a directory object, it SHALL show it as an entity chip: the user's avatar, a
client's logo or the generic application icon, or else the kind's icon; the name, with a user's email; the readable folders above it, each a link, under the
location rule of the directory browser; in lists and search results, a user named by the display name with
the username and email below it, a group with its description and a client with its display name, or a
statement that there is none; and its
state marks: disabled, awaiting approval, expired or expiring with the date, deleted. The name SHALL link to the object when
the object's permissions as returned contain `read`, and SHALL be plain text otherwise.

#### Scenario: Member outside the delegation
- **WHEN** bob, holding `members` on `wiki-editors` and nothing on `staff/hr`, views its member `uma` in `staff/hr`
- **THEN** `uma` is named as plain text, without email or location

#### Scenario: Expiring user
- **WHEN** the Users list shows `zoe`, active and expiring on 2027-06-30
- **THEN** her chip carries an expiry mark with 2027-06-30

#### Scenario: Awaiting user
- **WHEN** the Users list shows `nina`, who awaits approval
- **THEN** her chip carries the mark "Awaiting approval"

#### Scenario: Client with a logo
- **WHEN** the Clients list shows `jellyfin`, which has the built-in logo `jellyfin`, and `wiki`, which has none
- **THEN** `jellyfin`'s chip shows the Jellyfin logo and `wiki`'s the generic application icon
