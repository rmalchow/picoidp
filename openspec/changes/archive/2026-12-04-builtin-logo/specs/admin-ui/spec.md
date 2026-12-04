## MODIFIED Requirements

### Requirement: Theme preview
Each Theming section SHALL show a static preview of the theme as the sign-in page would apply it, drawn by
the app from the values, not by embedding a page of the sign-in flow: the logo, or else the built-in logo
drawn in the accent; the heading; the message with its line breaks; a button filled with the accent;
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
