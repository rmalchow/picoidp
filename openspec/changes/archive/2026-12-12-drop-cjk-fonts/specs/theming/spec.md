## MODIFIED Requirements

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
