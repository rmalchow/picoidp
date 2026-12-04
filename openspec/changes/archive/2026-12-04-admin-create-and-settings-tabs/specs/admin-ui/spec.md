## MODIFIED Requirements

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view, a line below it and a
tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; Theming and Sign-in for a client; and Audit, in that order. The Attributes section of a group SHALL list its members, that of a user
its memberships, and that of a folder its readable children of every kind in one paged list, ending, when
the caller holds `create` on the folder, with a "New" menu listing the kinds, each opening the create page
of its kind with that folder preselected. A folder page
SHALL show no folder tree. A section path that the object does not offer SHALL lead to its Attributes. The
location of a readable object SHALL be shown as the folders above it, from the root folder; an object the
caller cannot read SHALL be shown without a location. An object the API answers with 404 SHALL be shown as
not existing or not visible, without distinguishing the two. A folder whose listing is empty SHALL be stated
to be empty. A caller without roots SHALL be told that there is nothing the account may administer, with a
link to the profile app.

#### Scenario: Folder page
- **WHEN** an administrator holding `create` on `staff` opens it
- **THEN** its Attributes show its name and one list of its children `engineering`, `sales` and its users and groups, ending with a "New" menu offering a folder, user, group or client in `staff`, and no folder tree is shown

#### Scenario: Old section path
- **WHEN** an administrator opens `/admin/objects/{alice}/memberships`
- **THEN** alice's Attributes section is shown, listing her memberships

#### Scenario: No Memberships for a group
- **WHEN** an administrator opens `/admin/objects/{wiki-editors}/memberships`
- **THEN** the Attributes section of `wiki-editors` is shown, listing its members and no memberships

#### Scenario: Location below the delegation
- **WHEN** bob, holding entries only on `staff/engineering`, opens alice in `staff/engineering`
- **THEN** her location reads `Directory › staff › engineering`

#### Scenario: Audit log under Administration
- **WHEN** an administrator holding `admin` on the root folder opens the admin app
- **THEN** the sidebar lists Audit log and Settings, in that order, under the heading "Administration"

#### Scenario: Nothing under Administration
- **WHEN** walter, holding only `read` on the root folder, opens the admin app
- **THEN** the sidebar shows neither the heading "Administration" nor Audit log nor Settings

#### Scenario: Client sections
- **WHEN** an administrator holding `read` but not `acl` on the client `crm` opens it
- **THEN** its sections are Attributes, Theming, Sign-in and Audit, in that order

#### Scenario: No Theming for a user
- **WHEN** an administrator opens `/admin/objects/{alice}/theming`
- **THEN** alice's Attributes section is shown and no Theming section is offered

#### Scenario: Content in the same place
- **WHEN** an administrator goes from Users to alice, whose page shows tabs once she is loaded
- **THEN** the content of both pages starts at the same height, and it does not move when alice's name and tabs arrive

#### Scenario: Nothing to administer
- **WHEN** dave, who holds no ACL entry, opens the admin app
- **THEN** the app says there is nothing this account may administer and links to the profile app

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing second factors, an avatar or a theme image, and rotating a secret SHALL require a confirmation.
Deleting an object SHALL be confirmed inline in the object's actions menu, which SHALL state the
consequence of deleting an object of its kind; the menu's other actions SHALL be confirmed in a dialog.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a password reset and removing second factors, and offers neither editing, deleting nor moving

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
expiry date SHALL be shown. A user awaiting approval SHALL be approved from the object's header, with a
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
- **WHEN** an administrator holding `write` on nina, who awaits approval, opens nina, chooses "Approve…" and confirms
- **THEN** `POST /api/users/{nina}/approve` is sent and nina is shown as active

#### Scenario: Approve a disabled user
- **WHEN** an administrator holding `write` on nina, who is disabled and awaits approval, opens nina
- **THEN** both "Enable…" and "Approve…" are offered

