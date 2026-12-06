## MODIFIED Requirements

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the opaque top bar with the logo, or
else the built-in logo drawn in the shade of the accent that the light-scheme sign-in page draws it in, and
beside it the wordmark when a theme sets one; the heading; the message with its line
breaks; a button filled with the accent, with the text colour the accent contrast rule gives;
the background; the page title the wordmark gives; and, in a client's preview only, the client band at the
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
- **THEN** the preview's top bar shows the built-in logo in `#0b5cad` and not the word `PicoIDP`, and the preview shows the heading `Sign in`, no message, a button filled with `#0b5cad`, and the title `Sign in · PicoIDP`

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
