## ADDED Requirements

### Requirement: Embedded documentation
The binary SHALL carry the static build of the documentation site embedded in it and serve it under
`/docs/` on the base host without authentication. Every response under `/docs` SHALL carry a
Content-Security-Policy that permits no script and no inline style. `/docs` and every path naming a
directory of the site without a trailing slash SHALL redirect to the path with the slash, and a
directory SHALL be answered with its index page. A path naming no file of the site SHALL be answered
404 with the site's not-found page. Files whose names carry a content hash SHALL be cacheable for a
year; every other response SHALL require revalidation. A binary built without the site SHALL still
compile and SHALL answer `/docs/` with 503 and a message naming the missing build. The release image
SHALL be built with the site and SHALL fail to build when the site does not build.

#### Scenario: Overview
- **WHEN** `GET /docs/` arrives on the base host without a session
- **THEN** the response is 200 with the overview page and a Content-Security-Policy without `script-src` or `'unsafe-inline'`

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

#### Scenario: Build without the site
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where the site has not been built
- **THEN** the build succeeds, and the binary answers `GET /docs/` with 503

### Requirement: Documentation content
The documentation site SHALL be built from the Markdown files directly in `docs/users/` and
`docs/admin/`, one page per file at `/docs/<section>/<name>/`, `<name>` being the file name without
`.md`. Every file SHALL carry the frontmatter keys `title` (string), `description` (string) and
`order` (number); a file without one of them or with a value of another type SHALL fail the build,
naming the file and the key. The site SHALL have an overview at `/docs/` and an index per section, each
listing the section's pages by ascending `order` with their title and description, and SHALL build
when a section has no files, its listings then saying that there are no pages yet. The built pages
SHALL contain no inline script and no inline style.

#### Scenario: Page from a file
- **WHEN** `docs/users/passkeys.md` has the title `Passkeys` and the site is built
- **THEN** `/docs/users/passkeys/` shows `Passkeys` as its heading and `/docs/users/` lists it with its description

#### Scenario: Missing key
- **WHEN** a file in `docs/admin/` has no `order`
- **THEN** the build fails and names the file and `order`

#### Scenario: Empty section
- **WHEN** `docs/admin/` holds no Markdown file
- **THEN** the build succeeds and `/docs/admin/` says that there are no pages yet

#### Scenario: Inline style in the build
- **WHEN** a built page contains a `style` attribute
- **THEN** the frontend checks (`frontend/scripts/check.sh`) fail