#### Scenario: Approved meanwhile
- **WHEN** an administrator confirms "Approve…" on nina after another approved her
- **THEN** nina is reloaded and shown as active, and the app says she no longer awaits approval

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
SHALL be shown on the create page until the administrator continues to the client's page.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types and, in one field, the groups claim toggle and format; Lifetimes the four lifetimes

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

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query without a kind with fewer than 2 characters. Results SHALL be shown in the order the API returns.
Where an operation needs a second object, the app SHALL let the administrator pick it by search, filtered to
the kinds the operation accepts, and, where folders are accepted, from the folder tree on request; an object
on which the caller lacks the permission the operation needs on it SHALL not be pickable: search SHALL not
offer it, and the tree SHALL show it as not pickable. A picker SHALL offer results as soon as its field
takes the focus, before any typing. Results SHALL float over the page without moving it, and SHALL close on
Escape, when the focus leaves the field and on a click outside them. A folder tree opened on request SHALL
float and close in the same way; a picker that opens with its tree shown SHALL show it in place. Objects
picked for one operation SHALL be shown above the picker's field.

#### Scenario: Search by email
- **WHEN** an administrator searches for `alice@acme`
- **THEN** alice is listed and links to `/admin/objects/{alice}/attributes`

#### Scenario: Matches while typing
- **WHEN** an administrator types `ali` into the search field and pauses, while `admin` has the email `admin@acmealias.org`
- **THEN** alice is offered and `admin` is not, and choosing her opens `/admin/objects/{alice}/attributes`

#### Scenario: Results on focus
- **WHEN** an administrator puts the focus into the field adding members to `eng-admins`
- **THEN** users are offered before anything is typed, over the members listed below, which do not move

#### Scenario: Closed by a click outside
- **WHEN** a picker's results are open and the administrator clicks elsewhere on the page
- **THEN** the results close

#### Scenario: Browse moves nothing
- **WHEN** an administrator on `/admin/users/new` chooses "Browse" in the folder picker
- **THEN** the folder tree is shown over the fields below, which do not move, and closes on a click outside

#### Scenario: Tree shown in place
- **WHEN** an administrator chooses Move among an object's actions
- **THEN** the dialog shows the folder tree in place, below the picker's field

#### Scenario: Root folder as destination
- **WHEN** an administrator moves a folder and picks the root folder from the tree
- **THEN** the move request names the root folder

#### Scenario: Target without acl
- **WHEN** carol picks a grant target in alice's Outgoing view and searches `wiki`, while she holds `read` but not `acl` on the group `wiki-editors`
- **THEN** `wiki-editors` is not offered

### Requirement: Settings page
The app SHALL offer a Settings page, and its sidebar entry, only when a root of the caller is the root
folder with `write` among its permissions; every Settings path SHALL lead any other caller to the
Overview. The page SHALL open with the page head of every page and SHALL show its settings as tabs, as a
client's page does, each under `/admin/settings/{tab}` with its own editing: Sign-in, editing the default
sign-in policy, then Theming, editing the default theme. `/admin/settings`, and a tab the page does not
offer, SHALL open Sign-in.

#### Scenario: Root-folder writer
- **WHEN** tess, holding only `write` on the root folder, opens the admin app and chooses Settings
- **THEN** the sidebar lists Settings under "Administration" and no Audit log, and `/admin/settings/sign-in` shows the tabs Sign-in and Theming with the default sign-in policy

#### Scenario: Theming tab
- **WHEN** tess chooses the Theming tab on the Settings page
- **THEN** `/admin/settings/theming` shows the default theme and no sign-in policy

#### Scenario: Settings path without a tab
- **WHEN** tess opens `/admin/settings`
- **THEN** `/admin/settings/sign-in` is shown

#### Scenario: Settings refused
- **WHEN** walter, holding only `read` on the root folder, opens `/admin/settings/theming`
- **THEN** the Overview is shown

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no Settings entry is offered
