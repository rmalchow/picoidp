## MODIFIED Requirements

### Requirement: Documentation content
The documentation site SHALL be built from the Markdown files directly in `docs/users/`, one page per file
at `/docs/<name>/`, `<name>` being the file name without `.md`. A file name SHALL consist of lower-case
letters, digits and hyphens. The first line of every file SHALL be a level-one heading, which is the page's
title. A file SHALL carry no front matter. `docs/users/README.md` SHALL hold the menu: each level-two heading
is a group, each list entry below it a page with its title and its description, and every other Markdown file
of the folder SHALL be named there exactly once. The overview at `/docs/` SHALL be the text of `README.md`
with the menu. Every page SHALL show a top bar with the name of the documentation and a link back to the
application at `/`, and the menu beside the page's text, or, on a narrow screen, behind a control above it,
the page's own entry marked as current. The build SHALL fail, naming the cause, on a file that breaks these
rules, on a link to a page or heading that does not exist, and on a picture that is missing, unused or not
described. The built pages SHALL contain no inline script and no inline style.

#### Scenario: Page from a file
- **WHEN** `docs/users/passkeys.md` begins with `# Passkeys` and is listed in `README.md`, and the site is built
- **THEN** `/docs/passkeys/` shows `Passkeys` as its heading, and `/docs/` lists it in its group with its description

#### Scenario: Front matter
- **WHEN** a file in `docs/users/` begins with a block between `---` lines
- **THEN** the build fails and names the file

#### Scenario: Page not in the menu
- **WHEN** `docs/users/passkeys.md` exists and `README.md` does not name it
- **THEN** the build fails and names the file

#### Scenario: Broken link
- **WHEN** a page links to `signing-in.md#no-such-heading`
- **THEN** the build fails and names the page and the link

#### Scenario: Picture without a description
- **WHEN** a page shows a picture with empty alternative text
- **THEN** the build fails and names the page and the picture

#### Scenario: Empty folder
- **WHEN** `docs/users/` holds only `README.md` with an empty menu
- **THEN** the build succeeds and the overview says that there are no pages yet

#### Scenario: Inline style in the build
- **WHEN** a built page contains a `style` attribute
- **THEN** the frontend checks (`frontend/scripts/check.sh`) fail
