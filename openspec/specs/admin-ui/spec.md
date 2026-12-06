# admin-ui Specification

## Purpose
TBD - created by archiving change admin-ui. Update Purpose after archive.
## Requirements
### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise, except that, without `IDP_ADMIN_URL`, a valid idp session that holds the
password and does not meet the default's sign-in policy SHALL be sent to the step-up, `/login/mfa` with
that path as return target, when its user has a factor that would meet it, and SHALL otherwise be
answered with the page saying that the administration needs a second factor, or a passkey where the
default requires one, linking to `/profile/security`. Every response of the app SHALL carry the headers the profile app's responses
carry. One build of the app SHALL serve both layouts: every URL the app requests or links to on its own host
SHALL be host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns
it.

#### Scenario: Deep link while signed out
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /admin/objects/{id}/access` arrives without a session
- **THEN** the response redirects to `/login?return=/admin/objects/{id}/access`

#### Scenario: Deep link on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /admin/objects/{id}/access` arrives on the admin host without an admin session
- **THEN** the response redirects to the admin host's `/login?return=/admin/objects/{id}/access`

#### Scenario: Signed in
- **WHEN** a request for `/admin/objects/{id}/access` carries a valid session of the admin API's caller
- **THEN** the response is the app's entry page with `Cache-Control: no-store`

#### Scenario: Stale asset
- **WHEN** `GET /admin/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Same build, both layouts
- **WHEN** the same release image runs once with `IDP_ADMIN_URL` unset and once with it set
- **THEN** the admin app works at `<base URL>/admin/` in the first and at `<admin URL>/admin/` in the second

#### Scenario: One host, second factor to be entered
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and alice, who has a TOTP secret, opens `/admin/` with a session whose methods are `pwd`
- **THEN** the response redirects to the step-up `/login/mfa?return=/admin/`, and after her code the admin app is served

#### Scenario: One host, no second factor yet
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor, and bob, who has none, opens `/admin/` with a valid session
- **THEN** the response is the page saying that the administration needs a second factor, linking to `/profile/security`

#### Scenario: One host, passkey sign-in not counted
- **WHEN** `IDP_ADMIN_URL` is unset, the default's `passkey_synced` is `second-factor`, and alice opens `/admin/` with a session whose methods are `hwk` from her synced passkey, made before that use was lowered
- **THEN** the response redirects to `/login?return=/admin/`

#### Scenario: One host, after a profile sign-in with user verification
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor and lets `key` and `key-uv` sign in, and alice, an administrator, signed in to My profile with her security key and its PIN
- **THEN** `/admin/` serves the admin app without a further sign-in

#### Scenario: One host, after a profile sign-in without user verification
- **WHEN** in the same setting alice signed in to My profile with her security key without user verification and opens `/admin/`
- **THEN** the response redirects to `/login?return=/admin/`, whose page says that the administration requires two-step sign-in and whose passkey sign-in requests user verification as `required`, and after she signs in there with the key and its PIN the admin app is served

### Requirement: Admin app session handling
When the admin API answers 401, the app SHALL send the browser to `/login` on its own host with the current
path as the return target. The top bar SHALL show the caller's avatar and display name as one button that
opens a menu offering, in this order, "My profile" linking to the profile app, a switch to the other colour
theme labelled by the theme it switches to, and, set apart and last, "Sign out". On an admin host of its
own, "Sign out" SHALL end the session at once by posting to `/logout` on that host; otherwise it SHALL link
to `/logout`. Until the user picks a theme the app SHALL follow the system's; a link to the profile app SHALL
carry the picked theme, and a theme carried by a link from the profile app SHALL be adopted and kept. The
menu SHALL be operable by keyboard and SHALL close on Escape and on a click outside it.

#### Scenario: Session ended elsewhere
- **WHEN** alice signs out on the base host while the admin app is open on `/admin/objects/{id}/access`, and then reloads or acts on that view
- **THEN** the browser is sent to `/login?return=/admin/objects/{id}/access`

#### Scenario: Profile link on a separate host
- **WHEN** the admin app runs on `https://admin.idp.acmealias.org` with `IDP_BASE_URL` `https://www.idp.acmealias.org`
- **THEN** the menu's "My profile" links to `https://www.idp.acmealias.org/profile/`

#### Scenario: Theme switch named by its target
- **WHEN** an administrator who has not picked a theme, on a system in light mode, opens the menu and chooses "Dark mode"
- **THEN** the app turns dark, keeps dark on the next visit, and the menu then offers "Light mode"

#### Scenario: One-click sign-out on the admin host
- **WHEN** an administrator on `https://admin.idp.acmealias.org` chooses "Sign out" in the menu
- **THEN** the session ends without a confirmation page and the browser is sent to sign in again

#### Scenario: Theme carried to the profile app
- **WHEN** an administrator who picked the dark theme follows "My profile" to `https://www.idp.acmealias.org/profile/`
- **THEN** the profile app shows and keeps the dark theme

#### Scenario: Escape closes the menu
- **WHEN** the menu is open and the administrator presses Escape
- **THEN** the menu closes and the focus returns to the menu button

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view (a client's own logo, or the
generic application icon when it has none), a line below it and a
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

#### Scenario: Client headline
- **WHEN** an administrator opens `jellyfin`, which has the built-in logo `jellyfin`, and then `wiki`, which has no logo
- **THEN** `jellyfin`'s headline shows the Jellyfin logo and `wiki`'s the generic application icon, at the size of the other kinds' icons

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
Such a dialog, and the inline delete confirmation, SHALL take the keyboard focus when it opens, on its first
field or else its confirming action; Escape, Cancel or the confirmed action SHALL close it and return the
focus to the control that opened it, or to the actions menu's button when that control is gone.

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

#### Scenario: Keyboard in the actions' dialogs
- **WHEN** an administrator holding `write` on nina, who is disabled, presses Enter on "Enable…" beside her state, then Escape
- **THEN** the dialog's "Enable" takes the focus, and Escape closes the dialog and returns the focus to "Enable…"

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

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol and Lifetimes in that order, keep the client id and confidentiality read-only after
creation, show the launch URL as a link opening in a new browsing context, and change the client's
principals as their own operation, offering users, groups and folders. The principals SHALL be listed under
"Who may sign in" as entity chips, the list ending with a row adding a principal. A client without
principals SHALL be shown as admitting nobody. Protocol SHALL hold two rows, the grant types and
the groups claim, each with its label beside its controls and both labels in one column. The grant types
SHALL be shown as one row of toggles, one per grant type, in the same places whether viewed or edited; a grant type the client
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
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types and, in one field, the groups claim toggle and format, each row labelled beside its controls; Lifetimes the four lifetimes

#### Scenario: Grant types in one row
- **WHEN** an administrator holding `write` on the confidential client `wiki` chooses to edit it
- **THEN** `authorization_code`, `refresh_token`, `client_credentials` and Device flow stand side by side in one row beside the label "Grant types", each in the place it had while viewed, the first three now operable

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

