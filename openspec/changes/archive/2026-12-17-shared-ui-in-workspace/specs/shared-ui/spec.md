## MODIFIED Requirements

### Requirement: Shared UI location
The shared user interface parts SHALL live in the `shared-ui/` folder inside the frontend workspace, at
`frontend/shared-ui/`. Its styles SHALL be in `shared-ui/styles/`, its Angular parts in `shared-ui/angular/`, and its
reference page in `shared-ui/reference/`. In every requirement of this capability, a path that begins `shared-ui/`
is relative to `frontend/`. The stylesheets of the apps SHALL be loaded from `shared-ui/styles/`, not from a copy in
the apps. The `@shared-ui` path alias SHALL resolve in the frontend's `tsconfig.json`, and the apps' builds, dev servers
and unit tests SHALL resolve `@angular/core` from the frontend workspace's own `node_modules`, so that one copy of
Angular core is loaded.

#### Scenario: Build reaches the styles
- **WHEN** the profile or admin app is built
- **THEN** the token file and the component stylesheets are read from `shared-ui/styles/` inside `frontend/`

#### Scenario: Unit tests reach the shared UI
- **WHEN** the unit tests of the profile or admin app run
- **THEN** `@shared-ui` resolves to `frontend/shared-ui/angular/index.ts` and `@angular/core` resolves to one copy

#### Scenario: Image build reaches the folder
- **WHEN** the image is built from a clean checkout
- **THEN** the frontend build stage sees `shared-ui/` as part of `frontend/`, with no separate copy beside it
