## MODIFIED Requirements

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view, a line below it and a
tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. Each object SHALL be
shown under `/admin/objects/{id}/{section}` with these sections: Attributes for every kind; Access, as the
Access section requires; Theming for a client; and Audit, in that order. The Attributes section of a group SHALL list its members, that of a user
its memberships, and that of a folder its readable children of every kind in one paged list, ending, when
the caller holds `create` on the folder, with the create page of each kind for that folder. A folder page
SHALL show no folder tree. A section path that the object does not offer SHALL lead to its Attributes. The
location of a readable object SHALL be shown as the folders above it, from the root folder; an object the
caller cannot read SHALL be shown without a location. An object the API answers with 404 SHALL be shown as
not existing or not visible, without distinguishing the two. A folder whose listing is empty SHALL be stated
to be empty. A caller without roots SHALL be told that there is nothing the account may administer, with a
link to the profile app.

#### Scenario: Folder page
- **WHEN** an administrator holding `create` on `staff` opens it
- **THEN** its Attributes show its name and one list of its children `engineering`, `sales` and its users and groups, ending with links to create a folder, user, group or client in `staff`, and no folder tree is shown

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

### Requirement: Permission-driven actions
The app SHALL offer an operation on an object only when the object's effective permissions, as the admin API
returns them, contain every permission the admin API requires on that object for the operation; a
permission to grant and an entry to revoke count as required on the entry's target, read from the target's
permissions as the API returns them. The app SHALL NOT derive permissions itself. A refusal by the admin API
SHALL be shown beside the action, naming the field when the answer names one, and SHALL leave the shown
object unchanged. Deleting, moving, removing a member, revoking an entry, removing an admitted principal,
removing second factors, an avatar or a theme image, and rotating a secret SHALL require a confirmation.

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

## ADDED Requirements

### Requirement: Settings page
The app SHALL offer a Settings page under `/admin/settings`, and its sidebar entry, only when a root of the
caller is the root folder with `write` among its permissions; `/admin/settings` SHALL lead any other caller
to the Overview. The page SHALL open with the page head of every page, without tabs, and SHALL show its
settings as a stack of sections, each with its own editing. Its Theming section SHALL edit the default
theme.

#### Scenario: Root-folder writer
- **WHEN** tess, holding only `write` on the root folder, opens the admin app
- **THEN** the sidebar lists Settings under "Administration" and no Audit log, and Settings shows the Theming section of the default theme

#### Scenario: Settings refused
- **WHEN** walter, holding only `read` on the root folder, opens `/admin/settings`
- **THEN** the Overview is shown

#### Scenario: Delegated administrator
- **WHEN** carol, whose roots lie below `staff`, opens the admin app
- **THEN** no Settings entry is offered

### Requirement: Theme editing
The default theme's Theming section and a client's Theming section SHALL show and edit the theme's
wordmark, heading, message, accent, logo and background, in the same layout whether viewed or edited, as
an object's attributes are shown. The texts and the accent SHALL be changed through an edit that is saved
or cancelled as a whole, a save sending only the fields that differ from the theme as loaded; the message
SHALL be edited on several lines; the accent SHALL be edited both as a colour and as its hexadecimal text.
A field that inherits SHALL show the value that applies instead, marked as the default's or the built-in
one. On a client, each text and the accent SHALL carry a toggle choosing between the client's own value and
inheriting; switching it on SHALL start from the client's own value as loaded, else from the value that
applied; inheriting, and an own value left empty, SHALL be saved as an empty string. Uploading or
removing a logo or background SHALL take effect at once, without the edit and without discarding its
unsaved changes, and each stored image SHALL be shown as a thumbnail. A refusal SHALL be shown at the field
it names, an image's at that image, with the refusal's message; the section SHALL be read-only for a
caller without `write` on the theme's object.

#### Scenario: Only the changed field
- **WHEN** an administrator on the Settings page changes the default wordmark from empty to `ACME` and saves
- **THEN** `PATCH /api/theme` is sent with `{"wordmark": "ACME"}`

#### Scenario: Built-in value shown
- **WHEN** the default theme sets no heading and the Settings page is opened
- **THEN** the heading shows `Sign in`, marked as built-in

#### Scenario: Default value shown
- **WHEN** the default wordmark is `ACME`, crm's theme sets none, and crm's Theming section is opened
- **THEN** the wordmark shows `ACME` marked as the default's, with its toggle off

#### Scenario: Own value started from the default
- **WHEN** crm's theme sets no accent, the default accent is `#0b5cad`, and an administrator holding `write` on `crm` edits its Theming section and switches on the own accent
- **THEN** the accent field holds `#0b5cad`, ready to be changed

#### Scenario: Back to the default
- **WHEN** an administrator switches off crm's own heading `Sign in to Sales CRM` and saves
- **THEN** `PATCH /api/clients/{crm}/theme` is sent with `{"heading": ""}`, and the heading shows the default's

#### Scenario: Accent refused with its ratio
- **WHEN** an administrator saves the accent `#f59e0b`
- **THEN** the message `white text on #f59e0b has a contrast of 2.14:1; at least 4.5:1 is needed` is shown at the accent, the edit stays open, and the theme is unchanged

#### Scenario: Upload saves at once
- **WHEN** an administrator holding `write` on `crm`, not editing, uploads a PNG as crm's logo
- **THEN** `PUT /api/clients/{crm}/theme/logo` is sent with the file as body and `Content-Type: image/png`, and the new logo's thumbnail is shown

#### Scenario: Upload during an edit
- **WHEN** an administrator has typed a new heading without saving and uploads a background
- **THEN** the background is stored and shown, and the typed heading is still being edited

#### Scenario: Image refused
- **WHEN** an administrator uploads a 3 MiB JPEG as the default background
- **THEN** the refusal is shown at the background, and the previous background stays shown

#### Scenario: Another client
- **WHEN** an administrator editing crm's heading follows a link to `wiki`'s Theming section
- **THEN** wiki's theme is shown, not being edited, and nothing typed for crm is shown or sent

#### Scenario: Read-only theme
- **WHEN** carol, holding `read` but not `write` on `crm`, opens its Theming section
- **THEN** its values and toggles are shown, and neither editing, uploading nor removing is offered

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the logo, or else the built-in mark
followed by the wordmark; the heading; the message with its line breaks; a button filled with the accent;
the background; and the page title the wordmark gives. A client's preview SHALL merge its theme over the
default theme and the built-in look field by field. While the texts or the accent are edited, the preview
SHALL show the edited values.

#### Scenario: Merged preview
- **WHEN** the default theme has the wordmark `ACME`, the message `Use your company account.` and a logo, and crm's theme has the heading `Sign in to Sales CRM`, the accent `#c2410c` and its own logo
- **THEN** crm's preview shows crm's logo, `Sign in to Sales CRM`, `Use your company account.`, a button filled with `#c2410c`, and the title `Sign in · ACME`

#### Scenario: Nothing stored
- **WHEN** no theme is stored and the Settings page is opened
- **THEN** the preview shows the built-in mark followed by `PicoIDP`, the heading `Sign in`, no message, and a button filled with `#0b5cad`

#### Scenario: Edited values previewed
- **WHEN** an administrator editing crm's theme types the heading `CRM sign-in` without saving
- **THEN** the preview shows `CRM sign-in`

#### Scenario: No embedded page
- **WHEN** a Theming section is shown
- **THEN** the preview contains no frame and loads nothing but the theme's images
