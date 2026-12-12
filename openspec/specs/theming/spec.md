# theming Specification

## Purpose
TBD - created by archiving change login-theming. Update Purpose after archive.
## Requirements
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

### Requirement: Theme images
A logo or background SHALL be a PNG, JPEG or WebP image of at most 2 MiB, recognised by decoding, not by a
declared content type, of at most 8192 pixels on each side and at most 12 582 912 pixels in all, checked
before the image is decoded in full, and decoded only after the caller's permission to set it has been
established. The idp SHALL normalise at most one theme image at a time. The idp SHALL scale it down, keeping its aspect ratio and never
scaling up, to fit 512×128 pixels for a logo and 2560×1600 for a background, and SHALL store only what its
own encoder produces from the pixels: a logo as JPEG when uploaded as JPEG and as PNG otherwise, a
background always as JPEG. A stored image SHALL be at most 4 MiB. An image outside these rules SHALL be
refused naming the field, leaving the previous image in place. Setting an image SHALL replace the
previous one.

#### Scenario: Large logo fitted
- **WHEN** a 2000×400 PNG is set as the default logo
- **THEN** the stored logo is a PNG of 512×102 pixels

#### Scenario: Small logo kept
- **WHEN** a 300×80 JPEG is set as crm's logo
- **THEN** the stored logo is a JPEG of 300×80 pixels

#### Scenario: Background as JPEG
- **WHEN** a 4000×2500 WebP is set as wiki's background
- **THEN** the stored background is a JPEG of 2560×1600 pixels

#### Scenario: Pixel bomb
- **WHEN** a 1 MiB PNG declaring 30000×30000 pixels is set as a background
- **THEN** it is refused naming `background` without being decoded, and the previous background remains

#### Scenario: Metadata dropped
- **WHEN** a JPEG carrying EXIF location data is set as a logo
- **THEN** the stored logo carries no EXIF data

### Requirement: Theme of a page
Every server-rendered page SHALL show the theme of the client it belongs to, merged field by field over
the default theme: a field the client's theme sets SHALL win where the default lets clients override it,
any other field SHALL be taken from the default theme, and one empty in both SHALL show the built-in
look. A page SHALL belong to the client named by
`client_id` on `/oauth2/authorize`; on `/oauth2/consent`, to the `client_id` of the request its sealed
value carries, when that value authenticates, expired or not; on `/oauth2/logout`, to the audience of a verified `id_token_hint`,
else to its `client_id`, except a page refusing the hint; on `/device/confirm`, and on the pages answering its form, to the client of its device authorization
while that is stored and unexpired; on `/login`, `/login/password` and `/login/passkey`, to the
`client_id` of an accepted return target whose path is `/oauth2/authorize`, or to the client of the device
authorization of an accepted return target that is such a device confirmation; on `/signup`, likewise by its
return target; on the second-factor, code and new-password pages, to that of the pending sign-in flow's return
target; and on the pages
of a sign-up link, to that of the return target its pending sign-up holds. Any other page, and a page naming no directory
client, SHALL show the default theme. The client SHALL serve only to pick the theme. A page reporting
an internal error, and a page whose themes cannot be read, SHALL be served in the built-in look.

#### Scenario: Client's own heading, default's message
- **WHEN** the default theme has the wordmark `ACME` and the message `Use your company account.`, crm's theme has the heading `Sign in to Sales CRM`, and `/login?return=/oauth2/authorize?client_id=crm` is served
- **THEN** the page shows `Sign in to Sales CRM`, `Use your company account.` and the tab title `Sign in · ACME`

#### Scenario: Locked field
- **WHEN** the default theme has the accent `#0b5cad` and does not let clients override the accent, crm's theme has the accent `#c2410c`, and crm's sign-in page is served
- **THEN** the page and `/theme/{crm}.css` use `#0b5cad`

#### Scenario: Signing in to the profile
- **WHEN** `/login?return=/profile/` is served while the default and crm have themes
- **THEN** the page shows the default theme

#### Scenario: Unknown client
- **WHEN** `/login?return=/oauth2/authorize?client_id=nope` is served
- **THEN** the page shows the default theme

#### Scenario: Second factor
- **WHEN** alice signs in from `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/mfa`
- **THEN** `/login/mfa` shows crm's theme

#### Scenario: Email verification
- **WHEN** bob, whose email is not verified, signs in from `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/code`
- **THEN** `/login/code` shows crm's theme

#### Scenario: Forgot and new password
- **WHEN** alice chooses "Forgot your password?" on crm's password page and reaches `/login/code` and `/login/password-new`
- **THEN** both pages show crm's theme

#### Scenario: Logout by hint
- **WHEN** `/oauth2/logout` carries a valid `id_token_hint` issued to crm and no `client_id`
- **THEN** the sign-out confirmation shows crm's theme

#### Scenario: Database unavailable
- **WHEN** the themes cannot be read while `/login` is served
- **THEN** the page is served in the built-in look

#### Scenario: Sign-up form
- **WHEN** `/signup?return=/oauth2/authorize?client_id=crm…` is served while crm has a theme
- **THEN** the page shows crm's theme

