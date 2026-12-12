## MODIFIED Requirements

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the opaque top bar with the logo, or
else the built-in logo, or with no wordmark set the built-in lockup, drawn in the shade of the accent that
the light-scheme sign-in page draws it in, and beside a logo the wordmark when a theme sets one; the heading; the message with its line
breaks; a button filled with the accent, with the text colour the accent contrast rule gives;
the background; the page's text in the theme's font; the page title the wordmark gives; and, in a client's preview only, the client band at the
top of the card with the client's stored logo, or the generic application icon, and display name. A client's preview SHALL merge its theme over the
default theme and the built-in look field by field, taking a field the default does not let clients
override from the default. While the theme is edited, the preview SHALL show the edited values, picked
images included. The preview SHALL be a row of the section's fields, labelled "Preview" as the fields
are, the preview as wide as the fields, its page keeping its proportions as it scales.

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
- **THEN** the preview's top bar shows the built-in lockup, card and name `PicoIDP`, in `#0b5cad`, and the preview shows the heading `Sign in`, no message, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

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
- **WHEN** crm, named `Sales CRM` with the built-in logo `odoo`, has its Theming section opened, and the Settings page's Theming tab is opened
- **THEN** crm's preview begins its card with a band showing that logo and `Sales CRM` above the heading, and the default theme's preview shows no band

#### Scenario: Font previewed
- **WHEN** the default theme's font is Roboto Condensed and an administrator editing crm's theme chooses Noto Sans without saving
- **THEN** crm's preview draws its heading, message and button in Noto Sans, and the default's preview stays in Roboto Condensed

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
- **WHEN** `IDP_SETTING_ACCENT=#0f766e` is set and the admin app is opened
- **THEN** its primary buttons are filled with `#0f766e` in the light scheme

#### Scenario: Theme logo in the admin top bar
- **WHEN** the default theme has the wordmark `ACME` and a logo, and an administrator opens the admin app
- **THEN** the top bar shows that logo with the text alternative `ACME`, the text `ACME` beside it, and "Administration"

#### Scenario: Built-in logo without a brand
- **WHEN** the default theme sets neither a wordmark nor a logo
- **THEN** the admin app's top bar shows the built-in lockup, named `PicoIDP`, and "Administration" beside it on the lockup name's baseline
