# admin-ui Specification

## Purpose
TBD - created by archiving change admin-ui. Update Purpose after archive.
## Requirements
### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
admin session of the admin API's caller, and SHALL otherwise start the admin entry, `/admin/login` on
the same host with that path and its query as the return target, in both layouts; a session that falls short of the
admin app's effective requirement is stepped up, or sent to the enrolment, by the authorization of that entry. Every
response of the app SHALL carry the headers the profile app's responses carry. One build of the app
SHALL serve both layouts: every URL the app requests or links to on its own host SHALL be
host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns it.

#### Scenario: Deep link while signed out
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /admin/objects/{id}/access` arrives without an admin session
- **THEN** the response redirects to `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Deep link on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /admin/objects/{id}/access` arrives on the admin host without an admin session
- **THEN** the response redirects to the admin host's `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Signed in
- **WHEN** a request for `/admin/objects/{id}/access` carries a valid admin session of the admin API's caller
- **THEN** the response is the app's entry page with `Cache-Control: no-store`

#### Scenario: Stale asset
- **WHEN** `GET /admin/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Same build, both layouts
- **WHEN** the same release image runs once with `IDP_ADMIN_URL` unset and once with it set
- **THEN** the admin app works at `<base URL>/admin/` in the first and at `<admin URL>/admin/` in the second

#### Scenario: Second factor to be entered
- **WHEN** the server requires no second factor, and alice, who has a TOTP secret, enters the admin app while her browser holds a session for My profile only
- **THEN** the entry's authorization sends her to the sign-in page, which asks her password and her code, and the admin app is then served

#### Scenario: No second factor yet
- **WHEN** `second_factor_methods` is `[totp, passkey]`, and bob, who has none, enters the admin app while his browser holds no session for it
- **THEN** after his password the sign-in asks him to add an authenticator app or a passkey, and only then is the admin app served

#### Scenario: After a passwordless sign-in
- **WHEN** `passkey_first_factor` is on, `admin_refuse_passkey_alone` is off, and alice, an administrator, signed in for the admin app with her security key and its PIN a minute ago and holds no admin session
- **THEN** `/admin/` serves the admin app after the entry's redirects, without a form, whatever second-factor methods are on

#### Scenario: Signed in to My profile only
- **WHEN** alice signed in to My profile a minute ago and her browser holds no session for the admin app
- **THEN** `/admin/` leads, after the entry's redirects, to the sign-in page

#### Scenario: Deep link keeps its query
- **WHEN** `GET /admin/audit?from=2026-12-01` arrives without an admin session
- **THEN** the response redirects to `/admin/login` with the return target `/admin/audit?from=2026-12-01`

### Requirement: Admin app session handling
When the admin API answers a read with 401, the app SHALL send the browser to `/admin/login` on its own
origin with the current path as the return target, but not twice within 15 seconds: then it SHALL
instead say that the administration could not be entered and offer to try again. When it answers a write with 401, the app SHALL
keep the page and anything entered in it, and SHALL show a notice that the administration session has
ended with a link that enters the administration again in a new tab; the notice SHALL go once a later
request succeeds. The top bar SHALL show the caller's avatar and display name as one button that opens
a menu offering, in this order, "My profile" linking to the profile app, a switch to the other colour
theme labelled by the theme it switches to, and, set apart and last, "Sign out", which SHALL end the
admin session and the admin app's session at once by posting to `/admin/logout` on the app's own
origin, in both layouts, and land on the sign-in page. Until the
user picks a theme the app SHALL follow the system's; a link to the profile app SHALL carry the picked
theme, and a theme carried by a link from the profile app SHALL be adopted and kept. The menu SHALL be
operable by keyboard and SHALL close on Escape and on a click outside it. Before that button the top bar SHALL show the
language menu (platform, App languages), storing a choice through `PATCH /api/session` on the app's own
origin.

#### Scenario: Session ended elsewhere
- **WHEN** alice ends her session for the admin app in My profile while the admin app is open on `/admin/objects/{id}/access`, and then reloads that view
- **THEN** the browser is sent to `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Unsaved form kept
- **WHEN** alice's admin session ended an hour ago and she saves an edited display name
- **THEN** the page and her edit stay, a notice offers to enter the administration again in a new tab, and saving again after that succeeds and removes the notice

#### Scenario: Profile link on a separate host
- **WHEN** the admin app runs on `https://admin.idp.acmealias.org` with `IDP_BASE_URL` `https://www.idp.acmealias.org`
- **THEN** the menu's "My profile" links to `https://www.idp.acmealias.org/profile/`

#### Scenario: Theme switch named by its target
- **WHEN** an administrator who has not picked a theme, on a system in light mode, opens the menu and chooses "Dark mode"
- **THEN** the app turns dark, keeps dark on the next visit, and the menu then offers "Light mode"

#### Scenario: One-click sign-out
- **WHEN** an administrator chooses "Sign out" in the menu, on one host or on an admin host of its own
- **THEN** the admin session and the session for the admin app end without a confirmation page, the browser lands on the sign-in page whose return target is the admin app's authorization request, and the session for My profile stays

#### Scenario: Theme carried to the profile app
- **WHEN** an administrator who picked the dark theme follows "My profile" to `https://www.idp.acmealias.org/profile/`
- **THEN** the profile app shows and keeps the dark theme

#### Scenario: Escape closes the menu
- **WHEN** the menu is open and the administrator presses Escape
- **THEN** the menu closes and the focus returns to the menu button

#### Scenario: Entry without a session
- **WHEN** the admin app is sent to `/admin/login`, comes back, and its next read is again answered with 401 within 15 seconds
- **THEN** the browser stays on the page, which says that the administration could not be entered

#### Scenario: Language chosen in the admin app
- **WHEN** alice chooses "Deutsch" in the admin app's language menu on the admin host
- **THEN** the app turns German without a reload and `PATCH /api/session` on the admin host carries `{"language":"de"}`

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Approvals (the Pending approvals page) only when offered, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of a minimum
height holding a breadcrumb row, a headline carrying the icon of its kind or view (a client's own logo, or the
generic application icon when it has none) and, on its right, the actions of the page (such as "New"), a line below it
and a tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. A row SHALL grow
beyond its minimum height only when its content needs the room, as a very long title may push the content below down;
the rows SHALL NOT overlap or lose their place in the order above. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; Theming for a client; and Audit, only when the object's permissions include `admin`, in that order. The Attributes section of a group SHALL list its members, that of a user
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
- **WHEN** an administrator holding `admin` on the client `crm` opens it
- **THEN** its sections are Attributes, Access, Theming and Audit, in that order