#### Scenario: Sign-up link
- **WHEN** nina opens the sign-up link she requested from `/signup?return=/oauth2/authorize?client_id=crm…`
- **THEN** the confirmation page shows crm's theme

#### Scenario: Password page themed
- **WHEN** alice posts her name on `/login?return=/oauth2/authorize?client_id=crm` and is sent to `/login/password`
- **THEN** `/login/password` shows crm's theme, and the band naming crm when the request is one crm registered

#### Scenario: Consent post
- **WHEN** alice chooses Allow on crm's consent page and the post is answered with the consent page again, or with the 403 page because the gate now refuses
- **THEN** that page shows crm's theme

#### Scenario: Device sign-in
- **WHEN** kubectl has a theme, and alice enters a right user code of `kubectl` at `/device` and is sent to `/login?return=/device/confirm?id=…`, then to the confirmation page
- **THEN** `/device` shows the default theme, and the sign-in page and the confirmation page show kubectl's theme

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

### Requirement: Theme files
The idp SHALL serve without authentication, for `{key}` being `default` or a client's object id, the
merged theme's stylesheet at `GET /theme/{key}.css` and the images stored for that theme at
`GET /theme/{key}/logo` and `GET /theme/{key}/background`, and SHALL answer 404 for a client without a stored theme, for an image not stored,
and for any other key. Sign-in pages SHALL link them with a version parameter derived from the served
content; the profile and admin apps SHALL link the default stylesheet without one, revalidating it at each load.
Each response SHALL carry an ETag derived from its content, and SHALL be cacheable for a year as immutable
only when its version parameter equals the content's version exactly, and to be revalidated otherwise,
a missing version parameter included. An unchanged image SHALL be revalidated without reading its
content. Images SHALL be
served with `X-Content-Type-Options: nosniff`, a Content-Security-Policy that sandboxes them, and
`Cross-Origin-Resource-Policy: same-origin`.

#### Scenario: Current version
- **WHEN** a page links `/theme/default.css?v=…` and that URL is requested
- **THEN** the response is `text/css` with `Cache-Control: public, max-age=31536000, immutable` and an ETag

#### Scenario: Stale version
- **WHEN** the default logo is replaced and its old URL is requested
- **THEN** the response is the new logo with `Cache-Control: no-cache`

#### Scenario: New logo, new URL
- **WHEN** crm's logo is replaced
- **THEN** crm's sign-in page links the logo under another URL than before

#### Scenario: Version prefix
- **WHEN** `/theme/default.css` is requested with `v` set to the first 4 digits of its current version
- **THEN** the response carries `Cache-Control: no-cache`

#### Scenario: No version
- **WHEN** `/theme/default.css` is requested without `v`
- **THEN** the response carries `Cache-Control: no-cache` and an ETag

#### Scenario: Revalidated
- **WHEN** `/theme/default/logo` is requested with `If-None-Match` carrying its current ETag
- **THEN** the response is 304

#### Scenario: Client without a theme
- **WHEN** `/theme/{wiki}.css` is requested while wiki has no stored theme
- **THEN** the response is 404

#### Scenario: App link
- **WHEN** the profile or the admin app's entry page is served
- **THEN** it links `/theme/default.css` without `v`, and a request for it with the ETag of the unchanged stylesheet is answered 304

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

### Requirement: Fonts
The idp SHALL serve, without authentication, a font stylesheet at `GET /static/fonts/fonts.css` and
the font files it names under `/static/fonts/`, all embedded in the binary. Every server-rendered page,
the profile and admin apps and the documentation site SHALL link that stylesheet and SHALL load fonts
from nowhere else. The stylesheet SHALL declare Roboto Condensed and Noto Sans, each covering Latin,
Cyrillic, Greek and Vietnamese, and Noto Sans Hebrew covering Hebrew, upright with variable weight, each split into files limited to a range of characters
so that a browser fetches only the files whose characters a page shows. Text SHALL be drawn in the
first font of the theme, Roboto Condensed unless a theme sets Noto Sans; a character it lacks in Noto
Sans Hebrew, and else in the system's fonts; Chinese, Japanese and Korean SHALL be left to the
system's fonts. The apps SHALL follow the default theme's font. A font file's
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
- **THEN** the heading is drawn in a font of the system, and no font file is fetched for it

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

### Requirement: Theme texts in every language
A theme's wordmark, heading and message SHALL be shown as written, in every page language. Where no theme
sets a heading, the sign-in page's heading SHALL be the catalog's, in the page's language. The built-in
name `PicoIDP` SHALL be the same in every language.

#### Scenario: Custom heading in a German page
- **WHEN** the default theme has the heading `Sign in to ACME` and `/login` is rendered in German
- **THEN** the heading is `Sign in to ACME` and the rest of the page is German

#### Scenario: Built-in heading translated
- **WHEN** no theme sets a heading and `/login` is rendered in German
- **THEN** the heading is the German catalog's sign-in heading, not `Sign in`

#### Scenario: Built-in name
- **WHEN** no theme is stored and `/login` is rendered in German
- **THEN** the top bar's built-in lockup and the page title name `PicoIDP`

