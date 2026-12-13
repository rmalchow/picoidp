## MODIFIED Requirements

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
removing a logo or background SHALL be offered only while editing, a picked image being shown at once and
stored only on save, and refused at once when its type or size is one the image rules refuse; each image SHALL be shown as a thumbnail in a box as wide as the text fields, the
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
- **THEN** the admin app's top bar shows the built-in lockup, named `PicoIDP`, and "Administration" beside it on the lockup name's baseline
