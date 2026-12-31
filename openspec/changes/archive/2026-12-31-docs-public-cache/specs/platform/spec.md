## MODIFIED Requirements

### Requirement: Embedded documentation
The binary SHALL serve the documentation site under `/docs/` on the base host without authentication. On the
admin host (`IDP_ADMIN_URL` set) `/docs` and every path below `/docs/` SHALL NOT be served from the site; they
SHALL be answered 302 with the same path and query on the base host. Every response under `/docs` SHALL carry a
Content-Security-Policy whose `default-src` is `'none'` and that allows no script and no inline style. `/docs`,
and every path naming a directory of the site that holds an index page, SHALL redirect to the same path with a
trailing slash, and such a directory SHALL be answered with its index page. Any other path SHALL be answered 404
with the site's not-found page. Files whose names carry a content hash SHALL be cacheable for a year. Every other
response under `/docs`, including the not-found page, SHALL carry `Cache-Control: public, max-age=900`. The binary
SHALL keep only the structure of the embedded site (its file and directory names) in memory, and SHALL read a
file's content from the embedded filesystem when a request needs it.

#### Scenario: Overview
- **WHEN** `GET /docs/` arrives on the base host without a session
- **THEN** the response is 200 with the overview page, and its Content-Security-Policy has `default-src 'none'`, no `script-src` and no `'unsafe-inline'`

#### Scenario: Without trailing slash
- **WHEN** `GET /docs` arrives
- **THEN** the response redirects to `/docs/`

#### Scenario: Unknown page
- **WHEN** `GET /docs/no-such-page/` arrives
- **THEN** the response is 404 with the site's not-found page and `Cache-Control: public, max-age=900`

#### Scenario: Former address
- **WHEN** `GET /docs/users/signing-in/` arrives
- **THEN** the response is 404 with the site's not-found page

#### Scenario: Page cache
- **WHEN** `GET /docs/passkeys/` arrives
- **THEN** the response is 200 with `Cache-Control: public, max-age=900`

#### Scenario: Hashed asset
- **WHEN** a stylesheet under `/docs/_astro/` is requested
- **THEN** the response carries `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs/signing-in/?x=1` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs/signing-in/?x=1`

#### Scenario: Admin host without trailing slash
- **WHEN** `IDP_ADMIN_URL` is set and `GET /docs` arrives on the admin host
- **THEN** the response is 302 with `Location` the base host's `/docs`

### Requirement: Documentation content
The documentation site SHALL be built from the Markdown files directly in `docs/public/`, one page per file
at `/docs/<name>/`, `<name>` being the file name without `.md`. A file name SHALL consist of lower-case
letters, digits and hyphens. The first line of every file SHALL be a level-one heading, which is the page's
title. A file SHALL carry no front matter. `docs/public/README.md` SHALL hold the menu: each level-two heading
is a group, each list entry below it a page with its title and its description, and every other Markdown file
of the folder SHALL be named there exactly once. The overview at `/docs/` SHALL be the text of `README.md`
with the menu. Every page SHALL show a top bar with the name of the documentation and a link back to the
application at `/`, and the menu beside the page's text, or, on a narrow screen, behind a control above it,
the page's own entry marked as current. The build SHALL fail, naming the cause, on a file that breaks these
rules, on a link to a page or heading that does not exist, and on a picture that is missing, unused or not
described. The built pages SHALL contain no inline script and no inline style.

#### Scenario: Page from a file
- **WHEN** `docs/public/passkeys.md` begins with `# Passkeys` and is listed in `README.md`, and the site is built
- **THEN** `/docs/passkeys/` shows `Passkeys` as its heading, and `/docs/` lists it in its group with its description

#### Scenario: Front matter
- **WHEN** a file in `docs/public/` begins with a block between `---` lines
- **THEN** the build fails and names the file

#### Scenario: Page not in the menu
- **WHEN** `docs/public/passkeys.md` exists and `README.md` does not name it
- **THEN** the build fails and names the file

#### Scenario: Broken link
- **WHEN** a page links to `signing-in.md#no-such-heading`
- **THEN** the build fails and names the page and the link

#### Scenario: Picture without a description
- **WHEN** a page shows a picture with empty alternative text
- **THEN** the build fails and names the page and the picture

#### Scenario: Empty folder
- **WHEN** `docs/public/` holds only `README.md` with an empty menu
- **THEN** the build succeeds and the overview says that there are no pages yet

#### Scenario: Inline style in the build
- **WHEN** a built page contains a `style` attribute
- **THEN** the frontend checks (`frontend/scripts/check.sh`) fail
