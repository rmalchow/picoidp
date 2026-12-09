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
- **WHEN** `IDP_ADMIN_URL` is set and `GET /static/app-logos/jellyfin.svg` arrives on the admin host
- **THEN** the response is the built-in logo `jellyfin`

#### Scenario: Attributions on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /attributions` arrives on the admin host
- **THEN** the response is the attributions page
