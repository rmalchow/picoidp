## MODIFIED Requirements

### Requirement: Themes
The idp SHALL keep at most one default theme and at most one theme per client. A theme SHALL have a
wordmark, a heading, a message, an accent colour, a font, corners, a shadow, a top bar style, a logo plate, a logo
and a background, each of which MAY be empty; an empty field SHALL be inherited. The background SHALL be either a
background image or a background preset, never both: storing a preset SHALL remove the theme's background image, and
storing a background image SHALL remove its preset, in the same write.

A text SHALL be plain text, with line breaks normalised to `\n` and surrounding white space removed: the
wordmark at most 40 and the heading at most 80 characters, both on one line, the message at most 500
characters. No text SHALL contain a control character other than a line break in the message, nor a
Unicode format character, bidirectional overrides and isolates included. The accent SHALL be `#` followed
by six hexadecimal digits, stored in lower case. The font SHALL be `roboto-condensed` or `noto-sans`; the
background preset `plain`, `aurora`, `gradient`, `dots`, `grid`, `spectrum` or `deep`; the corners `square`, `small`, `medium`,
`large` or `round`; the shadow `none`, `soft` or `strong`; the top bar style `follow`, `dark` or `accent`; the logo
plate `none` or `light`. A value outside these rules SHALL be refused naming the field.

The default theme SHALL also hold the set of its fields that clients may override, every field unless set
otherwise; a field outside that set is locked. The background SHALL be one field of that set, covering its
image and its preset. A client's value of a locked field SHALL be kept and SHALL
NOT be applied. A theme left with every field empty and, for the default, every field overridable SHALL be
removed.

#### Scenario: Wordmark too long
- **WHEN** the default theme's wordmark is set to 41 characters
- **THEN** it is refused naming `wordmark`, and the theme is unchanged

#### Scenario: Heading on two lines
- **WHEN** crm's heading is set to `Sign in\nto CRM`
- **THEN** it is refused naming `heading`

#### Scenario: Bidirectional override
- **WHEN** crm's heading is set to `Sign in to ` followed by U+202E and `MRC`
- **THEN** it is refused naming `heading`

#### Scenario: Markup kept as text
- **WHEN** the default wordmark is set to `<b>ACME</b>`
- **THEN** it is stored as given and `/login` shows the characters `<b>ACME</b>`

#### Scenario: Accent normalised
- **WHEN** crm's accent is set to `#C2410C`
- **THEN** crm's theme has the accent `#c2410c`

#### Scenario: Accent shorthand refused
- **WHEN** crm's accent is set to `#c40`
- **THEN** it is refused naming `accent`

#### Scenario: Theme emptied
- **WHEN** crm's theme has only a heading and the heading is set to empty
- **THEN** no theme is stored for crm

#### Scenario: Everything overridable by default
- **WHEN** no default theme is stored
- **THEN** clients may override every theme field

#### Scenario: Value kept under a lock
- **WHEN** crm's theme has its own logo and the default stops letting clients override the logo
- **THEN** crm's logo stays stored, and crm's sign-in page shows the default's logo

#### Scenario: Unlocked again
- **WHEN** the default of the case above lets clients override the logo again
- **THEN** crm's sign-in page shows crm's own logo

#### Scenario: Default holding only a lock
- **WHEN** the default theme sets no field and does not let clients override the accent
- **THEN** the default theme stays stored

#### Scenario: Font chosen
- **WHEN** crm's font is set to `noto-sans`
- **THEN** crm's theme has the font `noto-sans`

#### Scenario: Unknown font
- **WHEN** crm's font is set to `comic-sans`
- **THEN** it is refused naming `font`

#### Scenario: Preset replaces the image
- **WHEN** crm's theme has a background image and its background preset is set to `dots`
- **THEN** crm's theme has the preset `dots` and no background image

#### Scenario: Image replaces the preset
- **WHEN** crm's theme has the background preset `dots` and a background image is set
- **THEN** crm's theme has that image and no background preset

#### Scenario: Unknown preset
- **WHEN** crm's background preset is set to `stars`
- **THEN** it is refused naming `background_preset`

#### Scenario: Corners and shadow chosen
- **WHEN** crm's corners are set to `round` and its shadow to `none`
- **THEN** crm's theme has the corners `round` and the shadow `none`

#### Scenario: Preset under a locked background
- **WHEN** the default does not let clients override the background and crm's background preset is set to `grid`
- **THEN** it is refused as locked, naming `background_preset`

#### Scenario: Top bar and plate chosen
- **WHEN** crm's top bar style is set to `accent` and its logo plate to `light`
- **THEN** crm's theme has those two values

#### Scenario: Unknown top bar style
- **WHEN** crm's top bar style is set to `pink`
- **THEN** it is refused naming `topbar`, and the theme is unchanged

#### Scenario: Top bar locked
- **WHEN** the default does not let clients override the top bar style and crm's is set to `dark`
- **THEN** it is refused as locked, naming `topbar`

### Requirement: Themed pages
The wordmark SHALL name every page in its title and SHALL be the text alternative of the top bar's logo.

