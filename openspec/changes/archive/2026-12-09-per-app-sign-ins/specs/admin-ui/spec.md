## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
admin session of the admin API's caller, and SHALL otherwise start the admin entry, `/admin/login` on
the same host with that path and its query as the return target, in both layouts; a session that falls short of the
admin app's effective requirement is stepped up, or sent to the enrolment, by the authorization of that entry. Every
response of the app SHALL carry the headers the profile app's responses carry. One build of the app
SHALL serve both layouts: every URL the app requests or links to on its own host SHALL be
host-relative, and its only absolute link SHALL be the profile app's URL as the admin API returns it.

#### Scenario: Deep link while signed out
- **WHEN** `IDP_ADMIN_URL` is unset and `GET /admin/objects/{id}/access` arrives without an admin session
- **THEN** the response redirects to `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Deep link on the admin host
- **WHEN** `IDP_ADMIN_URL` is set and `GET /admin/objects/{id}/access` arrives on the admin host without an admin session
- **THEN** the response redirects to the admin host's `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Signed in
- **WHEN** a request for `/admin/objects/{id}/access` carries a valid admin session of the admin API's caller
- **THEN** the response is the app's entry page with `Cache-Control: no-store`

#### Scenario: Stale asset
- **WHEN** `GET /admin/chunk-AAAAAAAA.js` names no file of the build
- **THEN** the response is 404

#### Scenario: Same build, both layouts
- **WHEN** the same release image runs once with `IDP_ADMIN_URL` unset and once with it set
- **THEN** the admin app works at `<base URL>/admin/` in the first and at `<admin URL>/admin/` in the second

#### Scenario: Second factor to be entered
- **WHEN** the server requires no second factor, and alice, who has a TOTP secret, enters the admin app while her browser holds a session for My profile only
- **THEN** the entry's authorization sends her to the sign-in page, which asks her password and her code, and the admin app is then served

#### Scenario: No second factor yet
- **WHEN** `second_factor_methods` is `[totp, passkey]`, and bob, who has none, enters the admin app while his browser holds no session for it
- **THEN** after his password the sign-in asks him to add an authenticator app or a passkey, and only then is the admin app served

#### Scenario: After a passwordless sign-in
- **WHEN** `passkey_first_factor` is on, `admin_refuse_passkey_alone` is off, and alice, an administrator, signed in for the admin app with her security key and its PIN a minute ago and holds no admin session
- **THEN** `/admin/` serves the admin app after the entry's redirects, without a form, whatever second-factor methods are on

#### Scenario: Signed in to My profile only
- **WHEN** alice signed in to My profile a minute ago and her browser holds no session for the admin app
- **THEN** `/admin/` leads, after the entry's redirects, to the sign-in page

#### Scenario: Deep link keeps its query
- **WHEN** `GET /admin/audit?from=2026-12-01` arrives without an admin session
- **THEN** the response redirects to `/admin/login` with the return target `/admin/audit?from=2026-12-01`

### Requirement: Admin app session handling
When the admin API answers a read with 401, the app SHALL send the browser to `/admin/login` on its own
origin with the current path as the return target, but not twice within 15 seconds: then it SHALL
instead say that the administration could not be entered and offer to try again. When it answers a write with 401, the app SHALL
keep the page and anything entered in it, and SHALL show a notice that the administration session has
ended with a link that enters the administration again in a new tab; the notice SHALL go once a later
request succeeds. The top bar SHALL show the caller's avatar and display name as one button that opens
a menu offering, in this order, "My profile" linking to the profile app, a switch to the other colour
theme labelled by the theme it switches to, and, set apart and last, "Sign out", which SHALL end the
admin session and the admin app's session at once by posting to `/admin/logout` on the app's own
origin, in both layouts, and land on the sign-in page. Until the
user picks a theme the app SHALL follow the system's; a link to the profile app SHALL carry the picked
theme, and a theme carried by a link from the profile app SHALL be adopted and kept. The menu SHALL be
operable by keyboard and SHALL close on Escape and on a click outside it.

#### Scenario: Session ended elsewhere
- **WHEN** alice ends her session for the admin app in My profile while the admin app is open on `/admin/objects/{id}/access`, and then reloads that view
- **THEN** the browser is sent to `/admin/login?return=/admin/objects/{id}/access`

#### Scenario: Unsaved form kept
- **WHEN** alice's admin session ended an hour ago and she saves an edited display name
- **THEN** the page and her edit stay, a notice offers to enter the administration again in a new tab, and saving again after that succeeds and removes the notice

#### Scenario: Profile link on a separate host
- **WHEN** the admin app runs on `https://admin.idp.acmealias.org` with `IDP_BASE_URL` `https://www.idp.acmealias.org`
- **THEN** the menu's "My profile" links to `https://www.idp.acmealias.org/profile/`

#### Scenario: Theme switch named by its target
- **WHEN** an administrator who has not picked a theme, on a system in light mode, opens the menu and chooses "Dark mode"
- **THEN** the app turns dark, keeps dark on the next visit, and the menu then offers "Light mode"

#### Scenario: One-click sign-out
- **WHEN** an administrator chooses "Sign out" in the menu, on one host or on an admin host of its own
- **THEN** the admin session and the session for the admin app end without a confirmation page, the browser lands on the sign-in page whose return target is the admin app's authorization request, and the session for My profile stays

#### Scenario: Theme carried to the profile app
- **WHEN** an administrator who picked the dark theme follows "My profile" to `https://www.idp.acmealias.org/profile/`
- **THEN** the profile app shows and keeps the dark theme

#### Scenario: Escape closes the menu
- **WHEN** the menu is open and the administrator presses Escape
- **THEN** the menu closes and the focus returns to the menu button

#### Scenario: Entry without a session
- **WHEN** the admin app is sent to `/admin/login`, comes back, and its next read is again answered with 401 within 15 seconds
- **THEN** the browser stays on the page, which says that the administration could not be entered

