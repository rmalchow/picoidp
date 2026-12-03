## RENAMED Requirements

- FROM: `### Requirement: Public URL`
- TO: `### Requirement: Base URL`

## MODIFIED Requirements

### Requirement: Base URL
`IDP_BASE_URL` SHALL be required and SHALL be an absolute URL consisting of scheme and host (with an
optional port) only: no path, query, fragment or trailing slash. Its scheme SHALL be `https`, except that
`http` SHALL be accepted when the host is `localhost` or a loopback address. It SHALL be the issuer. When
`IDP_BASE_URL` is missing and `IDP_PUBLIC_URL` is set, the message SHALL say that `IDP_PUBLIC_URL` was
renamed to `IDP_BASE_URL`.

#### Scenario: Plain http on a public host
- **WHEN** `IDP_BASE_URL` is `http://idp.example.com`
- **THEN** the binary refuses to start and names `IDP_BASE_URL`

#### Scenario: Base URL with a path
- **WHEN** `IDP_BASE_URL` is `https://example.com/idp`
- **THEN** the binary refuses to start and names `IDP_BASE_URL`

#### Scenario: Plain http on localhost
- **WHEN** `IDP_BASE_URL` is `http://localhost:8380`
- **THEN** the binary starts

#### Scenario: Old name
- **WHEN** the binary starts with `IDP_PUBLIC_URL=https://www.idp.acmealias.org` and without `IDP_BASE_URL`
- **THEN** it refuses to start, and the message names `IDP_BASE_URL` and says that `IDP_PUBLIC_URL` was renamed

### Requirement: Absolute URLs from configuration
Every absolute URL the binary emits SHALL be built from `IDP_BASE_URL`, or from `IDP_ADMIN_URL` for a URL
on the admin host, never from the request's `Host` or forwarding headers.

#### Scenario: Foreign Host header
- **WHEN** a request arrives with `Host: evil.example`
- **THEN** no URL in the response refers to `evil.example`

#### Scenario: Admin URL in the profile
- **WHEN** `IDP_ADMIN_URL` is `https://admin.idp.acmealias.org` and a user holding an ACL entry requests `GET /api/me`
- **THEN** its `admin_url` is `https://admin.idp.acmealias.org/admin/`

## ADDED Requirements

### Requirement: Admin URL
`IDP_ADMIN_URL` SHALL be optional. When set, it SHALL obey the rules of `IDP_BASE_URL`, and its host name
SHALL differ from the host name of `IDP_BASE_URL`, ports and letter case disregarded.

#### Scenario: Same host, other port
- **WHEN** `IDP_BASE_URL` is `http://localhost:8380` and `IDP_ADMIN_URL` is `http://localhost:8381`
- **THEN** the binary refuses to start and names `IDP_ADMIN_URL`

#### Scenario: Separate host
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org` and `IDP_ADMIN_URL` is `https://admin.idp.acmealias.org`
- **THEN** the binary starts

### Requirement: Host routing
Without `IDP_ADMIN_URL`, every path SHALL be served under every host name the binary is reached by, the
admin app under `/admin/` and the admin API under `/api/` included. With `IDP_ADMIN_URL`, a request SHALL
be an admin-host request exactly when its `Host`, port and letter case disregarded, is the admin URL's host
name. The admin host SHALL serve only the admin app, the admin API, the admin sign-in and sign-out, a
redirect from `/` to `/admin/`, avatars, the static files of the pages and the health endpoints, and SHALL
answer 404 to every other path, `/api/me/…` included. Every other host SHALL serve everything else, SHALL
answer the admin API with 404, and SHALL redirect `/admin` and every path below it to the same path on the
admin URL. The profile app and the self-service API SHALL be served on the base host in both layouts.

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
