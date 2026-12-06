## MODIFIED Requirements

### Requirement: Themes
The idp SHALL keep at most one default theme and at most one theme per client. A theme SHALL have a
wordmark, a heading, a message, an accent colour, a font, a logo and a background image, each of which MAY be
empty; an empty field SHALL mean that the field is inherited. A text SHALL be plain text, with line breaks
normalised to `\n` and surrounding white space removed: the wordmark at most 40 and the heading at most 80
characters, both on one line, the message at most 500 characters; no text SHALL contain a control
character other than a line break in the message, nor a Unicode format character, bidirectional
overrides and isolates included. The accent SHALL be `#` followed by six hexadecimal
digits, stored in lower case. The font SHALL be `roboto-condensed` or `noto-sans`. A value outside these rules SHALL be refused naming the field. The default
theme SHALL also hold the set of its fields that clients may override, every field unless set otherwise;
a field outside that set is locked. A client's value of a locked field SHALL be kept and SHALL NOT be
applied. A theme left with every field empty and, for the default, every field overridable SHALL be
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

### Requirement: Themed pages
The wordmark SHALL name every page in its title and SHALL be the text alternative of the top bar's logo.
The top bar SHALL always show a logo: the theme's, or else the built-in logo drawn in a shade of the
accent. Beside it, it SHALL show the wordmark as text only when a theme sets one, and no text otherwise;
on a narrow window the text SHALL be hidden. In the dark colour scheme a theme's logo SHALL be drawn on a
light plate. The heading
SHALL replace the sign-in page's heading, and the message SHALL be shown under it on the sign-in page,
line breaks kept. The accent SHALL colour buttons, links and the focus ring, with the text colour the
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
- **THEN** the top bar shows the logo with the text alternative `PicoIDP` and no text beside it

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
- **THEN** the page shows the built-in logo with the text alternative `PicoIDP` and no text beside it, the heading `Sign in`, links no theme stylesheet, and equals the page served without theming

#### Scenario: Font through a stylesheet
- **WHEN** crm's theme has only the font `noto-sans` and crm's sign-in page is served
- **THEN** the page links a theme stylesheet of the idp that makes Noto Sans the first font, and draws its text in Noto Sans

#### Scenario: Client back to Roboto Condensed
- **WHEN** the default theme has the font `noto-sans` and crm's theme the font `roboto-condensed`
- **THEN** crm's sign-in page draws its text in Roboto Condensed and the default's pages in Noto Sans

### Requirement: Theme changes audited
Every change of a theme SHALL record one `theme.update` event in the same transaction, targeting the
client for a client's theme and the root folder for the default theme, naming each changed field with its
old and new value, an image by its format, byte size and pixel size, and the fields clients may override
as the list of their names. A change that changes nothing SHALL
record nothing. A theme deleted together with its client SHALL be recorded by the client's deletion event
only. No event SHALL contain image data.

#### Scenario: Accent changed
- **WHEN** carol changes crm's accent from `#0b5cad` to `#c2410c`
- **THEN** a `theme.update` event names carol as actor, targets crm and records the accent `#0b5cad` → `#c2410c`

#### Scenario: Font changed
- **WHEN** an administrator changes the default font from empty to `noto-sans`
- **THEN** a `theme.update` event targets the root folder and records the font from empty to `noto-sans`

#### Scenario: Default logo set
- **WHEN** an administrator sets a logo on the default theme
- **THEN** a `theme.update` event targets the root folder and records the logo's format, byte size and pixel size, and no image data

#### Scenario: Override switched off
- **WHEN** an administrator stops letting clients override the logo and the background, all fields having been overridable
- **THEN** a `theme.update` event targets the root folder and records `overridable` from all seven field names to `wordmark`, `heading`, `message`, `accent`, `font`

#### Scenario: Deleted with its client
- **WHEN** the client crm, which has a theme, is deleted
- **THEN** one `client.delete` event is recorded and no `theme.update` event

#### Scenario: Removing nothing
- **WHEN** crm's logo is removed while crm has none
- **THEN** no event is recorded

## ADDED Requirements

### Requirement: Fonts
The idp SHALL serve, without authentication, a font stylesheet at `GET /static/fonts/fonts.css` and
the font files it names under `/static/fonts/`, all embedded in the binary. Every server-rendered page,
the profile and admin apps and the documentation site SHALL link that stylesheet and SHALL load fonts
from nowhere else. The stylesheet SHALL declare Roboto Condensed and Noto Sans, each covering Latin,
Cyrillic, Greek and Vietnamese, Noto Sans Hebrew covering Hebrew, and Noto Sans SC and Noto Sans TC
covering Chinese, upright with variable weight, each split into files limited to a range of characters
so that a browser fetches only the files whose characters a page shows. Text SHALL be drawn in the
first font of the theme, Roboto Condensed unless a theme sets Noto Sans; a character it lacks in Noto
Sans Hebrew, then Noto Sans SC, then Noto Sans TC, and else in the system's fonts. Korean syllables
SHALL be left to the system's fonts. The apps SHALL follow the default theme's font. A font file's
name SHALL change with its content, and the file SHALL be cacheable for a year as immutable; the
stylesheet SHALL carry an ETag, be revalidated at each use, and be sent compressed when the request
accepts gzip. A name naming no font file SHALL be answered with 404.

#### Scenario: Latin page
- **WHEN** `/login` is shown with no theme stored
- **THEN** the browser fetches Roboto Condensed's latin file and no Noto file

#### Scenario: Extended Latin name
- **WHEN** alice, whose display name is `Łukasz Dvořák`, opens `/logout`
- **THEN** every letter of her name is drawn in Roboto Condensed

#### Scenario: Chinese heading
- **WHEN** crm's heading is `登录到销售系统` and crm's sign-in page is shown
- **THEN** the heading is drawn in Noto Sans SC, and only the Noto Sans SC files holding its characters are fetched

#### Scenario: Hebrew under Noto Sans
- **WHEN** the default theme has the font `noto-sans` and the heading `כניסה לחשבון`
- **THEN** `/login` draws its Latin text in Noto Sans and the heading in Noto Sans Hebrew

#### Scenario: Apps follow the default
- **WHEN** the default theme has the font `noto-sans` and alice opens the profile app
- **THEN** the app's text is drawn in Noto Sans

#### Scenario: Font file cached
- **WHEN** a font file named in `fonts.css` is requested
- **THEN** the response is `font/woff2` with `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Stylesheet compressed
- **WHEN** `/static/fonts/fonts.css` is requested with `Accept-Encoding: gzip, br`
- **THEN** the response carries `Content-Encoding: gzip`, `Cache-Control: no-cache` and an ETag

#### Scenario: Unknown font file
- **WHEN** `/static/fonts/nope.woff2` is requested
- **THEN** the response is 404
