## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Directory browser
The app SHALL offer a sidebar with Overview, Approvals (the Pending approvals page) only when offered, Users, Groups, Clients and Folders and, under the heading
"Administration", Audit log and Settings, each only when offered, the heading only when one of them is,
marking the section of the current view. The
content area SHALL start at the same position on every page: every page SHALL open with a head of fixed
height holding a breadcrumb row, a headline carrying the icon of its kind or view (a client's own logo, or the
generic application icon when it has none), a line below it and a
tab bar, each row kept, empty, when the page has nothing for it, also while its data loads. Each object SHALL be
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

### Requirement: Client editor
The app SHALL edit every client setting the admin API exposes in one section, grouped under Identity,
URLs, Protocol, Sign-in requirement and Lifetimes in that order, keep the client id and confidentiality read-only after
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
Sign-in requirement SHALL hold toggles for requiring a second factor, the second-factor methods
(Authenticator app, Passkey; none on meaning the server's), passkeys only with a PIN or biometric,
refusing a passkey alone and refusing the mail code, in the same places whether viewed or edited. A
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
The editor SHALL show the client's logo, or the generic application icon, and what it is, and SHALL offer
a caller holding `write` on the client to change it as its own operation, applied at once: a grid of
"None" and the logos of the application logo catalogue by title, filtered by a search over their titles
and names, and an upload of a PNG, JPEG or WebP image. Picking a catalogue logo SHALL upload it as an
image; the card SHALL then name the logo an uploaded image.

#### Scenario: Settings grouped
- **WHEN** the client `wiki` is opened
- **THEN** Identity holds the client id, display name and confidentiality; URLs the launch URL, redirect URIs and post-logout redirect URIs; Protocol the grant types, in one field the groups claim toggle and format, the "Ask every time" toggle, the "Implicit consent" toggle and the "Require PKCE" toggle, each row labelled beside its controls; Sign-in requirement its five settings; Lifetimes the four lifetimes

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

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the opaque top bar with the logo, or
else the built-in logo, or with no wordmark set the built-in lockup, drawn in the shade of the accent that
the light-scheme sign-in page draws it in, and beside a logo the wordmark when a theme sets one; the heading; the message with its line
breaks; a button filled with the accent, with the text colour the accent contrast rule gives;
the background image or preset; the card's, field's and button's corners and the card's shadow; the page's text in the theme's font; the page title the wordmark gives; and, in a client's preview only, the client band at the
top of the card with the client's stored logo, or the generic application icon, and display name. A client's preview SHALL merge its theme over the
default theme and the built-in look field by field, taking a field the default does not let clients
override from the default. While the theme is edited, the preview SHALL show the edited values, picked
images included. The preview SHALL be a row of the section's fields, labelled "Preview" as the fields
are, the preview as wide as the fields, its page keeping its proportions as it scales. A switch below
the preview SHALL show it in the light or the dark colour scheme, starting in the admin app's own.

#### Scenario: Preview in the dark scheme
- **WHEN** an administrator chooses Dark below the default theme's preview with the background `aurora`
- **THEN** the preview shows the dark page, card and texts, and Aurora at the strength the dark sign-in page draws it

#### Scenario: Merged preview
- **WHEN** the default theme has the wordmark `ACME`, the message `Use your company account.` and a logo, and crm's theme has the heading `Sign in to Sales CRM`, the accent `#c2410c` and its own logo
- **THEN** crm's preview shows crm's logo with `ACME` beside it, `Sign in to Sales CRM`, `Use your company account.`, a button filled with `#c2410c`, and the title `Sign in · ACME`

#### Scenario: Locked field previewed
- **WHEN** the case above holds except that the default does not let clients override the logo
- **THEN** crm's preview shows the default's logo

#### Scenario: Wordmark previewed
- **WHEN** the default theme has only the wordmark `ACME` and the Settings page is opened
- **THEN** the preview's top bar shows the built-in logo and `ACME` beside it

#### Scenario: Nothing stored
- **WHEN** no theme is stored and the Settings page is opened
- **THEN** the preview's top bar shows the built-in lockup, card and name `PicoIDP`, in `#0b5cad`, and the preview shows the `aurora` background, the heading `Sign in`, no message, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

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
- **THEN** the preview contains no frame and loads nothing but the theme's images, images picked in the edit, the files of the idp's font stylesheet and, in a client's preview, the client's logo

#### Scenario: Light accent previewed
- **WHEN** neither the default theme nor crm's has a logo and an administrator editing crm's theme types the accent `#f59e0b`
- **THEN** the preview's button is filled with `#f59e0b` with black text, and its built-in logo is drawn in the darker shade the sign-in page uses

#### Scenario: Client band previewed
- **WHEN** crm, named `Sales CRM` with an uploaded logo, has its Theming section opened, and the Settings page's Theming tab is opened
- **THEN** crm's preview begins its card with a band showing that logo and `Sales CRM` above the heading, and the default theme's preview shows no band

#### Scenario: Font previewed
- **WHEN** the default theme's font is Roboto Condensed and an administrator editing crm's theme chooses Noto Sans without saving
- **THEN** crm's preview draws its heading, message and button in Noto Sans, and the default's preview stays in Roboto Condensed

#### Scenario: Looks previewed
- **WHEN** an administrator editing crm's theme chooses the preset Grid, the corners Square and the shadow None without saving
- **THEN** the preview shows the grid behind the card, square corners on the card, field and button, and no shadow under the card
