## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
session of the admin API's caller, and SHALL redirect to `/login` on the same host with that path as the
return target otherwise, except that, without `IDP_ADMIN_URL`, a valid idp session whose stored level is
below the bar SHALL be sent to the step-up, `/login/mfa` with that path as return target, when its user
has a factor that would raise it there, and SHALL otherwise be answered with the page saying that the
administration needs a second factor, or a passkey where the bar is `passkey`, linking to
`/profile/security`. Every response of the app SHALL carry the headers the profile app's responses carry.
One build of the app SHALL serve both layouts: every URL the app requests or links to on its own host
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
- **WHEN** `IDP_ADMIN_URL` is unset, the bar is `second-factor`, and alice, who has a TOTP secret, opens `/admin/` with a session at the level `password`
- **THEN** the response redirects to the step-up `/login/mfa?return=/admin/`, and after her code the admin app is served

#### Scenario: One host, no second factor yet
- **WHEN** `IDP_ADMIN_URL` is unset, the bar is `second-factor`, and bob, who has none, opens `/admin/` with a valid session
- **THEN** the response is the page saying that the administration needs a second factor, linking to `/profile/security`

#### Scenario: One host, after a passwordless profile sign-in
- **WHEN** `IDP_ADMIN_URL` is unset, `passkey_sign_in` is on, and alice, an administrator, signed in to My profile with her security key and its PIN
- **THEN** `/admin/` serves the admin app without a further sign-in, whatever the bar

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

### Requirement: Sign-in policy editing
The Sign-in tab of the Settings page SHALL show the sign-in setting in two sections, "Sign-in", holding
the bar and "Passkeys can sign in on their own", and "Sign-up", holding the sign-up fields, each edited
through an edit that is saved or cancelled as a whole, one section at a time, a save sending only that
section's fields that differ from the setting as loaded. The same controls SHALL be shown in the same
places outside and during editing, disabled outside editing: the bar as a radio group of the steps
Password, + Second factor and Passkey, each step up to the chosen one shown as filled; "Passkeys can sign
in on their own" as a checkbox; the sign-up booleans as toggles. Each control SHALL show the value that
applies, the built-in one where nothing is stored, and the checkbox SHALL be marked as built-in off while
nothing is stored. Below the bar, one line SHALL say what the bar and the checkbox accept, following the
values being edited, and a line SHALL say that only a bar the caller's own sign-in meets can be saved,
naming `IDP_SETTING_SIGN_IN` as the way back. A configured field SHALL show its value with a lock,
marked as set by configuration and naming the variable or the settings file, in a disabled control, and
SHALL never be sent; a section whose fields are all configured SHALL offer no edit. The sign-up folder
SHALL be shown as the folder, as none, or as deleted, SHALL be picked among the folders on which the
caller holds `create`, and SHALL be clearable. The Sign-up section SHALL warn when sign-up is effectively
on without an existing sign-up folder, and SHALL name, while sign-up is effectively on, the clients that
admit users of the effective sign-up folder. A refusal SHALL be shown at the field it names; both
sections SHALL be read-only for a caller without `write` on the root folder.

#### Scenario: Built-in values shown
- **WHEN** nothing is stored or configured and the Settings page is opened
- **THEN** the bar is filled up to + Second factor, the checkbox is off and marked as built-in off, and the line reads "Accepted: a password with an authenticator code, a recovery code or any passkey."

#### Scenario: Accept line follows the edit
- **WHEN** an administrator edits Sign-in, chooses Passkey and ticks "Passkeys can sign in on their own"
- **THEN** the line reads "Accepted: a password with any passkey, or a passkey with PIN, fingerprint or face alone." before anything is saved

#### Scenario: Only the changed field
- **WHEN** an administrator edits Sign-in, chooses Password and saves
- **THEN** `PATCH /api/policy` is sent with `{"sign_in": "password"}`

#### Scenario: Same controls in both modes
- **WHEN** the Settings page is opened and an administrator then edits Sign-in
- **THEN** the same radio group and checkbox are shown in the same places before and after, disabled before

#### Scenario: Bar above the caller's sign-in
- **WHEN** an administrator whose session's level is `second-factor` chooses Passkey and saves
- **THEN** the refusal is shown at the bar, and Sign-in stays being edited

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

#### Scenario: Configured bar
- **WHEN** `IDP_SETTING_SIGN_IN=passkey` is set and an administrator holding `write` on the root folder opens the Sign-in tab
- **THEN** the bar shows Passkey disabled with a lock, marked as set by `IDP_SETTING_SIGN_IN`

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view (a client's own logo, or the
generic application icon when it has none), a line below it and a
tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; Theming for a client; and Audit, in that order. The Attributes section of a group SHALL list its members, that of a user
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
- **THEN** its sections are Attributes, Theming and Audit, in that order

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
header row, saved with the section. On a client, a field the default does not let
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

