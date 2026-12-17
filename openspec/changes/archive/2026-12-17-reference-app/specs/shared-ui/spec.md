## MODIFIED Requirements

### Requirement: Shared UI location
The shared user interface parts SHALL live in the `shared-ui/` folder inside the frontend workspace, at
`frontend/shared-ui/`. Its styles SHALL be in `shared-ui/styles/` and its Angular parts in `shared-ui/angular/`. The
reference page is not part of this folder: it is the frontend's `reference` project (see "The reference page is
screenshot-checked"). In every requirement of this capability, a path that begins `shared-ui/` is relative to
`frontend/`. The stylesheets of the apps SHALL be loaded from `shared-ui/styles/`, not from a copy in the apps. The
`@shared-ui` path alias SHALL resolve in the frontend's `tsconfig.json`, and the apps' builds, dev servers and unit
tests SHALL resolve `@angular/core` from the frontend workspace's own `node_modules`, so that one copy of Angular core
is loaded.

#### Scenario: Build reaches the styles
- **WHEN** the profile or admin app is built
- **THEN** the token file and the component stylesheets are read from `shared-ui/styles/` inside `frontend/`

#### Scenario: Unit tests reach the shared UI
- **WHEN** the unit tests of the profile or admin app run
- **THEN** `@shared-ui` resolves to `frontend/shared-ui/angular/index.ts` and `@angular/core` resolves to one copy

#### Scenario: Image build reaches the folder
- **WHEN** the image is built from a clean checkout
- **THEN** the frontend build stage sees `shared-ui/` as part of `frontend/`, with no separate copy beside it

### Requirement: The reference page is screenshot-checked
The reference page SHALL be the Angular project `reference` in `frontend/projects/reference/`, served in development by
`ng serve reference` on port 4440. It SHALL render the shared components that are plain HTML and CSS in
`shared-ui/styles/` and the Angular components of `shared-ui/angular/`, with fixed sample data in its own code, and SHALL
load the same stylesheets as the admin app. It SHALL NOT be built into the profile or admin bundles, nor into the
server's embedded copy of the apps. It SHALL be checked in the light and the dark theme, at widths of 320, 768 and
1280 px. A screenshot check SHALL capture each combination in a pinned browser image and SHALL compare the result byte
for byte with the accepted baseline of the same name. `development/dev ui-check` SHALL fail on any difference, and SHALL
change the baseline only when asked to regenerate it.

#### Scenario: Unchanged page
- **WHEN** `development/dev ui-check` runs against the running reference page and no picture differs from its baseline
- **THEN** the screenshot check passes

#### Scenario: Changed rule
- **WHEN** a rule in `shared-ui/styles/` or a component of `shared-ui/angular/` changes the rendering of the reference page at one width or theme
- **THEN** the check fails and names the picture that differs

#### Scenario: Missing baseline
- **WHEN** a combination has no accepted baseline picture
- **THEN** the check fails and names the missing picture

#### Scenario: Deliberate change
- **WHEN** a change is meant to alter the look and `development/dev ui-check --update-baseline` is run
- **THEN** the baseline pictures are rewritten and the check passes on the next run

#### Scenario: Browser pinned
- **WHEN** the screenshot check runs
- **THEN** it runs in the image built from `development/reference-shots/Dockerfile`, not in a browser on the host

#### Scenario: Apps do not carry the reference
- **WHEN** the profile or admin app is built for production
- **THEN** the build contains no code or markup of the reference page
