## MODIFIED Requirements

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. Another user's email SHALL be editable only when the user's permissions
contain `credentials`; without it the email SHALL be shown read-only, saying that changing it needs
`credentials`. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing second factors, an avatar or a theme image, and rotating a secret SHALL require a confirmation.
Deleting an object SHALL be confirmed inline in the object's actions menu, which SHALL state the
consequence of deleting an object of its kind; the menu's other actions SHALL be confirmed in a dialog.
Such a dialog, and the inline delete confirmation, SHALL take the keyboard focus when it opens, on its first
field or else its confirming action; Escape, Cancel or the confirmed action SHALL close it and return the
focus to the control that opened it, or to the actions menu's button when that control is gone.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a sign-in and removing second factors, and offers neither editing, deleting nor moving

#### Scenario: acl without admin
- **WHEN** erin, holding `acl` but not `admin` on `apps`, opens the Incoming view of `apps`
- **THEN** the grant form does not offer `admin`, and entries granting `admin` on `apps` offer no revocation

#### Scenario: Revoke decided on the target
- **WHEN** erin, holding `read` on the group `eng-admins` and `acl` on `apps` but nothing on `tools`, opens the Outgoing view of `eng-admins`, which holds `read` on both folders
- **THEN** only the entry on `apps` is listed, and it offers revocation

#### Scenario: Refused move
- **WHEN** frank, holding `admin` on alice, moves her to a folder on which he lacks `create`
- **THEN** the admin API's refusal is shown and alice stays where she was

#### Scenario: Field error
- **WHEN** an administrator saves a user with an email another user has
- **THEN** the conflict is shown at the email field

#### Scenario: Theme image removal confirmed
- **WHEN** an administrator holding `write` on `crm` chooses to remove crm's logo
- **THEN** the logo is deleted only after the administrator confirms

#### Scenario: Delete confirmed in the menu
- **WHEN** an administrator holding `delete` on the group `old-team` chooses Delete among its actions
- **THEN** the menu itself states that its members and access entries go with it and offers "Confirm delete" and "Cancel", and `old-team` is deleted only on "Confirm delete"

#### Scenario: Keyboard in the actions' dialogs
- **WHEN** an administrator holding `write` on nina, who is disabled, presses Enter on "Enable…" beside her state, then Escape
- **THEN** the dialog's "Enable" takes the focus, and Escape closes the dialog and returns the focus to "Enable…"

#### Scenario: Email without credentials
- **WHEN** dora, holding `write` but not `credentials` on dave, edits dave's attributes
- **THEN** his display name can be changed and his email is shown read-only, saying it needs credentials on the user

### Requirement: Object editing
The app SHALL create folders, users, groups and clients one at a time, on the create page of their kind
under `/admin/{users,groups,clients,folders}/new`, titled after the kind, and SHALL change, move and delete
objects, through the admin API. The create page SHALL first take the folder, picked among those on which
the caller holds `create`, a folder named in the URL being preselected, and SHALL show the object's fields
disabled until a folder is picked. It SHALL then take only the fields the object cannot exist without or
cannot change later, mark the required ones, and offer to cancel. A new user's username, display name,
given name and family name SHALL be guessed from the local part of the email, split at its first dot, each
until the administrator types into it. Creating SHALL open the new object's page; an object the caller
cannot read SHALL instead be named as created in a notice, with the list of its kind shown. A refusal SHALL
keep the form as filled, naming the field when the answer names one. A change SHALL send only the fields
that differ from the object as loaded, a cleared optional value as `null`. After creating a user, the app
SHALL send the user a sign-in when the administrator asked for it and the created user's permissions
contain `credentials`, and SHALL say so when they do not. A user SHALL be disabled and enabled from the
object's actions, with a confirmation, when the caller holds `write` on it. Members, which are users, SHALL
be picked among users only and added with an optional expiry and note, renewed and removed. A user's state
SHALL be shown as active, disabled, awaiting approval, or expired with its expiry date, and an active user's
expiry date SHALL be shown. A user awaiting approval SHALL be approved through a primary action in the
header of the user's attribute section, beside its Edit and hidden while that section is edited, with a
confirmation naming the user, when the caller holds `write` on it, whatever other state the user is in.