#### Scenario: No Audit without admin
- **WHEN** carol, holding `write` and `acl` but not `admin` on the group `wiki-editors`, opens `/admin/objects/{wiki-editors}/audit`
- **THEN** its Attributes section is shown, and its sections are Attributes and Access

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
- **WHEN** an administrator opens `jellyfin`, which has an uploaded logo, and then `wiki`, which has no logo
- **THEN** `jellyfin`'s headline shows the Jellyfin logo and `wiki`'s the generic application icon, at the size of the other kinds' icons

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. Another user's email SHALL be editable only when the user's permissions
contain `credentials`; without it the email SHALL be shown read-only, saying that changing it needs
`credentials`. Deleting a password SHALL be offered only for a user who has one and who is not the
caller, and it SHALL be named "Disable password". A user's credentials SHALL be shown as one row each: the password,
the authenticator app, and each passkey by its name and enrolment date; a credential the user lacks SHALL be shown as
"unset" in italics. A Remove action SHALL be offered on each registered authenticator app and each passkey, only with
`credentials` on the user. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing an authenticator app or a passkey, disabling a password, removing an avatar or a theme image, and rotating a secret SHALL require a confirmation.
Deleting an object SHALL be confirmed inline in the object's actions menu, which SHALL state the
consequence of deleting an object of its kind; the menu's other actions SHALL be confirmed in a dialog.
Such a dialog, and the inline delete confirmation, SHALL take the keyboard focus when it opens, on its first
field or else its confirming action; Escape, Cancel or the confirmed action SHALL close it and return the
focus to the control that opened it, or to the actions menu's button when that control is gone.

#### Scenario: Read-only delegation
- **WHEN** carol holds `credentials` and `read` on alice
- **THEN** alice's Attributes section offers sending a sign-in, removing her authenticator app or a passkey and disabling her password, and offers neither editing, deleting nor moving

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

#### Scenario: Own password not offered
- **WHEN** an administrator holding `credentials` on herself opens her own user
- **THEN** her Sign-in section shows that a password is set and offers no deletion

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

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol and Sign-in requirement in that order, keep the client id and confidentiality read-only after
creation, show the launch URL as a link opening in a new browsing context, and change the client's
principals as their own operation, offering users, groups and folders. The principals SHALL be listed under
"Who may sign in" as entity chips in a paged list, newest first, filterable by kind and by text, the list
ending with a row adding a principal that offers no principal already listed; a principal the caller
cannot read SHALL be shown by its kind alone, as not readable, and SHALL be removable like any other. A client without principals SHALL be shown as
admitting nobody. Protocol SHALL hold five rows, the grant types,
the groups claim, the account choice, the consent and PKCE, each with its label beside its controls and the
labels in one column. The account choice SHALL be one toggle, "Ask every time", the consent one
toggle, "Implicit consent", and PKCE one toggle, "Require PKCE", with a hint saying what switching it off
loses, each in the same place whether viewed or edited; for a public client "Require PKCE" SHALL be shown
on and disabled, its reason both shown on pointing and part of its accessible name. The create page SHALL hold
no Protocol rows, so a client just created SHALL show the first two toggles off and "Require PKCE" on. The grant types
SHALL be shown as one row of toggles, one per grant type, in the same places whether viewed or edited; a grant type the client
cannot be given SHALL be shown, in both modes, as a disabled toggle whose reason is both shown on pointing
and part of its accessible name.
Sign-in requirement SHALL open with a toggle "Use the server's", on while the client stores none of its
settings; while it is on, the settings below it SHALL show the server's setting, faded and not operable,
switching it on SHALL clear the client's settings, and switching it off SHALL start them from the server's
setting, except a setting the server enforces or does not offer, which stays as stored. Below it SHALL be
toggles for requiring a second factor, the second-factor methods
(Authenticator app, Passkey), passkeys only with a PIN or biometric,
refusing a passkey alone and refusing the mail code, each in a row with its label beside its controls and
the labels in the same column as Protocol's, in the same places whether viewed or edited. A
toggle whose effect the server already enforces, by the client's `server_requirement`, SHALL be shown
on and disabled with that reason, and a method or refusal the server does not offer SHALL be shown off
and disabled with that reason, each reason both shown on pointing and part of its accessible name. A
stored method the server no longer allows SHALL be shown with a warning that it no longer counts.
The grant types SHALL be `authorization_code`, `refresh_token`, `client_credentials` and the device grant,
named "Device flow". Whether the client sends the groups claim SHALL be a
toggle sharing one field with the groups format, the format disabled while the toggle is off. A client secret returned on creation or rotation SHALL be
shown once with a warning that it cannot be shown again, and SHALL be kept only in the view that shows it:
never in the URL, in browser storage, in navigation history state or in logs. A secret returned on creation
SHALL be shown on the create page until the administrator continues to the client's page.
The editor SHALL show the client's logo in a card named "App icon", or the generic application icon and
"No icon", with one line naming where the icon appears, and SHALL offer a caller holding `write` on the
client to change it as its own operation: beside the icon an upload box taking a PNG, JPEG or WebP image
chosen or dropped on it, and below a grid of "None" and the logos of the application logo catalogue by title,
filtered by a search over their titles and names. Picking a catalogue logo SHALL upload it as an image. A
choice, upload or drop SHALL apply at once and close the choice.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types, in one field the groups claim toggle and format, the "Ask every time" toggle, the "Implicit consent" toggle and the "Require PKCE" toggle, each row labelled beside its controls; Sign-in requirement "Use the server's" and its five settings, each row labelled beside its controls

#### Scenario: Grant types in one row
- **WHEN** an administrator holding `write` on the confidential client `wiki` chooses to edit it
- **THEN** `authorization_code`, `refresh_token`, `client_credentials` and Device flow stand side by side in one row beside the label "Grant types", each in the place it had while viewed, all four now operable

#### Scenario: Device flow switched on
- **WHEN** an administrator edits the public client `kubectl`, allowed `authorization_code` and `refresh_token`, switches `authorization_code` off and Device flow on, and saves
- **THEN** the update sends `grant_types` holding exactly `refresh_token` and `urn:ietf:params:oauth:grant-type:device_code`, and `kubectl` is saved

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

#### Scenario: Requirement edited
- **WHEN** an administrator edits GitLab, switches on "Require a second factor" and the Passkey method, and saves
- **THEN** the update sends `{"require_second_factor": true, "second_factor_methods": ["passkey"]}`

#### Scenario: Already required by the server
- **WHEN** the server requires a second factor and an administrator edits Harbor
- **THEN** "Require a second factor" is shown on and disabled, named as required by the server

#### Scenario: Method the server does not offer
- **WHEN** the server's `second_factor_methods` is `[totp]` and an administrator edits Harbor
- **THEN** the Passkey method is shown off and disabled, named as not offered by the server, and refusing the mail code is disabled while the server offers no mail fallback

#### Scenario: Logo searched and picked
- **WHEN** an administrator holding `write` on `ha` opens its logo choice, types `home` and picks Home Assistant
- **THEN** `ha` has an uploaded logo drawn from the catalogue's `homeassistant` without the rest of the form being saved

