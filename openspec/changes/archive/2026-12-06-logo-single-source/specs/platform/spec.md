## MODIFIED Requirements

### Requirement: Embedded web apps
The binary SHALL carry the production build of every web app and of the documentation site embedded in
it and serve them without files on disk. A binary built without an app's or the site's build SHALL still
compile, and SHALL answer that build's paths with 503 and a message naming the missing build. The release
image SHALL be built with every app's build and the site's, and SHALL fail to build when one of them does
not build. The apps SHALL link the pages' icon, `/static/favicon.svg`, and carry no copy of it.

#### Scenario: Build without the frontend
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where no app has been built
- **THEN** the build succeeds, and the binary answers `GET /profile/` with 503

#### Scenario: Build without the documentation
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where the documentation site has not been built
- **THEN** the build succeeds, and the binary answers `GET /docs/` with 503

#### Scenario: Release image
- **WHEN** the release image runs and a signed-in user requests `/profile/`
- **THEN** the response is the profile app's entry page, served from the binary

#### Scenario: App icon
- **WHEN** the admin app's entry page is served at `/admin/`
- **THEN** its icon link resolves to `/static/favicon.svg`, and the admin app's build holds no `favicon.svg`
