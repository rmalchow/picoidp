## MODIFIED Requirements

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

### Requirement: Theme editing
The default theme's Theming section and a client's Theming section SHALL show and edit the theme's
wordmark, heading, message, accent, font, corners, shadow, logo and background, each as one row of a label and its field, the
same controls in the same places whether viewed or edited, read-only outside editing, so that switching
modes moves nothing. Every change, images included, SHALL be made through an edit that is saved or
cancelled as a whole: a save SHALL send only what differs from the theme as loaded, and a cancel SHALL
discard everything not yet stored, images included. The message SHALL be edited on several lines; the accent
SHALL be edited both as its hexadecimal text and through a colour picker offering preset colours and the
browser's full colour choice, a click on a preset choosing it and closing the picker; the font SHALL
be chosen among the fonts the idp offers, each option named and drawn in its font; the corners and the
shadow SHALL each be chosen among their levels, in order. The background SHALL be chosen among the
background presets, each shown as a small picture of itself in the theme's accent, and an uploaded image,
choosing one dropping the other. On the default,
an empty text or accent SHALL show the built-in value as its placeholder, an empty font, corners, shadow or
background the built-in choice, sent as an empty string when chosen, an empty accent's swatch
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
- **THEN** a header row reads "Clients may override" over one column of nine toggles, one per field, the logo's and the background's in line with the texts'

#### Scenario: Font chosen
- **WHEN** an administrator edits the default's Theming section, chooses Noto Sans and saves
- **THEN** `PATCH /api/theme` is sent with `{"font": "noto-sans"}`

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
- **WHEN** `IDP_SETTING_ACCENT` is set to `"#0b5cad"`, quotes included, and an administrator holding `write` on the root folder edits the default's Theming section, changes the wordmark and saves
- **THEN** the accent shows `#0b5cad` with a lock, marked as set by configuration, offers no change, and `PATCH /api/theme` is sent with the wordmark alone

#### Scenario: Lock kept after a save
- **WHEN** the save of the case above is answered
- **THEN** the accent still shows `#0b5cad` with the lock, marked as set by configuration

#### Scenario: Configured client heading
- **WHEN** the settings file sets `clients.crm.heading` and an administrator holding `write` on `crm` edits its Theming section
- **THEN** the heading shows the configured value marked as set by configuration, and offers no control to empty it

#### Scenario: Configured logo
- **WHEN** the default's logo is configured and the default's Theming section is edited by an administrator holding `write` on the root folder
- **THEN** the logo's thumbnail is shown, marked as set by configuration, and neither upload nor removal is offered

#### Scenario: Configured overrides
- **WHEN** the settings file sets `default.theme_overridable: [heading]` and the default's Theming section is edited
- **THEN** the "Clients may override" header carries the lock marked as set by configuration, and no toggle of its column can be changed

#### Scenario: Preset chosen over an image
- **WHEN** crm has a background image and an administrator editing crm's Theming section chooses the preset Dots and saves
- **THEN** the image is no longer shown as chosen, and `PATCH /api/clients/{crm}/theme` is sent with `{"background_preset": "dots"}`

#### Scenario: Image chosen over a preset
- **WHEN** crm's background preset is `grid` and an administrator editing crm's Theming section picks a PNG as the background and saves
- **THEN** `PUT /api/clients/{crm}/theme/background` is sent and the preset is no longer shown as chosen

#### Scenario: Corners chosen
- **WHEN** an administrator edits the default's Theming section, chooses the corners Round and saves
- **THEN** `PATCH /api/theme` is sent with `{"corners": "round"}`

#### Scenario: Image dropped while editing
- **WHEN** an administrator edits crm's Theming section and drops a PNG on the logo's box
- **THEN** the PNG is shown as crm's logo at once and stored only when the edit is saved

#### Scenario: No drop outside editing
- **WHEN** an administrator drops a PNG on the logo's box of crm's Theming section while not editing
- **THEN** nothing is staged or stored
