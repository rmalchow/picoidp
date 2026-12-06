## MODIFIED Requirements

### Requirement: Admin app
The admin app SHALL be served under `/admin/` on the host the layout assigns it to. A request for a regular
file of the app's build other than its entry page SHALL be answered with that file without a session. A
path whose last segment has a file extension and that names no such file SHALL be answered with 404. Any
other path under `/admin/` SHALL be answered with the app's entry page when the request carries a valid
admin session of the admin API's caller, and SHALL otherwise start the admin entry, `/admin/login` on
the same host with that path and its query as the return target, in both layouts; a session that falls short of the
sign-in setting is stepped up, or sent to the enrolment, by the authorization of that entry. Every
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
- **WHEN** `second_factors` is `[totp, passkey]`, and alice, who has a TOTP secret, enters the admin app with an idp session of `password`
- **THEN** the entry's authorization sends her to the step-up, and after her code the admin app is served

#### Scenario: No second factor yet
- **WHEN** `second_factors` is `[totp, passkey]`, and bob, who has none, enters the admin app with a valid idp session
- **THEN** the response is the page saying that the administration needs a second factor, linking to the enrolment link adding one with the entry's authorization as return target

#### Scenario: After a passwordless profile sign-in
- **WHEN** `passkey_sign_in` is on, and alice, an administrator, signed in to My profile with her security key and its PIN a minute ago
- **THEN** `/admin/` serves the admin app after the entry's redirects, without a form, whatever second factors are on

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
admin session at once by posting to `/admin/logout` on the app's own origin, in both layouts. Until the
user picks a theme the app SHALL follow the system's; a link to the profile app SHALL carry the picked
theme, and a theme carried by a link from the profile app SHALL be adopted and kept. The menu SHALL be
operable by keyboard and SHALL close on Escape and on a click outside it.

#### Scenario: Session ended elsewhere
- **WHEN** alice signs out on the base host while the admin app is open on `/admin/objects/{id}/access`, and then reloads that view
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
- **THEN** the admin session ends without a confirmation page, and the idp session stays

#### Scenario: Theme carried to the profile app
- **WHEN** an administrator who picked the dark theme follows "My profile" to `https://www.idp.acmealias.org/profile/`
- **THEN** the profile app shows and keeps the dark theme

#### Scenario: Escape closes the menu
- **WHEN** the menu is open and the administrator presses Escape
- **THEN** the menu closes and the focus returns to the menu button

#### Scenario: Entry without a session
- **WHEN** the admin app is sent to `/admin/login`, comes back, and its next read is again answered with 401 within 15 seconds
- **THEN** the browser stays on the page, which says that the administration could not be entered

### Requirement: Attribute display
An object's attributes SHALL be shown in the same layout whether viewed or edited: every field SHALL keep
its place, its label and a box of the same height, a value that is not being edited shown in a faintly
outlined box. Fields SHALL be grouped under headings. A boolean the form can edit SHALL be shown as a
toggle, shown disabled while not editing with its value still told apart; a state the form never edits SHALL be shown as a status pill in
both modes, giving its reason as a tooltip where one is known. A disabled control, anywhere in the app,
SHALL be shown faded in text and outline, apart both from an enabled control and from a value shown
read-only. A list of values SHALL be shown one value per row beside its label; editing SHALL offer
removing each row and SHALL end the list with a row adding a value. A user's attributes SHALL be grouped
under Identity and Account. Whether a user has a second factor SHALL be shown as a mark beside the user's
name and in the user's Sign-in section, each also showing whether the user has TOTP and how many
passkeys. The Sign-in section SHALL show one row each for the email (whether it is verified and, while
the code window is open, until when), the password (set or none), the second factors, and, for a user
without a password, sending a sign-in, each row carrying its action. A user whose email is not verified SHALL carry an "Unverified" mark beside
its name and beside its email; the app SHALL offer no way to mark an email verified.

#### Scenario: Nothing moves on edit
- **WHEN** an administrator holding `write` on alice chooses to edit her attributes
- **THEN** the headings Identity and Account, the labels and their order and places are those shown before

#### Scenario: Editable boolean as toggle
- **WHEN** an administrator opens the disabled user alice without editing
- **THEN** Enabled is shown as a switched-off toggle that cannot be operated until editing starts

#### Scenario: Disabled control
- **WHEN** an administrator chooses "Last week" in the audit log
- **THEN** the From and To days are shown faded as disabled, unlike the enabled range select beside them and unlike the outlined values of an object's attributes

#### Scenario: State as pill
- **WHEN** an administrator opens or edits the disabled user alice
- **THEN** Active is shown as an "Inactive" pill whose tooltip says disabled, never as a toggle

#### Scenario: Second factor shown
- **WHEN** an administrator opens nina, who has enrolled an authenticator app
- **THEN** nina's name carries a 2FA mark and her Sign-in section states that a second factor is enrolled

#### Scenario: Factors told apart
- **WHEN** an administrator opens walter, who has an authenticator app and two passkeys
- **THEN** his name carries the marks 2FA, TOTP and Passkey ×2, and his Sign-in section names an authenticator app and 2 passkeys

#### Scenario: Unverified email
- **WHEN** an administrator holding `write` on dave, whose email is not verified, opens and edits dave
- **THEN** dave's name and his email carry an "Unverified" mark, and nothing offers to mark the email verified

#### Scenario: Verified email
- **WHEN** an administrator opens alice, whose email is verified
- **THEN** no "Unverified" mark is shown

#### Scenario: Value list row by row
- **WHEN** an administrator edits the client `wiki` with two redirect URIs
- **THEN** each URI is its own row with its own removal, followed by a row adding a URI
