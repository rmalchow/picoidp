## MODIFIED Requirements

### Requirement: Profile app
The profile app SHALL be served under `/profile/`. A request for a regular file of the app's build other
than its entry page SHALL be answered with that file without a session. A path whose last segment has a
file extension and that names no such file SHALL be answered with 404. Any other path under `/profile/`,
including the entry page's own file name and directories of the build, SHALL be answered with the app's
entry page when the browser holds a valid session for My profile, and SHALL redirect to `/login` with that path as the
return target otherwise; directory listings SHALL NOT be served. The app SHALL offer exactly three sections, each under its own path: My
apps (`/profile/apps`, the default, listing the user's applications), Profile (`/profile/profile`) and
Security (`/profile/security`). It SHALL contain no administration functions. Its primary colour SHALL
follow the default theme's accent as the admin app's does. The top bar SHALL show the default theme's brand
as the sign-in pages' top bar shows a theme's: always a logo, the theme's, its text alternative the wordmark
or else `PicoIDP`; or else the built-in logo where the theme sets a wordmark, or else the built-in lockup;
beside a logo the wordmark as text only when the theme sets one,
hidden on a narrow window; in the dark colour scheme a theme's logo on a light plate. The top bar SHALL show the
user's avatar and display name as one button that opens a menu offering, in this order, "Administration"
linking to the profile's `admin_url` and carrying the picked theme, only when the profile carries one, a
switch to the other colour theme labelled by the theme it switches to, and, set apart and last, "Sign
out", which ends the session for My profile and lands on the sign-in page; the top bar SHALL hold no other link to the admin app. When the
self-service API answers 401, the app SHALL send the browser to `/login` with the current path as the
return target.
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
- **WHEN** `GET /profile/security` arrives from a browser holding a valid session for My profile
- **THEN** the response is the app's entry page

#### Scenario: Signed in to another application only
- **WHEN** `GET /profile/security` arrives from a browser holding a valid session for wiki and none for My profile
- **THEN** the response redirects to `/login?return=/profile/security`

#### Scenario: Old account bookmark
- **WHEN** `GET /account` arrives
- **THEN** the response redirects to `/profile/`

#### Scenario: No applications
- **WHEN** a signed-in user whom no client with a launch URL admits opens `/profile/apps`
- **THEN** the section shows that no applications are available

#### Scenario: Administration in the user menu
- **WHEN** carol, whose `GET /api/me` carries `admin_url` `https://admin.idp.acmealias.org/admin/`, opens the profile app and its user menu
- **THEN** the menu's first item "Administration" links to `https://admin.idp.acmealias.org/admin/`, and the top bar outside the menu links nowhere but to `/profile/`

#### Scenario: No administration item
- **WHEN** alice, whose `GET /api/me` carries no `admin_url`, opens the profile app's user menu
- **THEN** the menu offers the theme switch and "Sign out" and no link to the admin app

#### Scenario: Theme logo in the top bar
- **WHEN** the default theme has the wordmark `ACME` and a logo, and alice opens the profile app
- **THEN** the top bar shows that logo with the text alternative `ACME` and the text `ACME` beside it, and not the built-in logo

#### Scenario: Wordmark without a logo
- **WHEN** the default theme has the wordmark `ACME` and no logo, and alice opens the profile app
- **THEN** the top bar shows the built-in logo and the text `ACME` beside it

#### Scenario: Logo without a wordmark
- **WHEN** the default theme has a logo and no wordmark, and alice opens the profile app
- **THEN** the top bar shows that logo with the text alternative `PicoIDP` and no text beside it

#### Scenario: Nothing set
- **WHEN** the default theme sets neither a wordmark nor a logo, and alice opens the profile app
- **THEN** the top bar shows the built-in lockup, named `PicoIDP`, and no text beside it

#### Scenario: Accent in the profile app
- **WHEN** the default theme's accent is `#c64600` and alice opens the profile app in the light colour scheme
- **THEN** its primary buttons are filled with `#c64600`
