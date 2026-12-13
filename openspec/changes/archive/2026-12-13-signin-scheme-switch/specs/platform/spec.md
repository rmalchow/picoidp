## MODIFIED Requirements

### Requirement: Attributions page
The idp SHALL serve at `GET /attributions`, without authentication, one server-rendered page crediting
every third-party work the binary carries:
- each built-in application logo with its title, licence and source and, where its licence requires, its
  credit, a note of the change made and its licence text; a logo under its owner's own terms as used under
  them, with a link to them, and a logo drawn unaltered as such;
- the fonts and the UI icons, each with its licence text, or a link to it for one dedicated to the public
  domain;
- the web apps' bundled packages, by linking each app's own package licence list on that host, for every
  app the binary carries and the host serves;
- the Go standard library and every Go module compiled into the binary, each with its version, licence and
  a link to its source.

The licence texts of the Go code SHALL be served as plain text at `GET /attributions/go-modules.txt`, and
the full texts of the licences that require a logo to be accompanied by them as plain text under
`/attributions/licenses/`. The page SHALL state the idp's own licence and that its favicon and built-in
logo are its own, and SHALL say that the marks are their owners' trademarks. It SHALL be the same for every
visitor, signed in or not, and SHALL carry the headers of the sign-in flow's pages and no script but the scheme switch's.

#### Scenario: Logo credit
- **WHEN** `GET /attributions` arrives without a session
- **THEN** the page lists the built-in logo `forgejo` with the licence `CC-BY-SA-4.0`, its author, its source, the change made and that the rendering is under the same licence

#### Scenario: Owner's own terms and unaltered logos
- **WHEN** the attributions page is served
- **THEN** it lists `harbor` as used under its owner's own terms, linking them, and `openwebui` as shown unaltered

#### Scenario: Copyleft logo licence text
- **WHEN** the page lists `hedgedoc` under `AGPL-3.0-or-later`
- **THEN** it links that licence's full text served under `/attributions/licenses/` as `text/plain`, and names the logo file as its own source

#### Scenario: Signed-in visitor
- **WHEN** alice, signed in, opens `/attributions` on the base host
- **THEN** the page is the one a visitor without a session gets, and the response sets no cookie

#### Scenario: Go module with source link
- **WHEN** the attributions page is served
- **THEN** it lists `github.com/go-sql-driver/mysql` with its version, `MPL-2.0` and a link to that version's source

#### Scenario: Go licence texts
- **WHEN** `GET /attributions/go-modules.txt` arrives
- **THEN** the response is `text/plain` holding the licence files of the Go standard library and of every Go module compiled into the binary

#### Scenario: App lists per host
- **WHEN** `IDP_ADMIN_URL` is set and the page is served on the base host and on the admin host
- **THEN** the base host's page links `/profile/3rdpartylicenses.txt` and not the admin app's list, and the admin host's links `/admin/3rdpartylicenses.txt` and not the profile app's

#### Scenario: Apps not built
- **WHEN** a binary built without the web apps serves the page
- **THEN** the page says that the apps are not built into it and links no package list

#### Scenario: Icon licence without the apps
- **WHEN** a binary built without the web apps serves the page
- **THEN** the page carries the licence text of the icon set whose icon the sign-in pages draw