### Requirement: Search and object picking
The app SHALL offer a search over the admin API's search from every view, showing matches while the
administrator types and all results under `/admin/search?q=`, linking each result to its object, and SHALL
not query without a kind with fewer than 2 characters. On every view the key "/" SHALL focus that search
without being typed, unless the focus is in a text field, select or editable element, a modifier other
than Shift is held or a dialog or pop-up menu is open. On a wide window the search SHALL be centred on
the top bar where the brand and the user menu leave room for that; otherwise, and on a narrow window, it
SHALL take the space between them. It SHALL never overlap either. Results SHALL be shown in the order the API returns.
Where an operation needs a second object, the app SHALL let the administrator pick it by search, filtered to
the kinds the operation accepts, and, where folders are accepted, from the folder tree on request; an object
on which the caller lacks the permission the operation needs on it SHALL not be pickable: search SHALL not
offer it, and the tree SHALL show it as not pickable. The folder tree SHALL show every readable folder of an
opened folder, however many objects of other kinds that folder holds. A picker SHALL offer results as soon as its field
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

#### Scenario: Many sub-folders in the tree
- **WHEN** an administrator opens `staff` in the folder tree while it holds 60 readable folders and 100 users
- **THEN** the tree shows all 60 folders under `staff` and no user

#### Scenario: Slash focuses the search
- **WHEN** an administrator on `/admin/groups` presses "/" with the focus outside any field
- **THEN** the top-bar search takes the focus and stays empty

#### Scenario: Slash typed into a field
- **WHEN** an administrator presses "/" while typing in a user's Description field
- **THEN** "/" is typed there and the top-bar search does not take the focus

#### Scenario: Slash with a menu open
- **WHEN** an administrator has opened an object's actions menu and presses "/"
- **THEN** the top-bar search does not take the focus

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section and the whole directory's under
`/admin/audit`, newest first, in pages by the admin API's cursor, each as one row of a detail control,
time, actor, action and target, in that order, the target omitted in an object's section. These views SHALL
offer a time range as a From and a To day, always shown, and a choice of any time, the last 24 hours, week
or month, or a custom range: a preset SHALL fill the days and disable them, a custom range SHALL enable them,
and any time SHALL clear them; a preset SHALL reach back from the present moment, a custom range SHALL span
whole local days. A row SHALL open on request the event's detail below it, without moving the row's
columns, as one line per field, naming referenced objects as entity chips, a pair of old and new value as a
change from one to the other, omitting empty values and abbreviating ids; the client address, where the
API returns it, SHALL be one of these lines. A target that no longer exists SHALL be marked deleted under
the name the event recorded; an event without a target SHALL show none, and an anonymous actor SHALL be
named as such. The link to the whole directory's log SHALL be offered only when a root of the caller is
the root folder with `admin` among its permissions; `/admin/audit` SHALL lead any other caller to the
Overview. An action SHALL be named in words and marked as adding, removing or changing.

#### Scenario: Whole log refused
- **WHEN** walter, holding only `read` on the root folder, opens `/admin/audit`
- **THEN** the Overview is shown

#### Scenario: Next page
- **WHEN** alice's Audit section shows a page and a next page exists, and the administrator moves to it
- **THEN** the next older events are shown

#### Scenario: Preset range
- **WHEN** an administrator chooses "Last week" on 2026-12-04
- **THEN** From shows 2026-11-27, both days are disabled, and only events of the last 7 × 24 hours are listed

#### Scenario: Custom range
- **WHEN** an administrator chooses a custom range from 2026-12-01 to 2026-12-03
- **THEN** the events from the start of 2026-12-01 up to the end of 2026-12-03, local time, are listed

#### Scenario: Change shown as a transition
- **WHEN** the detail of a `user.update` event of alice is opened, its detail holding `{"changes": {"enabled": [true, false]}}`
- **THEN** it reads `enabled` `true → false`

#### Scenario: Deleted target
- **WHEN** the whole log lists the `user.delete` event of `dave`, who no longer exists
- **THEN** the target reads `dave`, marked deleted, and is not a link

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no link to the whole directory's audit log is offered

#### Scenario: Failed sign-in shown
- **WHEN** the whole log lists a `signin.failure` event for a name that matched no user, recorded from `203.0.113.7`
- **THEN** its row names an anonymous actor, the action as a failed sign-in, and no target, and its detail shows `203.0.113.7`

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

### Requirement: Object lists
The Users, Groups, Clients and Folders sections SHALL list the readable objects of their kind as entity
chips, in pages by the admin API's cursor, with the number of matching objects and a search field querying
while the administrator types; the Users section SHALL hide inactive users unless asked to include them, and SHALL offer a filter
listing only the users awaiting approval. Each listed user SHALL show whether it has TOTP and how many passkeys, and an "Unverified" mark when its email is
not verified.
The search text and filters SHALL be part of the URL. Each section SHALL offer, in its headline, the create
page of its kind, and only when the caller holds `create` on some folder.

#### Scenario: Delegated list
- **WHEN** bob, whose only entries are on `staff/engineering`, opens Users
- **THEN** the 8 users of `staff/engineering` are listed and the count reads 8

#### Scenario: Inactive hidden
- **WHEN** an administrator opens Users while `yusuf` has expired
- **THEN** `yusuf` is not listed until inactive users are included

#### Scenario: Filter in the URL
- **WHEN** an administrator searches `ali` in Users with inactive users included and reloads
- **THEN** `/admin/users?q=ali&inactive=1` shows the same list

#### Scenario: Create page offered
- **WHEN** an administrator holding `create` on `staff` opens Groups and chooses "New group"
- **THEN** `/admin/groups/new` is shown

#### Scenario: No create page without create
- **WHEN** bob, holding `write` and `credentials` on `staff/engineering` and `create` nowhere, opens Users
- **THEN** no "New user" is offered

#### Scenario: Awaiting approval filter
- **WHEN** an administrator opens Users and chooses "Awaiting approval" while nina awaits approval
- **THEN** `/admin/users?awaiting=1` lists nina and no user who does not await approval

#### Scenario: Factors in the list
- **WHEN** an administrator opens Users while xena has only an authenticator app and walter also two passkeys
- **THEN** xena's row shows TOTP, and walter's row shows TOTP and Passkey ×2

#### Scenario: Unverified in the list
- **WHEN** an administrator opens Users while dave's email is not verified and alice's is
- **THEN** dave's row shows Unverified and alice's row does not

### Requirement: Overview
The Overview, the app's landing page, SHALL show each of the caller's roots as an entity chip with the
permissions the caller holds on it and what they allow and do not allow, the numbers of users, groups,
clients and folders as their sections list them by default (active users only; no folder above the caller's
roots), each linking to its section, and, for a caller offered the whole directory's audit log, its latest
events and the sign-in statistics card. A caller who holds no more than `read` on any root SHALL be told
that they may look but not change anything. For every caller, roots or none, the Overview SHALL show a
section "My applications" listing the caller's applications as the admin API returns them, each as a tile
with its logo or a generic application icon, its name and its launch URL's host, as a link to its launch URL
opening a new tab, laid out and behaving as the profile app's My apps, and SHALL
leave the section out when the list is empty or cannot be read. With more than 6 applications the section
SHALL offer a filter field narrowing the loaded list in the browser to the applications whose name or
launch URL contains the typed text, ignoring case, SHALL show a one-line "No applications match" in the
tiles' place when none does, and SHALL clear the field on Escape.

