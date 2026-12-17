## MODIFIED Requirements

### Requirement: Themed pages
The wordmark SHALL name every page in its title and SHALL be the text alternative of the top bar's logo.

The top bar SHALL always show a logo: the theme's, else the built-in logo, drawn in a shade of the accent.
Beside the logo the top bar SHALL show the wordmark as text when a theme sets one, else the name `PicoIDP` as
text; on a narrow window that text SHALL be hidden. The wordmark, the name and any text set beside the logo
SHALL share one baseline, in every font; a theme's logo beside a wordmark
SHALL be centred on the wordmark's capitals. A theme's logo SHALL be drawn without a plate. The top bar's
style is set as the Top bar style requirement states.

The sign-in pages SHALL show no heading and no message of the theme: the card begins with the client band
where there is one, then the page's own content.

The accent SHALL colour buttons, links and the focus ring; the text on accent fills and every shade of the
accent SHALL be as the Accent contrast requirement states. A background image SHALL fill the page behind the
card, unchanged in either colour scheme, with a soft glow of the text colour under the card, fading out; else
the background preset SHALL be drawn behind the card, `aurora` where no theme sets a background. No preset
SHALL move; the arrangement of the raised patches of `dots` and `grid` SHALL vary from one page load to the
next. The top bar SHALL stay opaque over either. The text SHALL be drawn in the font the Fonts requirement
states. The card, its fields and its buttons SHALL have medium corners, and the card a soft shadow, whatever
the theme.

Theme values SHALL reach the page only through escaped template output and stylesheets and images the idp
serves itself. With no theme stored, every page SHALL be identical to the page without theming.

#### Scenario: Logo and wordmark
- **WHEN** the default theme has the wordmark `ACME` and a logo, and `/login/code` is served
- **THEN** the top bar shows the logo with the text alternative `ACME` and the text `ACME` beside it, not the built-in logo, and the title ends in `· ACME`

#### Scenario: Wordmark without logo
- **WHEN** the default theme has only the wordmark `ACME`
- **THEN** the top bar shows the built-in logo and the text `ACME` beside it

#### Scenario: Logo without wordmark
- **WHEN** the default theme has only a logo
- **THEN** the top bar shows the logo with the text alternative `PicoIDP` and the text `PicoIDP` beside it

#### Scenario: Wordmark on a phone
- **WHEN** the default theme has the wordmark `ACME` and `/login` is shown 390 pixels wide
- **THEN** the top bar shows the logo and not the text `ACME`

#### Scenario: Logo on the bar in both schemes
- **WHEN** the default theme has a logo and `/login` is shown in the dark colour scheme
- **THEN** the logo sits on the bar with no plate behind it

#### Scenario: Built-in logo in the client's accent
- **WHEN** neither the default theme nor crm's has a logo, crm's theme has the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the top bar's built-in logo is drawn in a shade of `#c2410c` with at least 3:1 against the bar, darker in the light colour scheme and lighter in the dark scheme only as far as needed

#### Scenario: Opaque bar over a background
- **WHEN** wiki's theme has a background and wiki's sign-in page is served
- **THEN** the background fills the page below the top bar, and the bar's own background colour is the one it has without a background

#### Scenario: Accent through a stylesheet
- **WHEN** crm's theme has the accent `#c2410c` and its sign-in page is served
- **THEN** the page links a theme stylesheet of the idp that sets `#c2410c`, and carries no inline style

#### Scenario: Nothing stored
- **WHEN** no theme is stored and `/login` is served
- **THEN** the top bar is white in the light colour scheme and dark grey in the dark one, shows the built-in logo with the text alternative `PicoIDP` and the text `PicoIDP` beside it, the page shows no heading, the `aurora` background, medium corners and a soft shadow, links no theme stylesheet, and equals the page served without theming

#### Scenario: Name without a wordmark
- **WHEN** the default theme sets an accent and neither a wordmark nor a logo, and `/login` is shown 390 pixels wide
- **THEN** the top bar shows the built-in logo in a shade of the accent and no text beside it

#### Scenario: One baseline
- **WHEN** the default theme has the wordmark `Rand0m Sign-in` and no logo, in either font
- **THEN** the wordmark's baseline is where the name `PicoIDP` beside the built-in logo would have its baseline, and its descenders are not cut

#### Scenario: Preset drawn
- **WHEN** crm's theme has the background preset `dots` and the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the page shows a dot pattern in a tint of `#c2410c` behind the card, fetches no background image, and carries no inline style

#### Scenario: Client drops the default's image
- **WHEN** the default theme has a background image, crm's theme has the background preset `plain`, and crm's sign-in page is served
- **THEN** the page shows the plain page colour behind the card and not the default's image

#### Scenario: Corners and shadow fixed
- **WHEN** any theme is stored and `/login` is served
- **THEN** the card, the field and the button are drawn with medium corners, and the card with a soft shadow

#### Scenario: Background image in the dark scheme
- **WHEN** a theme sets a background image and `/login` is shown in the dark scheme
- **THEN** the image keeps its brightness across the page, the card's shadow stays light, and it stays sharp everywhere, lightened around the card and fading out towards the edges

### Requirement: Theme texts in every language
A theme's wordmark SHALL be shown as written, in every page language. The built-in name `PicoIDP` SHALL be
the same in every language.

#### Scenario: Wordmark in a German page
- **WHEN** the default theme has the wordmark `ACME` and `/login` is rendered in German
- **THEN** the top bar's text is `ACME`, the title ends in `ACME`, and the rest of the page is German

#### Scenario: Built-in name
- **WHEN** no theme is stored and `/login` is rendered in German
- **THEN** the top bar's built-in logo with the text `PicoIDP` beside it, and the page title name `PicoIDP`
