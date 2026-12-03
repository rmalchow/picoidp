## ADDED Requirements

### Requirement: My applications
`GET /api/me/applications` SHALL list the clients that have a launch URL and that the client gate admits
the caller to, each with its client id, name and launch URL, ordered by name. The My apps section SHALL
show each of them as a link to its launch URL, and an empty state when there is none.

#### Scenario: Gate applied
- **WHEN** the client `wiki` is restricted to the group `wiki-editors`, the client `grafana` is open, both have a launch URL, and alice is not in `wiki-editors`
- **THEN** alice's list contains `grafana` and not `wiki`

#### Scenario: No launch URL
- **WHEN** the client `backup-job` is open and has no launch URL
- **THEN** no user's list contains `backup-job`

## MODIFIED Requirements

### Requirement: Profile app
The profile app SHALL be served under `/profile/`. A request for a regular file of the app's build other
than its entry page SHALL be answered with that file without a session. A path whose last segment has a
file extension and that names no such file SHALL be answered with 404. Any other path under `/profile/`,
including the entry page's own file name and directories of the build, SHALL be answered with the app's
entry page when the request carries a valid session, and SHALL redirect to `/login` with that path as the
return target otherwise; directory listings SHALL NOT be served. The app SHALL offer exactly three sections, each under its own path: My
apps (`/profile/apps`, the default, listing the user's applications), Profile (`/profile/profile`) and
Security (`/profile/security`). It SHALL contain no administration functions. When the self-service API
answers 401, the app SHALL send the browser to `/login` with the current path as the return target.
`GET /account` SHALL redirect to `/profile/`.

#### Scenario: Deep link while signed out
- **WHEN** `GET /profile/security` arrives without a session cookie
- **THEN** the response redirects to `/login?return=/profile/security`

#### Scenario: Entry page by file name
- **WHEN** `GET /profile/index.html` arrives without a session cookie
- **THEN** the response redirects to `/login`

#### Scenario: Stale asset
- **WHEN** `GET /profile/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Deep link while signed in
- **WHEN** `GET /profile/security` arrives with a valid session cookie
- **THEN** the response is the app's entry page

#### Scenario: Old account bookmark
- **WHEN** `GET /account` arrives
- **THEN** the response redirects to `/profile/`

#### Scenario: No applications
- **WHEN** a signed-in user whom no client with a launch URL admits opens `/profile/apps`
- **THEN** the section shows that no applications are available