#### Scenario: Delegated scope stated
- **WHEN** bob, holding `write` and `credentials` recursively on `staff/engineering`, opens the admin app
- **THEN** the Overview shows `engineering` with `read`, `write` and `credentials`, and says that he cannot create, delete or move objects or grant access there

#### Scenario: Counts as the lists
- **WHEN** bob, whose root `staff/engineering` holds 8 users of whom alice is disabled and no subfolder, opens the Overview
- **THEN** it shows 7 users, as the Users list shows them, and 1 folder, his root

#### Scenario: Read-only caller
- **WHEN** walter, holding only `read` on the root folder, opens the Overview
- **THEN** it says that he may look at the whole directory without changing anything, and shows no sign-in statistics

#### Scenario: My applications
- **WHEN** carol, whom `grafana` and `wiki` admit, both with a launch URL, opens the Overview
- **THEN** a section "My applications" lists `grafana` and `wiki`, each linking to its launch URL

#### Scenario: No applications
- **WHEN** walter, whom no client with a launch URL admits, opens the Overview
- **THEN** it shows no "My applications" section

#### Scenario: Applications filtered
- **WHEN** carol, whom 8 clients with a launch URL admit, types `jelly` into the "My applications" filter, while only `jellyfin` has a name or launch URL containing it
- **THEN** the section shows only `jellyfin`

#### Scenario: No application matches
- **WHEN** carol, whom 8 clients with a launch URL admit, types `zzz` into the "My applications" filter
- **THEN** the section shows "No applications match" and no application

### Requirement: Members and memberships
The Attributes section of a group SHALL list its members, and that of a user the groups the user is a
member of, each in pages by the admin API's cursor, searchable, filterable to entries with an expiry, and
showing each entry's expiry with its note below it, apart from the member, and on a member itself its TOTP, number of passkeys and, when its email is not verified, an "Unverified" mark. The list SHALL end with a row adding entries. Adding a member SHALL
offer users only. Adding a user to groups SHALL be offered, with one optional expiry date and note for all
of them, when the caller holds `members` on a group, offering only such groups the user is not already a
member of. Several members or groups SHALL be addable at once, each refusal reported. Adding, renewing and
removing a member SHALL be confirmed by a notice. Renewing an entry SHALL open its expiry and note in an edit
row directly below the entry, at most one at a time, opening another closing the first; the edit row SHALL
take the focus, show the entry's errors, close when the entry leaves the shown page, and close on Cancel or
Escape, the focus returning to the entry's Renew button, or to the list's filter field when the entry is gone.

#### Scenario: Member and entry kept apart
- **WHEN** the member list of `sales-team` shows erin, who has a passkey, with an expiry and the note "Temporary"
- **THEN** "Passkey" is shown on erin, and "until" with the date is shown beside her with "Temporary" on the line below

#### Scenario: Add to group
- **WHEN** ivan, holding `read` on frank and `members` on the groups `engineering` and `eng-admins` and on no other group, adds frank to a group from frank's memberships list
- **THEN** only `engineering` and `eng-admins` are offered, and after choosing `eng-admins` frank is its member

#### Scenario: Several groups at once
- **WHEN** an administrator picks `oncall` and `engineering` in the row adding nina to groups, sets the expiry 2027-01-31 and adds
- **THEN** both are shown above the field while picked, two requests add nina to both groups until the end of 2027-01-31, and one notice names both

#### Scenario: Current groups not offered
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, opens the row adding bob to groups, bob being a member of both
- **THEN** no group is offered

#### Scenario: Expiring members
- **WHEN** an administrator filters the members of `wiki-editors`, whose members are alice, carol, uma and zoe, zoe until 2027-02-28, to entries with an expiry
- **THEN** only zoe is listed, with her expiry

#### Scenario: Members picker offers users only
- **WHEN** an administrator adds a member to `eng-admins` and types `eng`
- **THEN** the picker offers users matching `eng` and no group

#### Scenario: Cancel resets
- **WHEN** an administrator has picked users in the row adding members to `eng-admins` and cancels
- **THEN** the row is empty and nothing was added

#### Scenario: Factors of members
- **WHEN** an administrator opens the group `finance`, whose members are walter, with an authenticator app and two passkeys, and xena, with an authenticator app only
- **THEN** walter's row shows TOTP and Passkey ×2, and xena's row shows TOTP

#### Scenario: Unverified member
- **WHEN** an administrator opens the group `finance`, whose member xena's email is not verified
- **THEN** xena's row shows Unverified

#### Scenario: Renew in place
- **WHEN** an administrator renews zoe, until 2027-02-28, in the members of `wiki-editors`, then renews uma
- **THEN** zoe's expiry and note open in a row directly below zoe, the expiry field focused, and opening uma's closes zoe's

#### Scenario: Escape closes the renew row
- **WHEN** an administrator presses Escape in the row renewing zoe
- **THEN** the row closes, nothing is changed, and zoe's Renew button has the focus

### Requirement: Access section
The Access section SHALL offer an Incoming view, listing the entries that apply to the object, when the
caller holds `acl` on it, and, for a user, group or folder, an Outgoing view, listing the entries naming the
object as principal and those naming what the object stands for (for a user its principals under
access-control other than itself, for a group or folder the folders above it), each of the latter listed
with the group or folder it is held through, on targets the caller holds `acl` on. The Outgoing view SHALL
be offered when the caller holds `acl` on any object, and the Access section only when one of its views is.
The view SHALL be part of the URL. Each entry SHALL be shown in a row of principal, permissions and target,
in that order, the object itself marked as such where it is the principal or the target: the entries
of one principal on one target that agree in recursion and inheritance SHALL share a row, each permission
revocable on its own, the recursion stated once; an inherited entry SHALL name the folder it targets and
lead to that folder's Access section instead of offering revocation. The last row, aligned to the same
columns, SHALL be a grant row that shows the object from the start as the target in the Incoming view and as
the principal in the Outgoing view, takes the other side in its own column, and grants one or more
permissions at once, recursively only on a folder, stating for each what it allows and implies and reporting
each refusal. Grant SHALL be enabled only for a valid entry, a principal that is a user, group or folder and
at least one permission the caller holds on the target together with `acl`, and the row SHALL otherwise say
what is missing. The Incoming view SHALL show, on request, the permissions a chosen user holds on the object
with the entries granting them, in the same row layout, and, when `read` is held without an entry giving it,
that it comes from objects below. Showing an entry or its revocation SHALL not move the other rows. The
section SHALL fit a 390 px wide viewport without horizontal scrolling.

#### Scenario: Direct entry in the Outgoing view
- **WHEN** an administrator opens erin's Outgoing view, while erin holds `admin` recursively on `staff/sales` through an entry naming her and `read` through the group `sales`
- **THEN** the `admin` row shows erin's chip marked "this user" and the `read` row shows the group `sales`

#### Scenario: Grant row before the pick
- **WHEN** an administrator opens the Outgoing view of erin
- **THEN** the grant row shows erin in the principal column and a search for the target in the target column, and permissions can be chosen only once a target is picked