#### Scenario: Logo dropped
- **WHEN** an administrator holding `write` on `wiki` opens its logo choice and drops a PNG on the upload box
- **THEN** the image is uploaded as `wiki`'s logo, as if chosen through the upload button, and the choice closes

#### Scenario: Logo read-only
- **WHEN** carol, holding `read` but not `write` on `wiki`, opens `wiki`
- **THEN** she sees its logo and is offered no way to change it

#### Scenario: Principals filtered
- **WHEN** an administrator on page 2 of the principals of `intranet` chooses the kind group and types `eng`
- **THEN** the first page of the readable groups among its principals whose names contain `eng` is shown

#### Scenario: Unreadable principal shown and removed
- **WHEN** carol, holding `write` on `wiki` and `read` on `staff/engineering` but not on `wiki-editors`, opens `wiki`, which lists both, and removes the principal she cannot read
- **THEN** "Who may sign in" showed `staff/engineering` and a group she cannot read, without its name, and afterwards lists only `staff/engineering`

#### Scenario: Ask every time edited
- **WHEN** an administrator holding `write` on Harbor edits it, switches on "Ask every time" and saves
- **THEN** the update sends `{"ask_every_time": true}`, and the toggle is shown on in the same place when Harbor is viewed

#### Scenario: Implicit consent edited
- **WHEN** an administrator holding `write` on `gitlab` edits it, switches off "Implicit consent" and saves
- **THEN** the update sends `{"implicit_consent": false}`, and the toggle is shown off in the same place when `gitlab` is viewed

#### Scenario: PKCE switched off
- **WHEN** an administrator holding `write` on the confidential client `legacy` edits it, switches off "Require PKCE" and saves
- **THEN** the update sends `{"require_pkce": false}`, and the toggle is shown off in the same place when `legacy` is viewed

#### Scenario: PKCE for a public client
- **WHEN** an administrator edits the public client `spa`
- **THEN** "Require PKCE" is shown on and disabled, named as always required for a public client

#### Scenario: Client using the server's requirement
- **WHEN** the client `wiki`, storing no sign-in requirement of its own, is opened on a server offering the authenticator app and passkeys
- **THEN** "Use the server's" is on, and the five settings below it show the server's setting faded, Authenticator app and Passkey on

#### Scenario: Own requirement started from the server's
- **WHEN** an administrator editing `wiki` switches "Use the server's" off, switches Authenticator app off and saves
- **THEN** the update sends `second_factor_methods` holding exactly `passkey`, and "Use the server's" is not sent

#### Scenario: Back to the server's requirement
- **WHEN** an administrator editing a client that requires a second factor and refuses the code by mail switches "Use the server's" on and saves
- **THEN** the update sends `require_second_factor` and `refuse_mail_fallback` false and `second_factor_methods` empty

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
float and close in the same way; a picker that opens with its tree shown SHALL show it in place. A folder
of the tree whose sub-folders cannot be loaded SHALL close again, the error shown in the tree. Objects
picked for one operation SHALL be shown above the picker's field. A search or filter field the API answers
SHALL take at most 100 characters, the API's limit for `q`.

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

#### Scenario: Folder that cannot be opened
- **WHEN** an administrator opens `staff` in the folder tree and loading its sub-folders fails
- **THEN** `staff` is shown closed again and the tree shows the error

#### Scenario: Search text at the limit
- **WHEN** an administrator types a 101st character into the top-bar search
- **THEN** the field keeps the first 100 characters

### Requirement: Audit log in the app
The app SHALL show an object's audit events in its Audit section, offered as the Directory browser
requirement says, and the whole directory's under
`/admin/audit`, newest first, in pages by the admin API's cursor, each as one row of a detail control,
time, actor, action and target, in that order, the target omitted in an object's section. The whole log's toolbar SHALL
hold, in this order, an actor field, an action field, the time range, a clear slot and the pager at its end. The actor
field SHALL be a combobox that searches people, groups and clients as its text is typed and sets the actor filter when
one is picked; an emptied field ends that filter. The action field SHALL be a combobox over the actions the admin API
lists, each shown in words, that filters the list as its text is typed and sets the action filter when one is picked.
The clear slot SHALL show only while a filter is set and SHALL reset every filter. The filters SHALL be the URL's
parameters `actor`, `action`, `period`, `from` and `to`, so that the page reached by such an address shows the
filtered trail, and any change of a filter SHALL return to the first page. These views SHALL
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
Overview. An action SHALL be named in words and marked as adding, removing or changing. A sign-in's
factor kinds and methods, and the kind of its passkey answer, SHALL be shown in words, older events'
methods included.

#### Scenario: Actor picked
- **WHEN** an administrator types "ali" into the whole log's actor field and picks alice
- **THEN** the URL carries `actor` with alice's id, the trail lists only her actor's events, and the clear slot is shown

#### Scenario: Action filtered by typing
- **WHEN** an administrator types "theme" into the action field
- **THEN** the field lists the actions whose words contain it, such as "Theme changed", and picking one sets `action`

#### Scenario: Clear slot resets the filters
- **WHEN** an administrator with an actor, an action and the period "Last week" set chooses the clear slot
- **THEN** the URL holds none of these parameters, the fields are empty and the trail is listed again from its first page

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

#### Scenario: Sign-in in words
- **WHEN** the detail of a `signin.success` event with `{"amr": "pwd otp mfa", "factors": "password totp"}` is opened
- **THEN** both lines read "Password + Authenticator code"

#### Scenario: Older passkey sign-in
- **WHEN** the detail of an older `signin.success` event with `{"amr": "hwk mfa", "passkeys": "key-uv"}` is opened
- **THEN** its methods read "Passkey with PIN"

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
- **WHEN** the Clients list shows `jellyfin`, which has an uploaded logo, and `wiki`, which has none
- **THEN** `jellyfin`'s chip shows the Jellyfin logo and `wiki`'s the generic application icon

### Requirement: Object lists
The Users, Groups, Clients and Folders sections SHALL list the readable objects of their kind as entity
chips, in pages by the admin API's cursor, with the number of matching objects and a search field querying
while the administrator types; the Users section SHALL hide inactive users unless asked to include them, and SHALL offer a filter
listing only the users awaiting approval. Each listed user SHALL show whether it has TOTP and how many passkeys, and an "Unverified" mark when its email is
not verified; the Users section SHALL show each user's last sign-in day in a column of its own, "never" for none.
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

#### Scenario: Last sign-in in the list
- **WHEN** an administrator opens Users while alice last signed in on 2026-12-11 and nina never did
- **THEN** alice's row reads 2026-12-11 under "Last sign-in" and nina's reads never