#### Scenario: Disable a user
- **WHEN** an administrator holding `write` on nina chooses "Disable…" among nina's actions and confirms
- **THEN** `PATCH /api/objects/{nina}` is sent with `{"enabled": false}` and nina is shown as disabled, with an offer to enable her

#### Scenario: Only changed fields
- **WHEN** an administrator renames the group `engineering-leads` to `eng-leads` and saves
- **THEN** the request body is `{"name": "eng-leads"}`

#### Scenario: Clearing an expiry
- **WHEN** an administrator empties the expiry of alice and saves
- **THEN** the request body is `{"expires_at": null}` and alice no longer expires

#### Scenario: One user created
- **WHEN** an administrator on `/admin/users/new?folder={staff}` types the email `dave.miller@acmealias.org` and creates
- **THEN** the page, titled "New user", asks for email, username, display name, given name and family name in that order, filled with `dave.miller`, `dave.miller`, `dave` and `miller`, and creating opens dave.miller's page

#### Scenario: Email without a dot
- **WHEN** an administrator on `/admin/users/new` types the email `aa@acmealias.org`
- **THEN** username, display name and given name read `aa` and the family name stays empty

#### Scenario: Typed field kept
- **WHEN** an administrator types the username `dm`, then changes the email
- **THEN** the username stays `dm` while the other guessed fields follow the email

#### Scenario: Fields wait for the folder
- **WHEN** an administrator opens `/admin/groups/new` without a folder
- **THEN** the name and description are shown disabled, and Create is not possible, until a folder is picked

#### Scenario: Client created bare
- **WHEN** an administrator creates the public client `notes` on `/admin/clients/new`
- **THEN** only client id, display name and confidentiality were asked for, and the page of `notes` opens

#### Scenario: Refused creation
- **WHEN** an administrator creates the user `erin` with an email another user has
- **THEN** the form stays as filled, with the conflict at the email field, and nothing is created

#### Scenario: Folder preselected
- **WHEN** an administrator chooses User in the "New" menu at the end of the children of `staff`
- **THEN** `/admin/users/new?folder={staff}` opens with `staff` picked

#### Scenario: New user with a sign-in mail
- **WHEN** an administrator holding `admin` recursively on `staff` creates the user `dave` there with the sign-in mail requested
- **THEN** `dave` exists and receives a sign-in mail

#### Scenario: Created object not readable
- **WHEN** frank, holding a non-recursive `create` and `read` on `contractors`, creates the user `eve` there
- **THEN** a notice names `eve` as created and not visible to him, and the Users list is shown

#### Scenario: Expired user
- **WHEN** the enabled user `yusuf` expired on 2027-03-31 and his page is opened on 2027-04-02
- **THEN** his state reads expired on 2027-03-31

#### Scenario: Approve a user
- **WHEN** an administrator holding `write` on nina, who awaits approval, opens nina, chooses "Approve…" in the header of her User section and confirms
- **THEN** `POST /api/users/{nina}/approve` is sent and nina is shown as active

#### Scenario: Approve a disabled user
- **WHEN** an administrator holding `write` on nina, who is disabled and awaits approval, opens nina
- **THEN** both "Enable…" and "Approve…" are offered

#### Scenario: Approved meanwhile
- **WHEN** an administrator confirms "Approve…" on nina after another approved her
- **THEN** nina is reloaded and shown as active, and the app says she no longer awaits approval

#### Scenario: Approve hidden while editing
- **WHEN** an administrator holding `write` on nina, who awaits approval, chooses Edit in her User section
- **THEN** Save and Cancel are offered there and "Approve…" is not, until the edit is saved or cancelled

### Requirement: Notices
The app SHALL confirm a completed action with a notice that disappears by itself after a few seconds, and
SHALL clear a notice on the next navigation, including a change of section, and when the next action starts.
A failed action SHALL be reported next to the form or row that failed, not as a notice.

#### Scenario: Stale notice
- **WHEN** an administrator creates the group `eng-admins`, sees "Created eng-admins.", and opens its Access section
- **THEN** the notice is no longer shown

#### Scenario: Next action
- **WHEN** bob sends frank a sign-in, sees the notice, and then saves a change to frank's display name
- **THEN** only the notice of the save is shown