#### Scenario: Grant needs a permission
- **WHEN** an administrator in the Incoming view of `staff/sales` picks the group `sales` and ticks nothing
- **THEN** Grant is disabled and the row says a permission is missing

#### Scenario: Read from below explained
- **WHEN** an administrator checks bob on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** bob is shown holding `read`, through no entry, because he holds access to objects inside `staff`

#### Scenario: Inherited entry
- **WHEN** the Incoming view of alice lists the entry of `admins` targeting the root folder
- **THEN** the row names the root folder as target, leads to its Access section, and offers no revocation

#### Scenario: Outgoing within the delegation
- **WHEN** carol, holding `acl` on `staff` but not on the root folder, opens the Outgoing view of `eng-admins`, which holds `read` on `staff` and `admin` on the root folder
- **THEN** the view lists the entry on `staff` and not the one on the root folder

#### Scenario: Held through a group
- **WHEN** an administrator opens bob's Outgoing view, while bob is a member of `eng-admins`, which holds `write` and `credentials` recursively on `staff/engineering`
- **THEN** both entries are listed for bob in one row, with `eng-admins` as principal, without anything to ask for them

#### Scenario: One row per principal and target
- **WHEN** the Incoming view of `staff/engineering` lists the recursive entries `write` and `credentials` of `eng-admins` on it
- **THEN** one row shows `eng-admins` with both permissions, the recursion once, and a revocation for each permission

#### Scenario: Several permissions at once
- **WHEN** an administrator in the Outgoing view of `eng-admins` picks the folder `staff/engineering`, ticks `write` and `credentials` and "and below", and grants
- **THEN** two requests `POST /api/objects/{engineering}/acl` are sent, with `{"principal_id": "<eng-admins>", "permission": "write", "recursive": true}` and the same for `credentials`, and a notice names both

#### Scenario: Access without acl
- **WHEN** carol, holding `credentials` but not `acl` on alice and `acl` on `staff/sales`, opens `/admin/objects/{alice}/access`
- **THEN** only the Outgoing view is offered

#### Scenario: No acl anywhere
- **WHEN** bob, holding `write` and `credentials` on `staff/engineering` and `acl` on nothing, opens `/admin/objects/{alice}/access`
- **THEN** no Access section is offered and alice's Attributes section is shown

#### Scenario: Client without acl
- **WHEN** carol, holding `read` but not `acl` on the client `wiki`, opens `/admin/objects/{wiki}/access`
- **THEN** the Attributes section of `wiki` is shown and no Access section is offered

#### Scenario: Phone width
- **WHEN** the Incoming view of `staff/engineering` with four entries is shown 390 px wide
- **THEN** the page is not wider than the viewport and every revocation is reachable

### Requirement: Notices
The app SHALL confirm a completed action with a notice that disappears by itself after a few seconds, and
SHALL clear a notice on the next navigation, including a change of section, and when the next action starts.
A failed action SHALL be reported next to the form or row that failed, not as a notice.

#### Scenario: Stale notice
- **WHEN** an administrator creates the group `eng-admins`, sees "Created eng-admins.", and opens its Access section
- **THEN** the notice is no longer shown

#### Scenario: Next action
- **WHEN** bob sends frank a password reset, sees the notice, and then saves a change to frank's display name
- **THEN** only the notice of the save is shown

### Requirement: Paged lists
Every list that grows with the directory SHALL be shown one page at a time. Deviation: a client's
principals and the Access section's entries, which the admin API returns whole, are shown whole. A paged list SHALL
request from the admin API only the page it shows. A paged list SHALL be navigated with one pager at the end of its toolbar, after the list's
filters: the page size, previous, the previous page's number, the current page's number, the next page's
number, and next, in this order. The page sizes SHALL be 10, 25, 50 and 100, 25 by default, and SHALL be
offered as numbers alone. A control without a page to go to SHALL be disabled, and an absent page number
SHALL keep its place empty, so that no control moves while paging. Changing the page size, the search text
or a filter SHALL return to the first page. Every control of the pager SHALL carry an accessible name.

#### Scenario: First page
- **WHEN** an administrator opens Users while 60 active users are readable
- **THEN** the pager shows the current page 1 and the next page 2, previous is disabled, and the place of the previous page's number is empty

#### Scenario: A page in the middle
- **WHEN** an administrator moves to page 3 of a list of 35 groups shown 10 per page
- **THEN** the pager shows 2, 3 and 4, and both previous and next are enabled

#### Scenario: Exactly full last page
- **WHEN** an administrator moves to page 2 of a list of 50 clients shown 25 per page
- **THEN** next is disabled and the place of the next page's number is empty

#### Scenario: Page size changed
- **WHEN** an administrator on page 3 of Users chooses 50 as page size
- **THEN** page 1 is shown with up to 50 users

#### Scenario: Large folder
- **WHEN** an administrator opens a folder holding 60 users
- **THEN** the app requests one page of 25 of its children and shows them as 1–25 of 60

### Requirement: Attribute display
An object's attributes SHALL be shown in the same layout whether viewed or edited: every field SHALL keep
its place, its label and a box of the same height, a value that is not being edited shown in a faintly
outlined box. Fields SHALL be grouped under headings. A boolean the form can edit SHALL be shown as a
toggle, shown disabled while not editing with its value still told apart; a state the form never edits SHALL be shown as a status pill in
both modes, giving its reason as a tooltip where one is known. A disabled control, anywhere in the app,
SHALL be shown faded in text and outline, apart both from an enabled control and from a value shown
read-only. A list of values SHALL be shown one value per row beside its label; editing SHALL offer
removing each row and SHALL end the list with a row adding a value. A user's attributes SHALL be grouped
under Identity and Account. Whether a user has a second factor SHALL be shown as a mark beside the user's
name and in a Second factor section of its own, each also showing whether the user has TOTP and how many
passkeys. A user whose email is not verified SHALL carry an "Unverified" mark beside
its name and beside its email; the app SHALL offer no way to mark an email verified.

#### Scenario: Nothing moves on edit
- **WHEN** an administrator holding `write` on alice chooses to edit her attributes
- **THEN** the headings Identity and Account, the labels and their order and places are those shown before

#### Scenario: Editable boolean as toggle
- **WHEN** an administrator opens the disabled user alice without editing
- **THEN** Enabled is shown as a switched-off toggle that cannot be operated until editing starts

#### Scenario: Disabled control
- **WHEN** an administrator chooses "Last week" in the audit log
- **THEN** the From and To days are shown faded as disabled, unlike the enabled range select beside them and unlike the outlined values of an object's attributes

#### Scenario: State as pill
- **WHEN** an administrator opens or edits the disabled user alice
- **THEN** Active is shown as an "Inactive" pill whose tooltip says disabled, never as a toggle

#### Scenario: Second factor shown
- **WHEN** an administrator opens nina, who has enrolled an authenticator app
- **THEN** nina's name carries a 2FA mark and her Second factor section states that a second factor is enrolled

