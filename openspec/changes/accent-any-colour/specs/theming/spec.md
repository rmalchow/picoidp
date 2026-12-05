## MODIFIED Requirements

### Requirement: Accent contrast
Every accent of the form `#rrggbb` SHALL be accepted. Text on an accent fill SHALL be white where white has
a contrast of at least 4.5:1 on it as WCAG 2 defines it, and black otherwise. Shades of the accent that
text or graphics are drawn in SHALL be derived by the idp so that text has at least 4.5:1 and graphics at
least 3:1 against what they are drawn on, in both colour schemes, darkening or lightening the accent only
as far as needed.

#### Scenario: Readable accent
- **WHEN** crm's accent is set to `#c2410c`
- **THEN** it is accepted, and crm's buttons are filled with `#c2410c` with white text

#### Scenario: Light accent
- **WHEN** crm's accent is set to `#f59e0b`
- **THEN** it is accepted, crm's buttons are filled with `#f59e0b` with black text, and crm's links are a darker shade of it with at least 4.5:1 against the page

#### Scenario: Just below white's threshold
- **WHEN** crm's accent is set to `#777777`
- **THEN** it is accepted and its buttons carry black text

#### Scenario: Accent text on its tint
- **WHEN** crm's accent is `#f59e0b` and a page shows accent-coloured text on the accent's light tint
- **THEN** that text has a contrast of at least 4.5:1 against the tint

### Requirement: Themed pages
The wordmark SHALL name every page in its title and SHALL be the text alternative of the page header's
logo. The header SHALL show the theme's logo, or else the built-in logo drawn in a shade of the accent, and
SHALL NOT show the wordmark as text. The heading
SHALL replace the sign-in page's heading, and the message SHALL be shown under it on the sign-in page,
line breaks kept. The accent SHALL colour buttons, links and the focus ring, with the text colour the
accent contrast rule gives on accent fills in light and dark mode; other shades SHALL be derived from it,
not stored, and text drawn in a shade of the accent SHALL have a contrast of at least 4.5:1, and a graphic
drawn in a shade of the accent at least 3:1, against what it is drawn on. A background SHALL fill
the page behind the card, darkened by a scrim in dark mode. Theme values SHALL reach the page only through
escaped template output and stylesheets and images the idp serves itself. With no theme stored, every page
SHALL be identical to the page without theming.

#### Scenario: Logo replaces the built-in logo
- **WHEN** the default theme has the wordmark `ACME` and a logo, and `/password/forgot` is served
- **THEN** the header shows the logo with the text alternative `ACME` and neither the built-in logo nor the word `ACME`, and the title ends in `· ACME`

#### Scenario: Wordmark without logo
- **WHEN** the default theme has only the wordmark `ACME`
- **THEN** the header shows the built-in logo with the text alternative `ACME` and not the word `ACME`

#### Scenario: Built-in logo in the client's accent
- **WHEN** neither the default theme nor crm's has a logo, crm's theme has the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the header's built-in logo is drawn in a shade of `#c2410c` with at least 3:1 against the page, darker in the light colour scheme and lighter in the dark scheme only as far as needed

#### Scenario: Accent through a stylesheet
- **WHEN** crm's theme has the accent `#c2410c` and its sign-in page is served
- **THEN** the page links a theme stylesheet of the idp that sets `#c2410c`, and carries no inline style

#### Scenario: Nothing stored
- **WHEN** no theme is stored and `/login` is served
- **THEN** the page shows the built-in logo with the text alternative `PicoIDP` and the heading `Sign in`, links no theme stylesheet, and equals the page served without theming
