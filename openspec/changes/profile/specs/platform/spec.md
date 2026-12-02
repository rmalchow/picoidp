## ADDED Requirements

### Requirement: Embedded web apps
The binary SHALL carry the production build of every web app embedded in it and serve the apps without
files on disk. A binary built without an app's build SHALL still compile, and SHALL answer that app's
paths with 503 and a message naming the missing build. The release image SHALL be built with every app's
build and SHALL fail to build when an app does not build.

#### Scenario: Build without the frontend
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where no app has been built
- **THEN** the build succeeds, and the binary answers `GET /profile/` with 503

#### Scenario: Release image
- **WHEN** the release image runs and a signed-in user requests `/profile/`
- **THEN** the response is the profile app's entry page, served from the binary
