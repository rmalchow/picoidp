## MODIFIED Requirements

### Requirement: Themed pages
The wordmark SHALL name every page in its title and SHALL be the text alternative of the top bar's logo.
The top bar SHALL always show a logo: the theme's; or else, where a theme sets a wordmark, the built-in
logo; or else the built-in lockup, the built-in logo and the name `PicoIDP` drawn as one graphic; the
built-in logo and lockup drawn in a shade of the accent. Beside a theme's logo or the built-in logo it
SHALL show the wordmark as text only when a theme sets one, and no text otherwise; on a narrow window the
text SHALL be hidden, the lockup not. The name in the lockup, the wordmark and any text set beside the logo
SHALL share one baseline, in every font; a theme's logo beside a wordmark SHALL be centred on the
wordmark's capitals. In the dark colour scheme a theme's logo SHALL be drawn on a
light plate. The heading
SHALL replace the sign-in page's heading, and the message SHALL be shown under it on the sign-in page, except in
its account choice, line breaks kept. The accent SHALL colour buttons, links and the focus ring, with the text colour the
accent contrast rule gives on accent fills in light and dark mode; other shades SHALL be derived from it,
not stored, and text drawn in a shade of the accent SHALL have a contrast of at least 4.5:1, and a graphic
drawn in a shade of the accent at least 3:1, against what it is drawn on. A background SHALL fill
the page behind the card, darkened by a scrim in dark mode; the top bar SHALL stay opaque over it. The
font SHALL be the first font of every page's text as the Fonts requirement states. Theme
values SHALL reach the page only through
escaped template output and stylesheets and images the idp serves itself. With no theme stored, every page
SHALL be identical to the page without theming.

#### Scenario: Logo and wordmark
- **WHEN** the default theme has the wordmark `ACME` and a logo, and `/login/code` is served
- **THEN** the top bar shows the logo with the text alternative `ACME` and the text `ACME` beside it, not the built-in logo, and the title ends in `· ACME`

#### Scenario: Wordmark without logo
- **WHEN** the default theme has only the wordmark `ACME`
- **THEN** the top bar shows the built-in logo and the text `ACME` beside it

#### Scenario: Logo without wordmark
- **WHEN** the default theme has only a logo
- **THEN** the top bar shows the logo with the text alternative `PicoIDP` and no text beside it, not the built-in lockup

#### Scenario: Wordmark on a phone
- **WHEN** the default theme has the wordmark `ACME` and `/login` is shown 390 pixels wide
- **THEN** the top bar shows the logo and not the text `ACME`

#### Scenario: Logo in the dark scheme
- **WHEN** the default theme has a logo and `/login` is shown in the dark colour scheme
- **THEN** the logo sits on a light plate; the built-in logo, where no theme sets a logo, sits on none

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
- **THEN** the page shows the built-in lockup with the text alternative `PicoIDP` and no text beside it, the heading `Sign in`, links no theme stylesheet, and equals the page served without theming

#### Scenario: Font through a stylesheet
- **WHEN** crm's theme has only the font `noto-sans` and crm's sign-in page is served
- **THEN** the page links a theme stylesheet of the idp that makes Noto Sans the first font, and draws its text in Noto Sans

#### Scenario: Client back to Roboto Condensed
- **WHEN** the default theme has the font `noto-sans` and crm's theme the font `roboto-condensed`
- **THEN** crm's sign-in page draws its text in Roboto Condensed and the default's pages in Noto Sans

#### Scenario: No message in the account choice
- **WHEN** the default theme has the message `Use your company account.` and the account choice is served for Harbor's request
- **THEN** the page shows the heading and not the message

#### Scenario: Lockup without a wordmark
- **WHEN** the default theme sets an accent and neither a wordmark nor a logo, and `/login` is shown 390 pixels wide
- **THEN** the top bar shows the built-in lockup, card and name, in a shade of the accent, and no text beside it

#### Scenario: One baseline
- **WHEN** the default theme has the wordmark `Rand0m Sign-in` and no logo, in either font
- **THEN** the wordmark's baseline is where the lockup's name has its baseline, and its descenders are not cut
