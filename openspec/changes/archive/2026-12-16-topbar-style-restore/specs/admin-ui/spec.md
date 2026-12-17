## MODIFIED Requirements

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
it without a plate, or else the built-in logo, or with no wordmark set the built-in lockup, drawn in the shade of the accent that
the light-scheme sign-in page draws it in, and beside a logo the wordmark when a theme sets one; a button filled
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
- **THEN** the preview's top bar is white and shows the built-in lockup with the name `PicoIDP` in `#0b5cad`, the preview shows the `aurora` background, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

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

## ADDED Requirements

### Requirement: Top bar style editing
The Theme editor SHALL offer the top bar style as three choices (`follow`, `dark`, `accent`), after the accent. Each
choice's preview SHALL draw the top bar in that style. Changing the choice SHALL enable Save; Save SHALL store it with
the other fields of the theme.

#### Scenario: Accent previewed
- **WHEN** an administrator opens the Theme editor of the default theme with the accent `#c2410c` and selects the top bar `accent`
- **THEN** the preview's bar is `#c2410c` with white text, and Save becomes enabled
