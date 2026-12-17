## ADDED Requirements

### Requirement: Shared UI location
The shared user interface parts SHALL live in the `shared-ui/` folder at the repository root. Its styles SHALL be in
`shared-ui/styles/`, its Angular parts in `shared-ui/angular/`, and its reference page in `shared-ui/reference/`. The
stylesheets of the apps SHALL be loaded from `shared-ui/styles/`, not from a copy in the apps.

#### Scenario: Build reaches the styles
- **WHEN** the profile or admin app is built
- **THEN** the token file and the component stylesheets are read from `shared-ui/styles/`

#### Scenario: Image build reaches the folder
- **WHEN** the image is built from a clean checkout
- **THEN** the frontend build stage sees `shared-ui/` at the path the relative imports expect

### Requirement: Shared UI boundary
A file under `shared-ui/` SHALL NOT import or reference a file outside `shared-ui/` by a relative path, and SHALL NOT
contain a picoidp name: the `idp-` class or selector prefix, the `@idp/` alias, the `/api/`, `/admin` or `/profile`
paths, or the product name. The boundary check SHALL fail the frontend check when a file breaks this rule, and its own
test SHALL show that it fails on a file that does.

#### Scenario: Import out of the folder
- **WHEN** a file in `shared-ui/angular/` imports from `../../frontend/projects/admin`
- **THEN** the boundary check fails, naming the file

#### Scenario: Picoidp name in a shared file
- **WHEN** a file in `shared-ui/styles/` contains the selector `.idp-card`
- **THEN** the boundary check fails, naming the file and the name

#### Scenario: Clean folder
- **WHEN** no file under `shared-ui/` breaks the rule
- **THEN** the boundary check passes

### Requirement: Shared UI version
The shared UI SHALL carry a version constant, `SHARED_UI_VERSION`, exported from `shared-ui/angular/index.ts` and
re-exported by the kit, so that a build can show which version it contains.

#### Scenario: Constant reachable from the apps
- **WHEN** the kit's index is imported by an app
- **THEN** `SHARED_UI_VERSION` is available with the value in `shared-ui/angular/index.ts`
