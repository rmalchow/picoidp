## MODIFIED Requirements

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
SHALL request the set-password email when the administrator asked for it and the created user's permissions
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

#### Scenario: New user with set-password email
- **WHEN** an administrator holding `admin` recursively on `staff` creates the user `dave` there with the set-password email requested
- **THEN** `dave` exists and receives a set-password email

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
