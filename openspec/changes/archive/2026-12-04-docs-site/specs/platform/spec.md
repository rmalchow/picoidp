## MODIFIED Requirements

### Requirement: Embedded web apps
The binary SHALL carry the production build of every web app and of the documentation site embedded in
it and serve them without files on disk. A binary built without an app's or the site's build SHALL still
compile, and SHALL answer that build's paths with 503 and a message naming the missing build. The release
image SHALL be built with every app's build and the site's, and SHALL fail to build when one of them does
not build.

#### Scenario: Build without the frontend
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where no app has been built
- **THEN** the build succeeds, and the binary answers `GET /profile/` with 503

#### Scenario: Build without the documentation
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where the documentation site has not been built
- **THEN** the build succeeds, and the binary answers `GET /docs/` with 503

#### Scenario: Release image
- **WHEN** the release image runs and a signed-in user requests `/profile/`
- **THEN** the response is the profile app's entry page, served from the binary

## ADDED Requirements

### Requirement: Embedded documentation
The binary SHALL serve the documentation site under `/docs/` on the base host without authentication.
Every response under `/docs` SHALL carry a Content-Security-Policy whose `default-src` is `'none'` and
that allows no script and no inline style. `/docs`, and every path naming a directory of the site that
holds an index page, SHALL redirect to the same path with a trailing slash, and such a directory SHALL be
answered with its index page. Any other path SHALL be answered 404 with the site's not-found page. Files
whose names carry a content hash SHALL be cacheable for a year; every other response SHALL require
revalidation.

#### Scenario: Overview
- **WHEN** `GET /docs/` arrives on the base host without a session
- **THEN** the response is 200 with the overview page, and its Content-Security-Policy has `default-src 'none'`, no `script-src` and no `'unsafe-inline'`

#### Scenario: Without trailing slash
- **WHEN** `GET /docs` arrives
- **THEN** the response redirects to `/docs/`

#### Scenario: Unknown page
- **WHEN** `GET /docs/users/no-such-page/` arrives
- **THEN** the response is 404 with the site's not-found page

#### Scenario: Hashed asset
- **WHEN** a stylesheet under `/docs/_astro/` is requested
- **THEN** the response may be cached for a year without revalidation

#### Scenario: Admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs/` arrives on the admin host
- **THEN** the response is 404

### Requirement: Documentation content
The documentation site SHALL be built from the Markdown files directly in `docs/users/` and
`docs/admin/`, one page per file at `/docs/<section>/<name>/`, `<name>` being the file name without
`.md`. A file name SHALL consist of lower-case letters, digits and hyphens. Every file SHALL carry the
frontmatter keys `title` (string), `description` (string) and `order` (number). The site SHALL have an
overview at `/docs/` and an index per section, each listing the section's pages by ascending `order`
with their title and description, and SHALL build when a section has no files, its listings then saying
that there are no pages yet. The build SHALL fail, naming the cause, on a file that breaks these rules
and on a link to a `/docs/` page or heading that does not exist. The built pages SHALL contain no inline
script and no inline style.

#### Scenario: Page from a file
- **WHEN** `docs/users/passkeys.md` has the title `Passkeys` and the site is built
- **THEN** `/docs/users/passkeys/` shows `Passkeys` as its heading and `/docs/users/` lists it with its description

#### Scenario: Missing key
- **WHEN** a file in `docs/admin/` has no `order`
- **THEN** the build fails and names the file and `order`

#### Scenario: Broken link
- **WHEN** a page links to `/docs/users/permissions/#no-such-heading`
- **THEN** the build fails and names the page and the link

#### Scenario: Empty section
- **WHEN** `docs/admin/` holds no Markdown file
- **THEN** the build succeeds and `/docs/admin/` says that there are no pages yet

#### Scenario: Inline style in the build
- **WHEN** a built page contains a `style` attribute
- **THEN** the frontend checks (`frontend/scripts/check.sh`) fail
