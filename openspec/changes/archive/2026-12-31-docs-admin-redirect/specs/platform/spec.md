## MODIFIED Requirements

### Requirement: Embedded documentation
The binary SHALL serve the documentation site under `/docs/` on the base host without authentication. On the
admin host (`IDP_ADMIN_URL` set) `/docs` and every path below `/docs/` SHALL NOT be served from the site; they
SHALL be answered 302 with the same path and query on the base host. Every response under `/docs` SHALL carry a
Content-Security-Policy whose `default-src` is `'none'` and that allows no script and no inline style. `/docs`,
and every path naming a directory of the site that holds an index page, SHALL redirect to the same path with a
trailing slash, and such a directory SHALL be answered with its index page. Any other path SHALL be answered 404
with the site's not-found page. Files whose names carry a content hash SHALL be cacheable for a year; every other
response SHALL require revalidation.

#### Scenario: Overview
- **WHEN** `GET /docs/` arrives on the base host without a session
- **THEN** the response is 200 with the overview page, and its Content-Security-Policy has `default-src 'none'`, no `script-src` and no `'unsafe-inline'`

#### Scenario: Without trailing slash
- **WHEN** `GET /docs` arrives
- **THEN** the response redirects to `/docs/`

#### Scenario: Unknown page
- **WHEN** `GET /docs/no-such-page/` arrives
- **THEN** the response is 404 with the site's not-found page

#### Scenario: Former address
- **WHEN** `GET /docs/users/signing-in/` arrives
- **THEN** the response is 404 with the site's not-found page

#### Scenario: Hashed asset
- **WHEN** a stylesheet under `/docs/_astro/` is requested
- **THEN** the response may be cached for a year without revalidation

#### Scenario: Admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs/signing-in/?x=1` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs/signing-in/?x=1`

#### Scenario: Admin host without trailing slash
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs`