#### Scenario: Factors told apart
- **WHEN** an administrator opens walter, who has an authenticator app and two passkeys
- **THEN** his name carries the marks 2FA, TOTP and Passkey ×2, and his Second factor section names an authenticator app and 2 passkeys

#### Scenario: Unverified email
- **WHEN** an administrator holding `write` on dave, whose email is not verified, opens and edits dave
- **THEN** dave's name and his email carry an "Unverified" mark, and nothing offers to mark the email verified

#### Scenario: Verified email
- **WHEN** an administrator opens alice, whose email is verified
- **THEN** no "Unverified" mark is shown

#### Scenario: Value list row by row
- **WHEN** an administrator edits the client `wiki` with two redirect URIs
- **THEN** each URI is its own row with its own removal, followed by a row adding a URI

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

### Requirement: Theme editing
The default theme's Theming section and a client's Theming section SHALL show and edit the theme's
wordmark, heading, message, accent, logo and background, each as one row of a label and its field, the
same controls in the same places whether viewed or edited, read-only outside editing, so that switching
modes moves nothing. Every change, images included, SHALL be made through an edit that is saved or
cancelled as a whole: a save SHALL send only what differs from the theme as loaded, and a cancel SHALL
discard everything not yet stored, images included. The message SHALL be edited on several lines; the accent
SHALL be edited both as its hexadecimal text and through a colour picker offering preset colours and the
browser's full colour choice, a click on a preset choosing it and closing the picker. On the default,
an empty text or accent SHALL show the built-in value as its placeholder, an empty accent's swatch
that colour marked as not the theme's own. On a client, a field that inherits, a locked one included,
SHALL show the value that applies instead, the default's or the built-in one, as its value, in a look
distinct from an own value's: a dashed outline with muted text and background, an accent's swatch and
an image dimmed; where no theme sets an image it SHALL name the built-in logo or no background in that
look. Such a field SHALL tell assistive technology that it follows the default, and its shown value
SHALL never be sent. On a client, the first change typed into an inherited field, starting from the
shown value, or an accent or image picked SHALL make it the client's own; focusing a field without
changing it SHALL not, and leaving a text field empty SHALL make it inherit again. A field with an own
value that the client may override SHALL offer, while editing, a control right of the field that makes
it inherit again, an emptied field being saved as an empty string and an emptied image as its removal;
the place right of the fields SHALL be kept for that control and the lock, so that neither shifts a
field. The
default's rows SHALL carry a column of toggles headed "Clients may override", one per field, under one
header row as the Sign-in panel's, saved with the section. On a client, a field the default does not let
clients override SHALL be shown disabled in the inherited look with a lock right of it, SHALL show a kept own value as having
no effect and, while editing, SHALL offer to clear that value unless it is configured. Uploading and
removing a logo or background SHALL be offered only while editing, a picked image being shown at once and
stored only on save, and refused at once when its type or size is one the image rules refuse; each image SHALL be shown as a thumbnail in a box as wide as the text fields, the
upload and removal inside it. A configured field SHALL show its value with a lock, marked as set by
configuration and naming the variable or the settings file, SHALL offer no change, and SHALL never be
sent; a configured list of overridable fields SHALL fix the whole "Clients may override" column the same
way; a section whose fields are all configured SHALL offer no edit. A refusal SHALL be shown at the
field it names, an image's at that image, with the refusal's message; when a save stops at a refusal,
what was stored before it SHALL be shown as stored and the rest SHALL stay being edited. While a save
runs, no field, toggle, colour or image SHALL accept a change. The section
SHALL be read-only for a caller without `write` on the theme's object.

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page changes the default wordmark from empty to `ACME` and saves
- **THEN** `PATCH /api/theme` is sent with `{"wordmark": "ACME"}`

#### Scenario: Built-in value shown
- **WHEN** the default theme sets no heading and the Settings page is opened
- **THEN** the heading field is empty with the placeholder `Sign in`

#### Scenario: Default value shown
- **WHEN** the default wordmark is `ACME`, crm's theme sets none, and crm's Theming section is opened
- **THEN** crm's wordmark field shows `ACME` in the inherited look, described as following the default, and no toggle is shown

#### Scenario: Own value typed
- **WHEN** crm's theme sets no heading and an administrator holding `write` on crm edits its Theming section, types `CRM sign-in` into the heading and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with `{"heading": "CRM sign-in"}`

#### Scenario: Back to the default
- **WHEN** an administrator editing crm's Theming section uses the control right of crm's own heading `Sign in to Sales CRM` and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with `{"heading": ""}`, and the heading field shows the default's heading in the inherited look

#### Scenario: Inherited accent
- **WHEN** crm's theme sets no accent and the default accent is `#0b5cad`
- **THEN** crm's accent field shows `#0b5cad` in the inherited look, and its swatch shows `#0b5cad` dimmed

#### Scenario: Inherited value edited
- **WHEN** the default wordmark is `ACME`, crm's theme sets none, and an administrator editing crm's Theming section types ` CRM` at the end of the wordmark and saves
- **THEN** the wordmark turns to the own look with the reset control as the first character is typed, and `PATCH /api/clients/{crm}/theme` is sent with `{"wordmark": "ACME CRM"}`

#### Scenario: Own value emptied
- **WHEN** an administrator editing crm's Theming section clears the text of crm's own heading and leaves the field
- **THEN** the heading shows the default's heading in the inherited look, and a save sends `{"heading": ""}`

#### Scenario: Inherited value only focused
- **WHEN** an administrator editing crm's Theming section tabs through its inherited wordmark, heading and accent, changes the message and saves
- **THEN** the three keep the inherited look, and `PATCH /api/clients/{crm}/theme` is sent with the message alone

#### Scenario: Nothing moves on Edit
- **WHEN** an administrator opens crm's Theming section and then edits it
- **THEN** every field, thumbnail and lock stands where it stood before

#### Scenario: Override column
- **WHEN** the Settings page's Theming tab is opened
- **THEN** a header row reads "Clients may override" over one column of six toggles, one per field, the logo's and the background's in line with the texts'

#### Scenario: Override switched off
- **WHEN** an administrator edits the default's Theming section, switches off "Clients may override" for the logo and saves
- **THEN** `PATCH /api/theme` is sent with the overridable fields alone, naming every field but `logo`

#### Scenario: Locked field
- **WHEN** the default does not let clients override the accent and an administrator holding `write` on crm edits crm's Theming section
- **THEN** crm's accent field is disabled, shows the default's accent in the inherited look, and has a lock right of it

#### Scenario: Kept value shown
- **WHEN** crm keeps its own logo while the default does not let clients override the logo, and crm's Theming section is opened
- **THEN** the logo row shows the default's logo with a lock, and crm's own logo is named as having no effect

#### Scenario: Kept value cleared
- **WHEN** an administrator holding `write` on crm edits crm's Theming section of the case above, clears crm's own logo and saves
- **THEN** `DELETE /api/clients/{crm}/theme/logo` is sent, and nothing before the save

#### Scenario: Kept value not sent
- **WHEN** crm keeps its own heading while the default does not let clients override the heading, and an administrator editing crm's Theming section changes the message and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with the message alone

#### Scenario: Light accent saved
- **WHEN** an administrator saves the accent `#f59e0b`
- **THEN** it is saved, and the preview's button is filled with `#f59e0b` with black text

