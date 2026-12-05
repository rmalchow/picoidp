## MODIFIED Requirements

### Requirement: Theme editing
The default theme's Theming section and a client's Theming section SHALL show and edit the theme's
wordmark, heading, message, accent, logo and background, in the same layout whether viewed or edited, as
an object's attributes are shown. The texts and the accent SHALL be changed through an edit that is saved
or cancelled as a whole, a save sending only the fields that differ from the theme as loaded; the message
SHALL be edited on several lines; the accent SHALL be edited both as its hexadecimal text and through a colour picker offering preset
colours and the browser's full colour choice, a click on a preset choosing it and closing the picker.
A field that inherits SHALL show the value that applies instead, marked as the default's or the built-in
one. On a client, each text and the accent SHALL carry a toggle choosing between the client's own value and
inheriting; switching it on SHALL start from the client's own value as loaded, else from the value that
applied; inheriting, and an own value left empty, SHALL be saved as an empty string. Uploading or
removing a logo or background SHALL take effect at once, without the edit and without discarding its
unsaved changes, and each stored image SHALL be shown as a thumbnail. A configured field SHALL show its
value with a lock, marked as set by configuration and naming the variable or the settings file, SHALL
offer neither its toggle, nor a change, nor an upload or removal, and SHALL never be sent; a section
whose fields are all configured SHALL offer no edit. A refusal SHALL be shown at the field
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

#### Scenario: Light accent saved
- **WHEN** an administrator saves the accent `#f59e0b`
- **THEN** it is saved, and the preview's button is filled with `#f59e0b` with black text

#### Scenario: Preset picked with one click
- **WHEN** an administrator editing the theme opens the accent's colour picker and clicks a preset
- **THEN** the accent field holds that preset's hexadecimal value and the picker is closed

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

#### Scenario: Configured accent
- **WHEN** `IDP_SETTING_ACCENT=#0b5cad` is set and an administrator holding `write` on the root folder edits the default's Theming section, changes the wordmark and saves
- **THEN** the accent shows `#0b5cad` with a lock, marked as set by `IDP_SETTING_ACCENT`, offers no change, and `PATCH /api/theme` is sent with the wordmark alone

#### Scenario: Lock kept after a save
- **WHEN** the save of the case above is answered
- **THEN** the accent still shows `#0b5cad` with the lock, marked as set by `IDP_SETTING_ACCENT`

#### Scenario: Configured client heading
- **WHEN** the settings file sets `clients.crm.heading` and an administrator holding `write` on `crm` edits its Theming section
- **THEN** the heading shows the configured value marked as set by the settings file, with no toggle

#### Scenario: Configured logo
- **WHEN** the default's logo is configured and the default's Theming section is opened by an administrator holding `write` on the root folder
- **THEN** the logo's thumbnail is shown, marked as set by configuration, and neither upload nor removal is offered

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the logo, or else the built-in logo
drawn in the shade of the accent that the light-scheme sign-in page draws it in; the heading; the message with its line
breaks; a button filled with the accent, with the text colour the accent contrast rule gives;
the background; and the page title the wordmark gives. A client's preview SHALL merge its theme over the
default theme and the built-in look field by field. While the texts or the accent are edited, the preview
SHALL show the edited values.

#### Scenario: Merged preview
- **WHEN** the default theme has the wordmark `ACME`, the message `Use your company account.` and a logo, and crm's theme has the heading `Sign in to Sales CRM`, the accent `#c2410c` and its own logo
- **THEN** crm's preview shows crm's logo, `Sign in to Sales CRM`, `Use your company account.`, a button filled with `#c2410c`, and the title `Sign in · ACME`

#### Scenario: Nothing stored
- **WHEN** no theme is stored and the Settings page is opened
- **THEN** the preview's header shows the built-in logo in `#0b5cad` and not the word `PicoIDP`, and the preview shows the heading `Sign in`, no message, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

#### Scenario: Edited values previewed
- **WHEN** an administrator editing crm's theme types the heading `CRM sign-in` without saving
- **THEN** the preview shows `CRM sign-in`

#### Scenario: No embedded page
- **WHEN** a Theming section is shown
- **THEN** the preview contains no frame and loads nothing but the theme's images

#### Scenario: Light accent previewed
- **WHEN** neither the default theme nor crm's has a logo and an administrator editing crm's theme types the accent `#f59e0b`
- **THEN** the preview's button is filled with `#f59e0b` with black text, and its built-in logo is drawn in the darker shade the sign-in page uses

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