The top bar SHALL always show a logo: the theme's; else, where a theme sets a wordmark, the built-in logo;
else the built-in lockup, the built-in logo and the name `PicoIDP` drawn as one graphic. The built-in logo
and lockup SHALL be drawn in a shade of the accent. Beside a theme's logo or the built-in logo the top bar
SHALL show the wordmark as text when a theme sets one, and no text otherwise; on a narrow window that text
SHALL be hidden, the lockup not. The name in the lockup, the wordmark and any text set beside the logo
SHALL share one baseline, in every font; a theme's logo beside a wordmark SHALL be centred on the
wordmark's capitals. A theme's logo SHALL be drawn on a light plate only where the logo plate is `light` and the
top bar is dark or accent, or the top bar follows the colour scheme and the scheme is dark; on a light top bar no plate
SHALL be drawn. The top bar's style is set as the Top bar style requirement states.

The heading SHALL replace the sign-in page's heading, and the message SHALL be shown under it, line breaks
kept, on the sign-in page except in its account choice. The accent SHALL colour buttons, links and the
focus ring; the text on accent fills and every shade of the accent SHALL be as the Accent contrast
requirement states. A background image SHALL fill the page behind the card, unchanged in either colour
scheme, with a soft glow of the text colour under the card, fading out; else the background preset SHALL be drawn behind the card, `aurora` where no theme sets a
background. No preset SHALL move; the arrangement of the raised patches of `dots` and `grid` SHALL vary from one page load to the next.
The top bar SHALL stay opaque over either. The font SHALL be the first font of every page's
text as the Fonts requirement states.

The corners SHALL set the rounding of the card, the fields and the buttons, and the shadow
the card's shadow, `medium` and `soft` where no theme sets them.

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
- **THEN** the top bar shows the logo with the text alternative `PicoIDP` and no text beside it, not the built-in lockup

#### Scenario: Wordmark on a phone
- **WHEN** the default theme has the wordmark `ACME` and `/login` is shown 390 pixels wide
- **THEN** the top bar shows the logo and not the text `ACME`

#### Scenario: Logo in the dark scheme
- **WHEN** the default theme has a logo, its logo plate is `light`, and `/login` is shown in the dark colour scheme
- **THEN** the logo sits on a light plate; with the logo plate `none` the logo sits on no plate, and the built-in logo, where no theme sets a logo, sits on none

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
- **THEN** the page shows the built-in lockup with the text alternative `PicoIDP` and no text beside it, the heading `Sign in`, the `aurora` background, medium corners and a soft shadow, links no theme stylesheet, and equals the page served without theming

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

#### Scenario: Preset drawn
- **WHEN** crm's theme has the background preset `dots` and the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the page shows a dot pattern in a tint of `#c2410c` behind the card, fetches no background image, and carries no inline style

#### Scenario: Client drops the default's image
- **WHEN** the default theme has a background image, crm's theme has the background preset `plain`, and crm's sign-in page is served
- **THEN** the page shows the plain page colour behind the card and not the default's image

#### Scenario: Round corners
- **WHEN** the default theme has the corners `round` and `/login` is served
- **THEN** the card, the field and the button are drawn with round corners, the field and the button as pills

#### Scenario: Apps unchanged
- **WHEN** the default theme has the corners `square` and the shadow `strong`
- **THEN** the profile and admin apps draw their controls and cards as without a theme

#### Scenario: Background image in the dark scheme
- **WHEN** a theme sets a background image and `/login` is shown in the dark scheme
- **THEN** the image keeps its brightness across the page, the card's shadow stays light even with the shadow `strong`, and it stays sharp everywhere, lightened around the card and fading out towards the edges

## ADDED Requirements

### Requirement: Top bar style
The top bar, on the sign-in pages and in the profile and admin apps, SHALL be drawn in the style its theme sets:
`follow` (the default) as the colour scheme does, white in the light scheme and dark grey in the dark one; `dark`
dark in both colour schemes, with light text; `accent` filled with the theme's accent, with white or black text,
whichever reaches 4.5 : 1 on the accent. The page below the bar SHALL keep the colour scheme it has in every style.
Menus opened from the bar SHALL keep the page's colours, so that their text is readable on the page. The built-in
logo on an `accent` bar SHALL draw its tile in near-black, its lines showing the bar behind them. On a `dark` or `accent`
bar the search field SHALL be a field slightly lighter or darker than the bar and remain readable. A theme's top bar
style that a page does not know SHALL be drawn as `follow`.

#### Scenario: Accent bar in both schemes
- **WHEN** the default theme's accent is `#c2410c` and its top bar style is `accent`
- **THEN** the apps' bar and the sign-in bar are `#c2410c` with white text in both colour schemes, and the page below keeps the scheme the person chose

#### Scenario: Yellow accent
- **WHEN** the accent is `#ffff00` and the top bar style is `accent`
- **THEN** the bar's text is black and reads at 4.5 : 1 or better

#### Scenario: Default unchanged
- **WHEN** a theme sets no top bar style
- **THEN** the bar is white in the light scheme and dark grey in the dark scheme, as before this change

#### Scenario: Client's bar under the default's lock
- **WHEN** the default lets clients override the top bar style and crm's theme sets `dark`
- **THEN** crm's sign-in page shows a dark bar in both schemes, and the default's apps show their own style
