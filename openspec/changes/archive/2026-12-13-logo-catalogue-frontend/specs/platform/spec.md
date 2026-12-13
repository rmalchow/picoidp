## MODIFIED Requirements

### Requirement: Host routing
Without `IDP_ADMIN_URL`, every path SHALL be served under every host name the binary is reached by, the
admin app under `/admin/` and the admin API under `/api/` included. With `IDP_ADMIN_URL`, a request SHALL
be an admin-host request exactly when its `Host`, port and letter case disregarded, is the admin URL's host
name. The admin host SHALL serve only the admin app, the admin API, the admin sign-in and sign-out, a
redirect from `/` to `/admin/`, avatars, client logo files, the theme files, the static files of the pages,
the attributions page and its licence files, and the health endpoints, and SHALL answer 404 to every other path, `/api/me/…` included. Every other host SHALL serve
everything else, SHALL answer the admin API with 404, and SHALL redirect `/admin` and every path below it
to the same path on the admin URL. The profile app and the self-service API SHALL be served on the base
host in both layouts.

#### Scenario: Admin API on the base host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /api/session` arrives on the base host with a valid idp session
- **THEN** the response is 404

#### Scenario: Self-service API on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /api/me` arrives on the admin host
- **THEN** the response is 404

#### Scenario: Old admin link
- **WHEN** `IDP_ADMIN_URL` is `https://admin.idp.acmealias.org` and `GET /admin/folders` arrives on the base host
- **THEN** the response redirects to `https://admin.idp.acmealias.org/admin/folders`

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /api/session` arrives with a valid admin session
- **THEN** the response names the admin session's user

#### Scenario: One host, idp session alone
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /api/session` arrives with only a valid idp session cookie, whichever applications' sessions it names
- **THEN** it is answered with 401

#### Scenario: Health on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /readyz` arrives on the admin host while the database answers
- **THEN** the response is 200

#### Scenario: Theme files on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /theme/default.css` arrives on the admin host
- **THEN** the response is the default theme's stylesheet

#### Scenario: Client logos on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /client-logos/{jellyfin}` arrives on the admin host for `jellyfin`'s uploaded logo
- **THEN** the response is that logo

#### Scenario: Attributions on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /attributions` arrives on the admin host
- **THEN** the response is the attributions page

### Requirement: Attributions page
The idp SHALL serve at `GET /attributions`, without authentication, one server-rendered page crediting
every third-party work the binary carries:
- the fonts and the UI icons, each with its licence text, or a link to it for one dedicated to the public
  domain;
- the web apps' bundled packages, by linking each app's own package licence list on that host, for every
  app the binary carries and the host serves, and the admin app's application logo catalogue by linking its
  credits page where the host serves the admin app;
- the Go standard library and every Go module compiled into the binary, each with its version, licence and
  a link to its source.

The licence texts of the Go code SHALL be served as plain text at `GET /attributions/go-modules.txt`. The
page SHALL state the idp's own licence and that its favicon and built-in logo are its own. It SHALL be the same for every
visitor, signed in or not, and SHALL carry the headers of the sign-in flow's pages and no script but the scheme switch's.

#### Scenario: Logo credits linked
- **WHEN** the page is served on a host that serves the admin app
- **THEN** it links the admin app's logo catalogue credits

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