### Requirement: Overview
The Overview, the app's landing page, SHALL show each of the caller's roots as an entity chip with the
permissions the caller holds on it and what they allow and do not allow, the numbers of users, groups,
clients and folders as their sections list them by default (active users only; no folder above the caller's
roots), each linking to its section, and, for a caller offered the whole directory's audit log, its latest
events and the sign-in statistics card, and, while approvals wait for the caller, the number waiting with a
link to Pending approvals. A caller who holds no more than `read` on any root SHALL be told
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

#### Scenario: Approvals waiting
- **WHEN** uma, for whom one sign-up and two group requests wait, opens the Overview
- **THEN** it says that 3 approvals are pending and links to Pending approvals

### Requirement: Members and memberships
The Attributes section of a group SHALL list its members, and that of a user the groups the user is a
member of, each in pages by the admin API's cursor, newest first, searchable, filterable to entries with an
expiry, and showing each entry's expiry with its note below it, apart from the member; a member or group
the caller cannot read SHALL be shown by its kind alone, as not readable, offering only its removal where
the caller may remove it; on a readable member itself the app SHALL show its TOTP, number of passkeys and, when its email is not verified, an "Unverified" mark. The list SHALL end with a row adding entries. Adding a member SHALL
offer users only. Adding a user to groups SHALL be offered, with one optional expiry date and note for all
of them, when the caller holds `members` on a group, offering only such groups the user is not already a
member of at the time of asking, and a member picker SHALL offer only users not already members, however
many the list holds. Several members or groups SHALL be addable at once, each refusal reported. Adding, renewing and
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

#### Scenario: A group just left is offered again
- **WHEN** ivan, holding `members` on `engineering` and `eng-admins`, removes frank from `eng-admins` in frank's memberships and then opens the row adding frank to groups, frank still being a member of `engineering`
- **THEN** `eng-admins` is offered and `engineering` is not

#### Scenario: Members on any page not offered
- **WHEN** an administrator opens the row adding members to `all-staff`, whose 250 members are the first 250 of 260 users by name
- **THEN** the picker offers the 10 users who are not members and none of the 250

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

#### Scenario: Unreadable member
- **WHEN** bob, holding `members` on `wiki-editors` but not `read` on uma, opens `wiki-editors`
- **THEN** uma's entry shows a user he cannot read, without her name, with its expiry and note, and a Remove action and no Renew action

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
lead to that folder's Access section instead of offering revocation. In the Incoming view the entries inherited from folders above SHALL be listed first, under their own
heading, and the entries granted on the object itself after them, under the heading "Granted here". The last row
of the list SHALL be the grant row, aligned to the same columns, and the section head SHALL carry no Add control.
The grant row shows the object from the start as the target in the Incoming view and as the principal in the
Outgoing view, takes the other side, and grants one or more permissions at once, recursively only on a folder,
stating for each what it allows and implies and reporting each refusal. The Add and Cancel buttons SHALL appear
once a principal or a permission is chosen, and Add SHALL be enabled only for a valid entry, a principal that is a
user, group or folder and at least one permission the caller holds on the target together with `acl`; the row
SHALL otherwise say what is missing. A full grant SHALL reload the list and clear the row. The Incoming view SHALL show, on request, the permissions a chosen user holds on the object
with the entries granting them, in the same row layout, and, when `read` is held without an entry giving it,
that it comes from being a member of the group or else from objects below. Showing an entry or its revocation SHALL not move the other rows. The
section SHALL fit a 390 px wide viewport without horizontal scrolling.

#### Scenario: Direct entry in the Outgoing view
- **WHEN** an administrator opens erin's Outgoing view, while erin holds `admin` recursively on `staff/sales` through an entry naming her and `read` through the group `sales`
- **THEN** the `admin` row shows erin's chip marked "this user" and the `read` row shows the group `sales`

#### Scenario: Grant row before the pick
- **WHEN** an administrator opens the Outgoing view of erin
- **THEN** the grant row shows erin in the principal column and a search for the target in the target column, and permissions can be chosen only once a target is picked

#### Scenario: Grant needs a permission
- **WHEN** an administrator in the Incoming view of `staff/sales` picks the group `sales` and ticks nothing
- **THEN** Add is disabled and the row says a permission is missing

#### Scenario: Read from below explained
- **WHEN** an administrator checks bob on `staff` while bob's principals hold entries only on `staff/engineering`
- **THEN** bob is shown holding `read`, through no entry, because he holds access to objects inside `staff`

#### Scenario: Read as a member explained
- **WHEN** an administrator checks alice on the group `eng-admins` while alice, holding no entry, is its member
- **THEN** alice is shown holding `read`, through no entry, because she is a member of `eng-admins`

#### Scenario: Inherited first
- **WHEN** the Incoming view of alice lists an inherited entry and an entry granted on alice
- **THEN** the inherited entry is listed under "Inherited from folders above" first, and the entry granted on alice under "Granted here" after it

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
- **WHEN** bob sends frank a sign-in, sees the notice, and then saves a change to frank's display name
- **THEN** only the notice of the save is shown

### Requirement: Paged lists
Every list that grows with the directory SHALL be shown one page at a time. Deviation: the Access
section's entries, which the admin API returns whole, are shown whole. A paged list SHALL
request from the admin API only the page it shows. A paged list SHALL be navigated with one pager at the end of its toolbar, after the list's
filters: the page size, previous, the previous page's number, the current page's number, the next page's
number, and next, in this order. The page sizes SHALL be 10, 25, 50 and 100, 25 by default, and SHALL be
offered as numbers alone. A control without a page to go to SHALL be disabled, and an absent page number
SHALL keep its place empty, so that no control moves while paging. Changing the page size, the search text
or a filter SHALL return to the first page. The rows shown SHALL stay until the answer to the request arrives, then SHALL be replaced by it, and the list's card SHALL be marked busy while the request is in progress. A failed load (a new filter, a new page size) SHALL show its error and no rows. Every control of the pager SHALL carry an accessible name.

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

#### Scenario: Filter changed while rows are shown
- **WHEN** an administrator types a search text into Users showing 25 users
- **THEN** the 25 rows stay visible until the answer arrives, and are then replaced by its rows

#### Scenario: Large folder
- **WHEN** an administrator opens a folder holding 60 users
- **THEN** the app requests one page of 25 of its children and shows them as 1–25 of 60

#### Scenario: Many principals
- **WHEN** an administrator opens a client that lists 60 principals
- **THEN** the app requests one page of 25 of them and shows them as 1–25 of 60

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
name and in the user's Sign-in section, each also showing whether the user has TOTP and how many
passkeys. The Sign-in section SHALL show one row each for the last sign-in (date and time, or never), the email (whether it is verified and, while
the code window is open, until when), the password (set or none), the second factors with the last use of the TOTP and the latest use of the
passkeys where there is one, and, for a user
without a password, sending a sign-in, each row carrying its action. A user whose email is not verified SHALL carry an "Unverified" mark beside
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
- **THEN** nina's name carries a 2FA mark and her Sign-in section states that a second factor is enrolled

