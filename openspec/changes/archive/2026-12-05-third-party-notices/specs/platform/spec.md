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
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /api/session` arrives with a valid idp session
- **THEN** the response names the session's user

#### Scenario: Health on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /readyz` arrives on the admin host while the database answers
- **THEN** the response is 200

#### Scenario: Theme files on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /theme/default.css` arrives on the admin host
- **THEN** the response is the default theme's stylesheet

#### Scenario: Client logos on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /static/app-logos/jellyfin.svg` arrives on the admin host
- **THEN** the response is the built-in logo `jellyfin`

#### Scenario: Attributions on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /attributions` arrives on the admin host
- **THEN** the response is the attributions page

## ADDED Requirements

### Requirement: Attributions page
The idp SHALL serve at `GET /attributions`, without authentication, one server-rendered page crediting
every third-party work the binary carries: each built-in application logo with its title, licence and
source, and, where its licence requires, its credit, a note of the change made and its licence text, saying for a logo under its owner's
own terms that it is used under them with a link to them, and for a logo drawn unaltered that it is; the fonts with their licence text;
the UI icons; the web apps' bundled packages, by linking each app's own package licence list on that
host for every app the binary carries and the host serves; and the Go standard library and every Go
module compiled into the binary, each with its version, licence and a link to its source. The licence
texts of the Go code SHALL be served at `GET /attributions/go-modules.txt` as plain text, and the full
texts of the licences that require a logo to be accompanied by them under `/attributions/licenses/` as
plain text. The page SHALL
state the idp's own licence and that its favicon and built-in logo are its own, SHALL say that the marks
are their owners' trademarks, SHALL be the same for every visitor, signed in or not, and SHALL carry the
headers of the sign-in flow's pages and no script.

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

### Requirement: Third-party notice check
The licence files of the Go standard library and of every Go module compiled into `cmd/idp` SHALL be
generated from the module cache into a file in the repository that the binary embeds. The structural
checks SHALL fail when that file differs from a fresh generation, and when a module has no licence file
or one not recognised as MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, MPL-2.0 or ISC, naming the module.
The frontend checks SHALL fail when an app's production build carries no package licence list.

#### Scenario: Dependency bumped without regenerating
- **WHEN** a Go module is upgraded and the generated licence file is not regenerated
- **THEN** `backend/scripts/check.sh` fails saying that the file is stale

#### Scenario: Unrecognised licence
- **WHEN** a dependency update links a module whose only licence file is GPL-3.0
- **THEN** `backend/scripts/check.sh` fails naming that module

#### Scenario: Licence list missing from an app build
- **WHEN** the admin app is built without `3rdpartylicenses.txt`
- **THEN** `frontend/scripts/check.sh` fails naming the admin app