#### Scenario: Preset picked with one click
- **WHEN** an administrator editing the theme opens the accent's colour picker and clicks a preset
- **THEN** the accent field holds that preset's hexadecimal value and the picker is closed

#### Scenario: No upload outside editing
- **WHEN** an administrator holding `write` on crm opens crm's Theming section without editing it
- **THEN** neither upload nor removal is offered

#### Scenario: Upload on save
- **WHEN** an administrator editing crm's Theming section picks a PNG as crm's logo
- **THEN** its thumbnail is shown and nothing is sent; on save `PUT /api/clients/{crm}/theme/logo` is sent with the file as body and `Content-Type: image/png`

#### Scenario: Upload cancelled
- **WHEN** an administrator editing the default's Theming section picks a background and cancels
- **THEN** nothing is sent and the previous background is shown

#### Scenario: Image too large
- **WHEN** an administrator editing the default's Theming section picks a 3 MiB JPEG as the background
- **THEN** the refusal is shown at the background at once, and nothing is sent

#### Scenario: Image refused
- **WHEN** an administrator editing the default's Theming section picks a PNG declaring 30000×30000 pixels as the background, types a new heading and saves
- **THEN** the refusal is shown at the background, the previous background stays stored, and the typed heading is still being edited and not sent

#### Scenario: Partial save cancelled
- **WHEN** an administrator editing crm's Theming section picks a logo, picks a background the server refuses, saves, and then cancels
- **THEN** crm's new logo stays stored and shown, and the refused background is discarded

#### Scenario: No change while saving
- **WHEN** an administrator editing the default's Theming section saves and the answer has not yet arrived
- **THEN** every text field is read-only, and neither the swatch, a "Clients may override" toggle nor Upload can be used

#### Scenario: Another client
- **WHEN** an administrator editing crm's heading follows a link to `wiki`'s Theming section
- **THEN** wiki's theme is shown, not being edited, and nothing typed or picked for crm is shown or sent

#### Scenario: Read-only theme
- **WHEN** carol, holding `read` but not `write` on `crm`, opens its Theming section
- **THEN** its own and inherited values, each in its look, and its locks are shown, and neither editing, uploading nor removing is offered

#### Scenario: Delegated administrator
- **WHEN** carol, holding `write` on crm and nothing on the root folder, opens crm's Theming section
- **THEN** the section is shown with the default's values in the inherited look

#### Scenario: Configured accent
- **WHEN** `IDP_SETTING_ACCENT=#0b5cad` is set and an administrator holding `write` on the root folder edits the default's Theming section, changes the wordmark and saves
- **THEN** the accent shows `#0b5cad` with a lock, marked as set by `IDP_SETTING_ACCENT`, offers no change, and `PATCH /api/theme` is sent with the wordmark alone

#### Scenario: Lock kept after a save
- **WHEN** the save of the case above is answered
- **THEN** the accent still shows `#0b5cad` with the lock, marked as set by `IDP_SETTING_ACCENT`

#### Scenario: Configured client heading
- **WHEN** the settings file sets `clients.crm.heading` and an administrator holding `write` on `crm` edits its Theming section
- **THEN** the heading shows the configured value marked as set by the settings file, and offers no control to empty it

#### Scenario: Configured logo
- **WHEN** the default's logo is configured and the default's Theming section is edited by an administrator holding `write` on the root folder
- **THEN** the logo's thumbnail is shown, marked as set by configuration, and neither upload nor removal is offered

#### Scenario: Configured overrides
- **WHEN** the settings file sets `default.theme_overridable: [heading]` and the default's Theming section is edited
- **THEN** the "Clients may override" header carries the lock marked as set by the settings file, and no toggle of its column can be changed

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the logo, or else the built-in logo
drawn in the shade of the accent that the light-scheme sign-in page draws it in; the heading; the message with its line
breaks; a button filled with the accent, with the text colour the accent contrast rule gives;
the background; the page title the wordmark gives; and, in a client's preview only, the client band at the
top of the card with the client's stored logo, or the generic application icon, and display name. A client's preview SHALL merge its theme over the
default theme and the built-in look field by field, taking a field the default does not let clients
override from the default. While the theme is edited, the preview SHALL show the edited values, picked
images included. The preview SHALL be a row of the section's fields, labelled "Preview" as the fields
are, the preview as wide as the fields, its page keeping its proportions as it scales.

#### Scenario: Merged preview
- **WHEN** the default theme has the wordmark `ACME`, the message `Use your company account.` and a logo, and crm's theme has the heading `Sign in to Sales CRM`, the accent `#c2410c` and its own logo
- **THEN** crm's preview shows crm's logo, `Sign in to Sales CRM`, `Use your company account.`, a button filled with `#c2410c`, and the title `Sign in · ACME`

#### Scenario: Locked field previewed
- **WHEN** the case above holds except that the default does not let clients override the logo
- **THEN** crm's preview shows the default's logo

#### Scenario: Nothing stored
- **WHEN** no theme is stored and the Settings page is opened
- **THEN** the preview's header shows the built-in logo in `#0b5cad` and not the word `PicoIDP`, and the preview shows the heading `Sign in`, no message, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

#### Scenario: Edited values previewed
- **WHEN** an administrator editing crm's theme types the heading `CRM sign-in` without saving
- **THEN** the preview shows `CRM sign-in`

#### Scenario: Picked image previewed
- **WHEN** an administrator editing crm's theme picks a background without saving
- **THEN** the preview shows that background

#### Scenario: Preview aligned
- **WHEN** the Settings page's Theming tab is opened
- **THEN** "Preview" stands in the label column, and the preview's left and right edges line up with the wordmark field's, the "Clients may override" column beside it empty

#### Scenario: No embedded page
- **WHEN** a Theming section is shown
- **THEN** the preview contains no frame and loads nothing but the theme's images, images picked in the edit and, in a client's preview, the client's logo

#### Scenario: Light accent previewed
- **WHEN** neither the default theme nor crm's has a logo and an administrator editing crm's theme types the accent `#f59e0b`
- **THEN** the preview's button is filled with `#f59e0b` with black text, and its built-in logo is drawn in the darker shade the sign-in page uses

#### Scenario: Client band previewed
- **WHEN** crm, named `Sales CRM` with the built-in logo `odoo`, has its Theming section opened, and the Settings page's Theming tab is opened
- **THEN** crm's preview begins its card with a band showing that logo and `Sales CRM` above the heading, and the default theme's preview shows no band