#### Scenario: Factors told apart
- **WHEN** an administrator opens walter, who has an authenticator app and two passkeys
- **THEN** his name carries the marks 2FA, TOTP and Passkey ×2, and his Sign-in section names an authenticator app and 2 passkeys

#### Scenario: Last uses shown
- **WHEN** an administrator opens walter, who last signed in at 2026-12-11 08:15:00, last used his authenticator app on 2026-12-10 and has two passkeys never used
- **THEN** his Sign-in section shows the last sign-in 2026-12-11 08:15:00, and the second factors as an authenticator app used 2026-12-10 and 2 passkeys, without a use for the passkeys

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
Overview. The page SHALL open with the page head of every page and SHALL show its settings as tabs, each
under `/admin/settings/{tab}` with its own editing: Sign-in, editing the sign-in setting, then Theming,
editing the default theme. `/admin/settings`, and a tab the page does not offer, SHALL open Sign-in.

#### Scenario: Root-folder writer
- **WHEN** tess, holding only `write` on the root folder, opens the admin app and chooses Settings
- **THEN** the sidebar lists Settings under "Administration" and no Audit log, and `/admin/settings/sign-in` shows the tabs Sign-in and Theming with the sign-in setting

#### Scenario: Theming tab
- **WHEN** tess chooses the Theming tab on the Settings page
- **THEN** `/admin/settings/theming` shows the default theme and no sign-in setting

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
wordmark, accent, top bar style, logo and background, each as one row of a label and its field, the same controls in the same
places whether viewed or edited, read-only outside editing, so that switching modes moves nothing. Every change,
images included, SHALL be made through an edit that is saved or cancelled as a whole: a save SHALL send only what
differs from the theme as loaded, and a cancel SHALL discard everything not yet stored, images included. The accent
SHALL be edited both as its hexadecimal text and through a colour picker offering preset colours and the
browser's full colour choice, a click on a preset choosing it and closing the picker. The top bar style SHALL be chosen among `follow`, `dark` and `accent`, in that order, as a choice of levels. The background SHALL be
chosen among the background presets, each shown as a small picture of itself in the theme's accent, and an
uploaded image, choosing one dropping the other. On the default,
an empty wordmark or accent SHALL show the built-in value as its placeholder, an empty top bar style or background the built-in
choice, sent as an empty string when chosen, and an empty accent's swatch SHALL show that colour marked as not the
theme's own. On a client, a field that inherits, a locked one included,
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
header row, saved with the section. On a client, a field the default does not let
clients override SHALL be shown disabled in the inherited look with a lock right of it, SHALL show a kept own value as having
no effect and, while editing, SHALL offer to clear that value unless it is configured. Uploading and
removing a logo or background SHALL be offered only while editing, an image being picked through the upload
or dropped on its box, shown at once and stored only on save, and refused at once when its type or size is one the image rules refuse; each image SHALL be shown as a thumbnail in a box as wide as the text fields, the
upload and removal inside it. A configured field SHALL show its value with a lock, marked as set by
configuration whichever variable or file set it, SHALL offer no change, and SHALL never be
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
- **WHEN** the default theme sets no wordmark and the Settings page is opened
- **THEN** the wordmark field is empty with the built-in wordmark as its placeholder

#### Scenario: Default value shown
- **WHEN** the default wordmark is `ACME`, crm's theme sets none, and crm's Theming section is opened
- **THEN** crm's wordmark field shows `ACME` in the inherited look, described as following the default, and no toggle is shown

#### Scenario: Own value typed
- **WHEN** crm's theme sets no accent and an administrator holding `write` on crm edits its Theming section, types `#c2410c` into the accent and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with `{"accent": "#c2410c"}`

#### Scenario: Back to the default
- **WHEN** an administrator editing crm's Theming section uses the control right of crm's own wordmark `Sales CRM` and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with `{"wordmark": ""}`, and the wordmark field shows the default's wordmark in the inherited look

#### Scenario: Inherited accent
- **WHEN** crm's theme sets no accent and the default accent is `#0b5cad`
- **THEN** crm's accent field shows `#0b5cad` in the inherited look, and its swatch shows `#0b5cad` dimmed

#### Scenario: Inherited value edited
- **WHEN** the default wordmark is `ACME`, crm's theme sets none, and an administrator editing crm's Theming section types ` CRM` at the end of the wordmark and saves
- **THEN** the wordmark turns to the own look with the reset control as the first character is typed, and `PATCH /api/clients/{crm}/theme` is sent with `{"wordmark": "ACME CRM"}`

#### Scenario: Own value emptied
- **WHEN** an administrator editing crm's Theming section clears the text of crm's own wordmark and leaves the field
- **THEN** the wordmark shows the default's wordmark in the inherited look, and a save sends `{"wordmark": ""}`

#### Scenario: Inherited value only focused
- **WHEN** an administrator editing crm's Theming section tabs through its inherited wordmark and accent, picks a PNG as crm's logo and saves
- **THEN** the wordmark and the accent keep the inherited look, and only the logo upload is sent

#### Scenario: Nothing moves on Edit
- **WHEN** an administrator opens crm's Theming section and then edits it
- **THEN** every field, thumbnail and lock stands where it stood before

#### Scenario: Override column
- **WHEN** the Settings page's Theming tab is opened
- **THEN** a header row reads "Clients may override" over one column of five toggles, one per field, the logo's and the background's in line with the texts'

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
- **WHEN** crm keeps its own wordmark while the default does not let clients override the wordmark, and an administrator editing crm's Theming section changes the accent to `#c2410c` and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with the accent alone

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
- **WHEN** an administrator editing the default's Theming section picks a PNG declaring 30000×30000 pixels as the background, changes the accent and saves
- **THEN** the refusal is shown at the background, the previous background stays stored, and the changed accent is still being edited and not sent

#### Scenario: Partial save cancelled
- **WHEN** an administrator editing crm's Theming section picks a logo, picks a background the server refuses, saves, and then cancels
- **THEN** crm's new logo stays stored and shown, and the refused background is discarded

#### Scenario: No change while saving
- **WHEN** an administrator editing the default's Theming section saves and the answer has not yet arrived
- **THEN** every text field is read-only, and neither the swatch, a "Clients may override" toggle nor Upload can be used

#### Scenario: Another client
- **WHEN** an administrator editing crm's accent follows a link to `wiki`'s Theming section
- **THEN** wiki's theme is shown, not being edited, and nothing typed or picked for crm is shown or sent

#### Scenario: Read-only theme
- **WHEN** carol, holding `read` but not `write` on `crm`, opens its Theming section
- **THEN** its own and inherited values, each in its look, and its locks are shown, and neither editing, uploading nor removing is offered

#### Scenario: Delegated administrator
- **WHEN** carol, holding `write` on crm and nothing on the root folder, opens crm's Theming section
- **THEN** the section is shown with the default's values in the inherited look

#### Scenario: Configured accent
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0b5cad"`, quotes included, and an administrator holding `write` on the root folder edits the default's Theming section, changes the wordmark and saves
- **THEN** the accent shows `#0b5cad` with a lock, marked as set by configuration, offers no change, and `PATCH /api/theme` is sent with the wordmark alone

#### Scenario: Lock kept after a save
- **WHEN** the save of the case above is answered
- **THEN** the accent still shows `#0b5cad` with the lock, marked as set by configuration

#### Scenario: Configured logo
- **WHEN** the default's logo is configured and the default's Theming section is edited by an administrator holding `write` on the root folder
- **THEN** the logo's thumbnail is shown, marked as set by configuration, and neither upload nor removal is offered

#### Scenario: Configured overrides
- **WHEN** the settings file sets `default.theme_overridable: [wordmark]` and the default's Theming section is edited
- **THEN** the "Clients may override" header carries the lock marked as set by configuration, and no toggle of its column can be changed

#### Scenario: Preset chosen over an image
- **WHEN** crm has a background image and an administrator editing crm's Theming section chooses the preset Dots and saves
- **THEN** the image is no longer shown as chosen, and `PATCH /api/clients/{crm}/theme` is sent with `{"background_preset": "dots"}`

#### Scenario: Image chosen over a preset
- **WHEN** crm's background preset is `grid` and an administrator editing crm's Theming section picks a PNG as the background and saves
- **THEN** `PUT /api/clients/{crm}/theme/background` is sent and the preset is no longer shown as chosen

#### Scenario: Image dropped while editing
- **WHEN** an administrator edits crm's Theming section and drops a PNG on the logo's box
- **THEN** the PNG is shown as crm's logo at once and stored only when the edit is saved

#### Scenario: No drop outside editing
- **WHEN** an administrator drops a PNG on the logo's box of crm's Theming section while not editing
- **THEN** nothing is staged or stored

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the opaque top bar, drawn in the style the theme sets (the top bar style of the theming capability), with the logo drawn on
it without a plate, or else the built-in logo, drawn in the shade of the accent that the light-scheme sign-in page draws it in, and
beside the logo the wordmark when a theme sets one, else the name `PicoIDP` as text; a button filled
with the accent, with the text colour the accent contrast rule gives;
the background image or preset; the page title the wordmark gives; and, in a client's preview only, the client
band at the top of the card with the client's stored logo, or the generic application icon, and display name. A
client's preview SHALL merge its theme over the default theme and the built-in look field by field, taking a
field the default does not let clients override from the default. While the theme is edited, the preview SHALL
show the edited values, picked images included. The preview SHALL be a row of the section's fields, labelled
"Preview" as the fields are, the preview as wide as the fields, its page keeping its proportions as it scales. A
switch below the preview SHALL show it in the light or the dark colour scheme, starting in the admin app's own.

#### Scenario: Preview in the dark scheme
- **WHEN** an administrator chooses Dark below the default theme's preview with the background `aurora`
- **THEN** the preview shows the dark page, card and texts, and Aurora at the strength the dark sign-in page draws it

#### Scenario: Merged preview
- **WHEN** the default theme has the wordmark `ACME` and a logo, and crm's theme has the accent `#c2410c` and its own logo
- **THEN** crm's preview shows a top bar in the style crm's theme sets, `follow` (white in the light scheme) where none is set, with crm's logo and `ACME` beside it, a button filled with `#c2410c`, and the title `Sign in · ACME`

#### Scenario: Locked field previewed
- **WHEN** the case above holds except that the default does not let clients override the logo
- **THEN** crm's preview shows the default's logo

#### Scenario: Wordmark previewed
- **WHEN** the default theme has only the wordmark `ACME` and the Settings page is opened
- **THEN** the preview's top bar shows the built-in logo and `ACME` beside it

#### Scenario: Nothing stored
- **WHEN** no theme is stored and the Settings page is opened
- **THEN** the preview's top bar is white and shows the built-in logo in `#0b5cad` with the text `PicoIDP` beside it, the preview shows the `aurora` background, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

#### Scenario: Edited values previewed
- **WHEN** an administrator editing crm's theme types the wordmark `CRM` without saving
- **THEN** the preview shows the title `Sign in · CRM`

#### Scenario: Picked image previewed
- **WHEN** an administrator editing crm's theme picks a background without saving
- **THEN** the preview shows that background

#### Scenario: Preview aligned
- **WHEN** the Settings page's Theming tab is opened
- **THEN** "Preview" stands in the label column, and the preview's left and right edges line up with the wordmark field's, the "Clients may override" column beside it empty

#### Scenario: No embedded page
- **WHEN** a Theming section is shown
- **THEN** the preview contains no frame and loads nothing but the theme's images, images picked in the edit, the files of the idp's font stylesheet and, in a client's preview, the client's logo

#### Scenario: Light accent previewed
- **WHEN** neither the default theme nor crm's has a logo and an administrator editing crm's theme types the accent `#f59e0b`
- **THEN** the preview's button is filled with `#f59e0b` with black text, and its built-in logo is drawn in the darker shade the sign-in page uses

#### Scenario: Client band previewed
- **WHEN** crm, named `Sales CRM` with an uploaded logo, has its Theming section opened, and the Settings page's Theming tab is opened
- **THEN** crm's preview begins its card with a band showing that logo and `Sales CRM`, and the default theme's preview shows no band

#### Scenario: Preset previewed
- **WHEN** an administrator editing crm's theme chooses the preset Grid without saving
- **THEN** the preview shows the grid behind the card