### Requirement: Sign-in policy editing
The default's sign-in policy and a client's SHALL each be shown in two sections, "Sign-in strength",
holding Required sign-in and the passkey table, and "Sign-up", holding Allow sign-up, Require approval
and the sign-up folder, each edited through an edit that is saved or cancelled as a whole, a save
sending only that section's fields that differ from the policy as loaded. Each section SHALL be shown
as bands: Sign-in strength as one band for Required sign-in and one, headed "Which passkeys count",
for the passkey table, and Sign-up as one band. Each band SHALL carry its explanation, saying what its
rows govern and what their steps mean, in its left third, and its rows, each a label and its
controls, in its right two thirds; where the panel is too narrow for both, the explanation SHALL be
shown above the rows. The rows of every band of a page SHALL share one set of columns, so that each
column lines up across all bands and both sections. The same controls SHALL be shown in the same
places outside and during editing, disabled outside editing, so that switching modes moves nothing: a
boolean as a toggle; Required sign-in, which shows Require MFA and Require passkey as one row, as a
bar of the steps Password, TOTP and Passkey; and each of the four kinds of passkey answer as a bar of
the steps Not accepted, Second factor and Sign-in; a bar filled from its first step up to the chosen
one and choosing the step clicked, its steps named above its column. Choosing Password SHALL set
neither requirement, TOTP `require_mfa` alone, and Passkey both; the explanation of Required sign-in
SHALL say that a passkey used as second factor also satisfies TOTP. The default's rows SHALL have a
value column and a column of toggles headed "Clients may override", the one of Required sign-in naming
both of its fields, with no mark for a built-in value. A client's rows SHALL have a column "Default",
always disabled, showing the default's effective values, and a column "This client" whose controls
also have a state following the default, shown as an empty outline and saved as `null` (for Required
sign-in, both fields `null`): a toggle cycling through following the default, off and on, and a bar
with a separate control to follow the default; a row the default does not let clients override,
Required sign-in where it does not let them override either of its fields, SHALL be shown as the
empty outline with a lock and SHALL NOT be changeable, SHALL show a kept own value as having no
effect and, to a caller with `write`, SHALL offer to clear that value unless it is configured. Every
such control SHALL have an accessible name and announce its state, a bar being a radio group. The
panel SHALL NOT scroll inside. Saving the default with Required sign-in raised or a passkey use
lowered SHALL first ask for confirmation that it applies to the administration at once and may
require signing in again. A configured field SHALL show its value with a lock, marked as set by
configuration and naming the variable or the settings file, in a disabled control, and SHALL never be
sent; a configured `overridable` SHALL fix the whole "Clients may override" column the same way; a
section whose fields are all configured SHALL offer no edit. The sign-up folder SHALL be shown as the
folder, as none, or as deleted, and SHALL be picked among the folders on which the caller holds
`create`; on the default it SHALL be clearable, and on a client clearing it SHALL follow the default.
The Sign-up section SHALL warn when sign-up is effectively on without an existing sign-up folder,
SHALL on a client warn when its principals do not admit users of its effective sign-up folder, and
SHALL name, while sign-up is effectively on, the clients that admit users of the effective sign-up
folder; these warnings and that note SHALL stand above the band's rows, in its right two thirds. The
"Which passkeys count" band SHALL warn below its rows, outside and during editing and following the
values being edited, when the Required sign-in that applies demands a second factor and a kind of
passkey answer without user verification is at Sign-in in the uses that apply, that such a passkey
alone cannot meet two-step sign-in; on a client, the values that apply SHALL be its own where it sets
them and may, the default's otherwise. A refusal SHALL be shown at the field it
names; both sections SHALL be read-only for a caller without `write` on the policy's object.

#### Scenario: Passkey without user verification at Sign-in under two-step sign-in
- **WHEN** the default requires a second factor and an administrator editing its Sign-in strength chooses Sign-in for the security key row without verification
- **THEN** the band warns at once that such a passkey alone cannot meet two-step sign-in, and the warning goes when Required sign-in is set to Password

#### Scenario: Warning by the inherited values
- **WHEN** the default requires a second factor and lets `synced` sign in, and crm sets neither, and crm's Sign-in strength section is opened
- **THEN** it shows the warning without being edited

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page edits Sign-in strength, switches on "Clients may override" for Required sign-in and saves
- **THEN** `PATCH /api/policy` is sent with the overridable fields alone, naming `require_mfa` and `require_passkey`

#### Scenario: Same controls in both modes
- **WHEN** the Settings page is opened and an administrator then edits Sign-in strength
- **THEN** the same toggles and bars are shown in the same places before and after, disabled before

#### Scenario: Explanation beside the controls
- **WHEN** the Settings page is opened in a window wide enough for both
- **THEN** each band's explanation is shown in its left third, beside the band's rows

#### Scenario: Override column lined up
- **WHEN** the Settings page is opened
- **THEN** the "Clients may override" toggles of Required sign-in, of the passkey rows and of the Sign-up rows stand in one column

#### Scenario: Narrow panel
- **WHEN** a client's Sign-in tab is opened in a pane too narrow for the thirds
- **THEN** each band's explanation is shown above its rows, and nothing scrolls inside the panel

#### Scenario: Required sign-in steps named
- **WHEN** the Settings page is opened
- **THEN** the Required sign-in bar's steps are named Password, TOTP and Passkey above it, and its explanation says that a passkey used as second factor also satisfies TOTP

#### Scenario: Built-in value shown
- **WHEN** the default sets no `require_mfa` and no `passkey_key`, and the Settings page is opened
- **THEN** Required sign-in is filled up to Password and the security key row without verification up to Second factor, neither marked as built-in

#### Scenario: Default followed
- **WHEN** the default requires a second factor and lets clients override Required sign-in, crm sets nothing, and crm's Sign-in strength section is opened
- **THEN** the Default column's bar is filled up to TOTP and crm's own bar is an empty outline announced as following the default

#### Scenario: Own value saved
- **WHEN** an administrator holding `write` on crm edits Sign-in strength, chooses Passkey in crm's own Required sign-in and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": true, "require_passkey": true}`