### Requirement: Sign-in policy editing
The Sign-in tab of the Settings page SHALL show the sign-in setting in three sections, "Sign-in", "Admin
app" and "Sign-up", each edited through an edit that is saved or cancelled as a whole, one section at a time, a
save sending only that section's fields that differ from the setting as loaded. The same controls SHALL
be shown in the same places outside and during editing, disabled outside editing. Sign-in SHALL hold
two rows of toggles: "First factor", with Password always on and not editable and "Passkey alone"
(`passkey_first_factor`); and "Second factor", with Required (`second_factor_required`), Authenticator
app and Passkey (`second_factor_methods`), "Passkeys only with PIN or biometric"
(`second_factor_user_verification`) and "Email a code to users without one" (`mail_fallback`).
Each control SHALL show the value that applies, the built-in one where nothing is stored. Below the
rows, a table SHALL say, for each way of signing in (password; password and authenticator or recovery
code; password and passkey; password and code by mail, for a user holding no factor that counts; passkey
alone), whether it gets in where an application adds nothing, following the values being edited.
Admin app SHALL show "Second factor" as required, on and never editable, or, where configuration set
`admin_require_second_factor` false, off with a lock pill marked as set by configuration, and toggles for its methods
(`admin_second_factor_methods`, none on meaning the server's), passkeys only with a PIN or biometric
(`admin_require_user_verification`), refusing a passkey alone (`admin_refuse_passkey_alone`) and
refusing the mail code (`admin_refuse_mail_fallback`), each shown disabled with the reason where the
server does not offer or already enforces it.
While Sign-in is edited, the section SHALL say how many enabled users would need to add another factor
under the edited switches compared with those loaded, from `enrolment`, when any would, and a line SHALL
say that only a setting the caller's own sign-in meets can be saved, naming
`IDP_SETTING_SECOND_FACTOR_METHODS` and `IDP_SETTING_ADMIN_SECOND_FACTOR_METHODS` as the way back; the
same line SHALL stand in Admin app while it is edited. The sign-up booleans SHALL be toggles. A configured field
SHALL show its value with a lock pill, marked as set by configuration whichever variable or file set it,
in a disabled control, and SHALL never be sent; a section whose fields are all
configured SHALL offer no edit. The sign-up folder SHALL be shown as the folder, as none, or as
deleted, SHALL be picked among the folders on which the caller holds `create`, and SHALL be clearable.
The Sign-up section SHALL warn when sign-up is effectively on without an existing sign-up folder, and
SHALL name, while sign-up is effectively on, the clients that admit users of the effective sign-up
folder. A refusal SHALL be shown at the field it names; both sections SHALL be read-only for a caller
without `write` on the root folder.

#### Scenario: Built-in values shown
- **WHEN** nothing is stored or configured and the Settings page is opened
- **THEN** Required, Authenticator app and Passkey are on, the mail code and Passkey alone are off, and the table says that a password alone does not get in but adds a second factor, and that a password with an authenticator code or a passkey gets in

#### Scenario: Table follows the edit
- **WHEN** an administrator edits Sign-in and switches off Required
- **THEN** the table says that a password alone gets in, before anything is saved

#### Scenario: Users who would need another factor
- **WHEN** `enrolment` gives `totp_only` 12, and an administrator edits Sign-in and switches off Authenticator app
- **THEN** the section says "12 users would need to add another factor."

#### Scenario: Only the changed field
- **WHEN** an administrator edits Sign-in, switches on "Email a code to users without one" and saves
- **THEN** `PATCH /api/policy` is sent with `{"mail_fallback": true}`

#### Scenario: Same controls in both modes
- **WHEN** the Settings page is opened and an administrator then edits Sign-in
- **THEN** the same toggles are shown in the same places before and after, disabled before

#### Scenario: Setting the caller would not meet
- **WHEN** an administrator whose session's factors are `password totp` switches off Authenticator app and saves
- **THEN** the refusal is shown at the second factors, and Sign-in stays being edited

#### Scenario: Admin app made stricter
- **WHEN** an administrator edits Admin app, switches on only Passkey among its methods and saves
- **THEN** `PATCH /api/policy` is sent with `{"admin_second_factor_methods": ["passkey"]}`, and Required stays on and not editable

#### Scenario: Read-only setting
- **WHEN** walter, holding `read` but not `write` on the root folder, sees the sign-in setting
- **THEN** its values are shown in disabled controls and no editing is offered

#### Scenario: Sign-up folder picked
- **WHEN** an administrator edits Sign-up, picks the folder `signups` and saves
- **THEN** `PATCH /api/policy` is sent with `{"signup_folder_id": "<signups>"}`

#### Scenario: Clients named
- **WHEN** sign-up is on, its folder is `/people/signups`, and wiki's principals list `/people`
- **THEN** the Sign-up section says that users who sign up can sign in to wiki

#### Scenario: Sign-up without folder
- **WHEN** sign-up is on and its sign-up folder was deleted
- **THEN** the folder is shown as deleted and the Sign-up section warns that nobody can sign up

#### Scenario: Configured second factors
- **WHEN** `IDP_SETTING_SECOND_FACTOR_METHODS=[passkey]` is set and an administrator holding `write` on the root folder opens the Sign-in tab
- **THEN** only Passkey is on among the second-factor methods, disabled, with a lock pill marked as set by configuration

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
on. A changed accent SHALL apply at the app's next load. The top bar, and the drawer head on a narrow
window, SHALL show the default theme's brand as the profile app's top bar does.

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
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0f766e"`, quotes included, and the admin app is opened
- **THEN** its primary buttons are filled with `#0f766e` in the light scheme

#### Scenario: Theme logo in the admin top bar
- **WHEN** the default theme has the wordmark `ACME` and a logo, and an administrator opens the admin app
- **THEN** the top bar shows that logo with the text alternative `ACME`, the text `ACME` beside it, and "Administration"

#### Scenario: Built-in logo without a brand
- **WHEN** the default theme sets neither a wordmark nor a logo
- **THEN** the admin app's top bar shows the built-in logo with the text `PicoIDP` beside it, and "Administration" beside that text on its baseline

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
Every view of the admin app SHALL end, in the content column, with a footer holding in this order
"PicoIDP" followed by the server's version, a link "Documentation" to `/docs/`, a link "GitHub" with the GitHub
mark to the project's public repository opening in a new browsing context without opener or referrer, and a
link "Attributions" to `/attributions` on the app's own host. On the admin host the link to `/docs/` is answered
with a redirect to the base host (platform: Embedded documentation).
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and an administrator opens any view of the admin app on a server whose version is `v0.2.1`
- **THEN** the view ends with "PicoIDP v0.2.1", "Documentation" linking `/docs/`, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions` on the admin host

#### Scenario: Long view
- **WHEN** an administrator opens a view longer than the window, such as the audit log
- **THEN** the footer follows the end of the content and is seen only after scrolling down

### Requirement: Pending approvals
The app SHALL offer a page Pending approvals, and its sidebar entry Approvals with the number waiting when it
is not zero, exactly when the admin API reports the caller as an approver. The page SHALL list, each in pages with the range shown and the total, the
users awaiting approval the caller holds `write` on, offering Approve, as the user's Approve… does, and,
where the caller holds `delete` on the user, Reject, deleting the user after an inline confirmation; and the
membership requests the caller may decide, each with its user, kind, group, reason as text and time and, for
an extension, the membership's expiry, offering Approve… and Decline, Decline confirmed inline. Approve… SHALL
open the expiry, and for a `join` a note, in an edit row below the request as Renew does, the expiry empty
for a `join` and prefilled with the suggested expiry for an `extend`. Each decision SHALL be confirmed by a
notice and SHALL update the lists and the numbers waiting; a request decided meanwhile SHALL be reported as
already decided and the list reloaded.

#### Scenario: Entry for an approver
- **WHEN** bob, holding `members` on `oncall` and nothing on any user, opens the admin app while nothing waits
- **THEN** the sidebar lists Approvals directly below Overview, on one line, without a number

#### Scenario: No entry
- **WHEN** walter, holding only `read` on the root folder, opens the admin app
- **THEN** the sidebar does not list Approvals

#### Scenario: Extension prefilled
- **WHEN** bob chooses Approve… on carol's request to extend `oncall`, until 2027-01-31, whose suggested expiry is 2027-03-02
- **THEN** a row opens below the request with the expiry 2027-03-02 focused, and Approve sends that day

#### Scenario: Sign-up approved here
- **WHEN** uma approves nina on Pending approvals
- **THEN** nina is approved, the notice says she was sent an email, and the sign-up is no longer listed

#### Scenario: Reject offered with delete only
- **WHEN** uma holds `write` but not `delete` on nina, who awaits approval
- **THEN** nina's row offers Approve and no Reject

#### Scenario: Reason shown as text
- **WHEN** alice's request carries the reason `<b>urgent</b>`
- **THEN** the page shows `<b>urgent</b>` literally

### Requirement: Application logo catalogue
The admin app SHALL carry a catalogue of application logos, each with a name and a title, each the mark of
one application drawn whole and centred on a white disc, loaded only when the Logo card's choice is
opened. Picking one SHALL draw it as a PNG of 256×256 pixels in the browser and upload it under the client
logo rules. The repository SHALL hold each logo only in its final form: plain shapes with no script, style,
event attribute, external reference or embedded content; no build step SHALL change them. A script SHALL
add a logo once: from a pinned release of Simple Icons, drawn in its brand colour or in black when that
colour has a contrast below 1.5:1 against white, or from a file the application's project publishes, in
its own colours; smaller by a recorded factor where the mark would crowd the disc's edge; simplified as it
is added; and SHALL leave every logo already added unchanged. A mark SHALL be added under any licence its
source declares that the script knows, except a non-commercial one, and under its owner's own terms only
where they permit showing it to identify the application. One manifest SHALL record for every logo
its name, title, origin, exact source file, licence, the URL of its terms when they are the owner's own,
its author unless the licence is a public-domain dedication, the licence text where the licence requires
it, its scale when not drawn at full size, and the date it was added; the script SHALL fail without
writing anything when an entry's licence is non-commercial or unknown or a field its licence requires is
missing. The admin app's build SHALL carry a credits page for the catalogue listing each logo with its
title, licence, source and, where its licence requires, its credit, a note of the change made and its
licence text, and stating that the marks are their owners' trademarks.

#### Scenario: Logo picked from the catalogue
- **WHEN** an administrator holding `write` on `jellyfin` picks Jellyfin in its Logo card
- **THEN** a 256×256 PNG of the Jellyfin logo is put to `/api/clients/{jellyfin}/logo`, and the card names the logo an uploaded image

#### Scenario: Catalogue loaded on demand
- **WHEN** the admin app opens a client without opening its logo choice
- **THEN** the catalogue's logos are not fetched

#### Scenario: Logo added once
- **WHEN** the script adds the Simple Icons mark `forgejo`
- **THEN** `forgejo` is added simplified with its licence `CC-BY-SA-4.0`, its author and the exact source file, and no other logo file changes

#### Scenario: Non-commercial licence refused
- **WHEN** the manifest names the Simple Icons mark `misskey`, licensed `CC-BY-NC-SA-4.0` in the pinned release
- **THEN** the script fails naming that mark, and nothing is written

#### Scenario: Author missing
- **WHEN** a manifest entry under `CC-BY-SA-4.0` has no author
- **THEN** the script fails naming that entry

#### Scenario: Credits
- **WHEN** the admin app's catalogue credits are opened
- **THEN** they list `forgejo` with `CC-BY-SA-4.0`, its author, its source and the change made, and `harbor` as used under its owner's own terms, linking them

### Requirement: Top bar style editing
The Theme editor SHALL offer the top bar style as three choices (`follow`, `dark`, `accent`), after the accent. Each
choice's preview SHALL draw the top bar in that style. Changing the choice SHALL enable Save; Save SHALL store it with
the other fields of the theme.

#### Scenario: Accent previewed
- **WHEN** an administrator opens the Theme editor of the default theme with the accent `#c2410c` and selects the top bar `accent`
- **THEN** the preview's bar is `#c2410c` with white text, and Save becomes enabled

### Requirement: Username changed by admins only
The admin app SHALL show an object's username as an input only to an actor holding `admin` on that object. For an actor
holding `write` but not `admin` it SHALL be text, and a save SHALL NOT send a changed username.

#### Scenario: Writer without admin
- **WHEN** `dora`, holding `write` but not `admin` on `dave`, opens `dave`'s Details to edit
- **THEN** `dave`'s username is text, and the other fields remain inputs

#### Scenario: Admin
- **WHEN** `carol`, holding `admin` on `dave`, opens `dave`'s Details to edit
- **THEN** `dave`'s username is an input

### Requirement: Folder description in the app
The app SHALL show and edit a folder's description as it shows and edits a group's: in the folder's details,
with the same field and the same change rule, and on the folder's create page, after the name, disabled
until a folder is picked. An entity chip of a folder or of a group in lists and search results SHALL show
its description under the name, or, when it has none, the words "no description" in italics.

#### Scenario: Folder without description in a list
- **WHEN** a list shows the folder `staff` with no description
- **THEN** its chip shows "no description" in italics under the name

#### Scenario: Group without description in a list
- **WHEN** a list shows the group `coaches` with no description
- **THEN** its chip shows "no description" in italics under the name, as a folder's chip does

#### Scenario: Folder described in details
- **WHEN** an administrator changes the description of `people/signups` in its details and saves
- **THEN** only the description is sent, and the chip of `signups` shows the new text

### Requirement: Sign-ins of a user
The Credentials tab of a user SHALL show a "Sign-ins" group to an administrator with `credentials` on the user,
and to no other administrator. It SHALL list the user's sign-ins as the API lists them: the application, the
kind (device or browser), when it was allowed, its last use and its end. Each sign-in SHALL have an action
that ends it. Ending a browser application's sign-in SHALL say in its question that the browser stays
signed in. "End all device sign-ins" SHALL be shown when the user has one or more device sign-ins; before it
asks, it SHALL name their number and the count per application. The group SHALL say that there are no
sign-ins when there are none.

#### Scenario: Question names the counts
- **WHEN** the administrator opens the Credentials tab of ana, who holds two device sign-ins of picogit and one of kubectl
- **THEN** "End all device sign-ins…" asks whether to end the device sign-ins of ana, naming picogit with 2 and kubectl with 1, and says that the browser sessions and the other sign-ins stay

#### Scenario: Browser sign-in
- **WHEN** the administrator chooses to end ana's sign-in of wiki, a browser sign-in
- **THEN** the question says that the browser stays signed in and that the application can sign the person in again without a question

#### Scenario: Without the permission
- **WHEN** an administrator without `credentials` on ana opens her page
- **THEN** the group is not shown