#### Scenario: Back to the default
- **WHEN** crm's own Allow sign-up is on, and an administrator clicks it once and saves
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"allow_signup": null}`

#### Scenario: Passkey use chosen
- **WHEN** the default lets clients override `passkey_synced_uv`, and an administrator holding `write` on hr chooses Second factor in the synced passkey row with verification and saves
- **THEN** `PATCH /api/clients/{hr}/policy` is sent with `{"passkey_synced_uv": "second-factor"}`

#### Scenario: Locked field
- **WHEN** the default requires a second factor without letting clients override it, crm's own `require_mfa` is off, and an administrator holding `write` on crm edits crm's Sign-in strength section
- **THEN** crm's own Required sign-in is an outline with a lock that cannot be changed, and crm's own value is shown as having no effect

#### Scenario: Confirmation on the default
- **WHEN** an administrator raises the default's Required sign-in to Passkey and saves
- **THEN** nothing is sent until the administrator confirms that it applies to the administration at once

#### Scenario: Confirmation for a lowered use
- **WHEN** an administrator changes the default's synced passkey row with verification from Sign-in to Second factor and saves
- **THEN** nothing is sent until the administrator confirms

#### Scenario: Locked value cleared
- **WHEN** crm keeps its own `require_mfa` off while Required sign-in is locked, and an administrator holding `write` on crm chooses "Clear" on that row
- **THEN** `PATCH /api/clients/{crm}/policy` is sent with `{"require_mfa": null}`, and the row no longer shows a kept value

#### Scenario: Read-only policy
- **WHEN** carol, holding `read` but not `write` on crm, opens its Sign-in strength and Sign-up sections
- **THEN** its values are shown in disabled controls and no editing is offered

#### Scenario: Sign-up folder picked
- **WHEN** an administrator edits the default's Sign-up section, picks the folder `signups` and saves
- **THEN** `PATCH /api/policy` is sent with `{"signup_folder_id": "<signups>"}`

#### Scenario: Sign-up on without a confirmation
- **WHEN** an administrator switches on the default's Allow sign-up and saves
- **THEN** `PATCH /api/policy` is sent without a confirmation being asked

#### Scenario: Not admitted
- **WHEN** wiki's effective Allow sign-up is on, its effective sign-up folder is `signups`, and wiki's principals do not admit users of `signups`
- **THEN** wiki's Sign-up section warns that users who sign up cannot sign in to wiki

#### Scenario: Clients named
- **WHEN** the default's Allow sign-up is on, its sign-up folder is `/people/signups`, and wiki's principals list `/people`
- **THEN** the default's Sign-up section says, above its rows, that users who sign up can sign in to wiki

#### Scenario: Sign-up without folder
- **WHEN** the default's Allow sign-up is on and its sign-up folder was deleted
- **THEN** the folder is shown as deleted and the Sign-up section warns that nobody can sign up

#### Scenario: Configured requirement
- **WHEN** `IDP_SETTING_REQUIRE_MFA=true` is set and an administrator holding `write` on the root folder edits the default's Sign-in strength section
- **THEN** Required sign-in shows its value disabled with a lock, marked as set by `IDP_SETTING_REQUIRE_MFA`

#### Scenario: Configured overridable
- **WHEN** the settings file sets `default.overridable` and the default's sections are edited
- **THEN** no "Clients may override" toggle can be changed, and the column is marked as set by the settings file

#### Scenario: Configured client value under a lock
- **WHEN** the settings file sets `clients.crm.allow_signup: true` while the stored default does not let clients override `allow_signup`, and an administrator holding `write` on crm opens its Sign-up section
- **THEN** crm's own Allow sign-up is an outline with a lock, crm's value on is shown as having no effect and as set by the settings file, and no "Clear" is offered

### Requirement: Dates in the browser's time zone
The app SHALL show times and dates in the browser's time zone, times found in an audit event's detail
included, except days of daily statistics, which SHALL be UTC days and SHALL be shown as such. An expiry SHALL be picked as a day and sent as the instant that ends that day in the browser's
time zone (23:59:59 local), and SHALL be shown as the local day of its instant.

#### Scenario: Expiry picked
- **WHEN** an administrator in a browser set to Europe/Berlin picks 2027-01-31 as alice's expiry and saves
- **THEN** the request body is `{"expires_at": "2027-01-31T22:59:59.000Z"}`

#### Scenario: Expiry shown
- **WHEN** alice's expiry is `2027-01-31T22:59:59Z` and her page is opened in a browser set to Europe/Berlin
- **THEN** the expiry reads 2027-01-31

#### Scenario: Time in an audit detail
- **WHEN** the detail of a `user.update` event holding `{"changes": {"expires_at": [null, "2027-01-31T23:30:00Z"]}}` is opened in a browser set to Europe/Berlin
- **THEN** the new value reads 2027-02-01 00:30:00

#### Scenario: Daily statistics in UTC days
- **WHEN** an administrator in a browser set to Europe/Berlin opens `/admin/statistics` and chooses 30 days
- **THEN** each value is labelled with its UTC day and the view says that days are UTC days

### Requirement: Admin app accent
The admin app SHALL take its primary colour, from which buttons, links, selection and the top bar's logo
are drawn, from the default theme's effective accent, through the theme stylesheet the idp serves, with
the shades and the text colour on fills the idp derives there, none stored. Without an effective default accent,
every colour of the app SHALL be the built-in one. In both colour schemes, text drawn in or on a shade of
the accent SHALL have a contrast of at least 4.5:1, and a graphic at least 3:1, against what it is drawn
on. A changed accent SHALL apply at the app's next load.

#### Scenario: Accent set
- **WHEN** the default theme's accent is `#c64600` and the admin app is opened in the light colour scheme
- **THEN** its primary buttons are filled with `#c64600`, and the top bar's logo is drawn in a shade of `#c64600` with at least 3:1 against the top bar

#### Scenario: Light accent
- **WHEN** the default theme's accent is `#f59e0b` and the admin app is opened in the light colour scheme
- **THEN** its primary buttons are filled with `#f59e0b` with black text, and its links and the text drawn in the accent are a darker shade with at least 4.5:1 against what they are drawn on

#### Scenario: Dark scheme
- **WHEN** the default theme's accent is `#c64600` and the admin app is opened in the dark colour scheme
- **THEN** its primary colour is a lighter shade of `#c64600` with at least 3:1 against the page, and the text on its primary buttons has at least 4.5:1 against them

#### Scenario: No accent
- **WHEN** neither the default theme nor the configuration sets an accent
- **THEN** the admin app's colours are the built-in ones, unchanged

#### Scenario: Configured accent
- **WHEN** `IDP_SETTING_ACCENT=#0f766e` is set and the admin app is opened
- **THEN** its primary buttons are filled with `#0f766e` in the light scheme

#### Scenario: Profile app unaffected
- **WHEN** the default theme's accent is `#c64600` and the profile app is opened
- **THEN** the profile app's colours are the built-in ones

### Requirement: Sign-in statistics
For a caller offered the whole directory's audit log, the Overview SHALL show a card with the numbers
of successful sign-ins, failed sign-ins, second-factor failures and throttle refusals of the last 24
hours and a chart of them per hour, and SHALL offer from it a view at `/admin/statistics` with a choice
of the last 24 hours, 7 days, 30 days or 13 months, showing a larger chart and the total of every
counted step and outcome for the period. When the statistics cannot be read, the card SHALL NOT be
shown. `/admin/statistics` SHALL lead any other caller to the Overview.

#### Scenario: Card for a root administrator
- **WHEN** an administrator holding `admin` recursively on the root folder opens the Overview after 31 sign-ins and 4 failed sign-ins in the last 24 hours
- **THEN** the card shows 31 successful and 4 failed sign-ins and a chart of the last 24 hours

#### Scenario: Longer period
- **WHEN** that administrator opens the card's view and chooses 13 months
- **THEN** the view shows daily values for the last 13 months and the totals of every counted step and outcome

#### Scenario: Delegate
- **WHEN** carol, whose roots lie below `staff`, opens the Overview or `/admin/statistics`
- **THEN** no statistics are shown, and `/admin/statistics` shows the Overview

### Requirement: Attributions link
Every view of the admin app SHALL end, in the content column, with a footer holding in this order a link
"Documentation" to the documentation site on the base host, a link "GitHub" with the GitHub mark to the
project's public repository opening in a new browsing context without opener or referrer, and a link
"Attributions" to `/attributions` on the app's own host.
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and an administrator opens any view of the admin app
- **THEN** the view ends with "Documentation" linking `/docs/` on the base host, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions` on the admin host

#### Scenario: Long view
- **WHEN** an administrator opens a view longer than the window, such as the audit log
- **THEN** the footer follows the end of the content and is seen only after scrolling down

