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
or else `PicoIDP`, or else the built-in logo; beside it the wordmark as text only when the theme sets one,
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
- **THEN** the top bar shows the built-in logo, named `PicoIDP`, and no text beside it

#### Scenario: Accent in the profile app
- **WHEN** the default theme's accent is `#c64600` and alice opens the profile app in the light colour scheme
- **THEN** its primary buttons are filled with `#c64600`

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the browser's session for My profile,
identified by the session cookie alone, and SHALL answer 401 without a valid one; the browser's sessions
for other applications SHALL NOT be used. It SHALL accept a valid session
whose stored factor kinds meet My profile's effective requirement, the server's sign-in setting, and
SHALL answer 401 to any other, without ending it. It SHALL enrol no factor and SHALL change no password. Responses SHALL be JSON with
`Cache-Control: no-store`; errors of the defined endpoints SHALL carry a machine-readable code and, for a refused value, the field
name. A request with a method other than GET, HEAD or OPTIONS SHALL be refused with 403 when the browser
marks it as cross-origin. A request body SHALL be accepted only with the content type the endpoint
declares, and refused with 415 otherwise; a JSON body with an unknown field SHALL be refused. A JSON body
SHALL be at most 64 KiB, read no further, and a larger one SHALL be refused with 413; an image body SHALL
be bounded by its own rules.

#### Scenario: No session
- **WHEN** `GET /api/me` arrives without a session cookie
- **THEN** the response is 401 with a JSON error

#### Scenario: Session of another application
- **WHEN** `GET /api/me` arrives from a browser holding only a valid session for the admin app
- **THEN** the response is 401 with a JSON error

#### Scenario: Cross-site write
- **WHEN** `PATCH /api/me` arrives with a valid session cookie and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and nothing changes

#### Scenario: Form post
- **WHEN** `PATCH /api/me` arrives with `Content-Type: application/x-www-form-urlencoded`
- **THEN** it is refused with 415 and the profile is unchanged

#### Scenario: Oversized JSON body
- **WHEN** `PATCH /api/me` arrives with a JSON body of 100 KiB
- **THEN** it is refused with 413 and the profile is unchanged

#### Scenario: No password change
- **WHEN** alice posts her current and a new password to `POST /api/me/password`
- **THEN** the request is not answered with success and her password is unchanged

#### Scenario: No enrolment
- **WHEN** alice posts to `POST /api/me/mfa/totp` or `POST /api/me/mfa/passkeys/options`
- **THEN** the request is not answered with success and nothing is stored

#### Scenario: Nothing required
- **WHEN** no second factor is required and bob, who has only a password, signs in at `/login?return=/profile/security`
- **THEN** his session is accepted by `GET /api/me/mfa`

#### Scenario: Short of the setting
- **WHEN** bob holds a session of `password` made while no second factor was required, and `second_factor_required` is then switched on
- **THEN** `GET /api/me/mfa` is answered with 401, his session still exists, and the app sends him to `/login` with the current path as return target

### Requirement: Own sessions
`GET /api/me/sessions` SHALL list the caller's sessions, for every application, each with id, its
application (`app`: `profile`, `admin`, or the client's client id; and `app_name`, the application's
display name), authentication time, last use, client address and user agent, marking the current one
(My profile's in this browser) and every one held by the requesting browser. `DELETE
/api/me/sessions/{id}` SHALL end that session when it is the caller's, revoking every sign-in made in
it, an admin session included, and SHALL leave another user's session unchanged. Ending the current
session SHALL clear the session cookie when the browser then holds no valid session. The Security
section SHALL list the sessions under the heading "Sign-ins", each named by its application, with its
browser and operating system in words rather than the raw user agent, those of this browser marked
"This browser".

#### Scenario: Foreign session id
- **WHEN** alice deletes `/api/me/sessions/{id}` with the id of bob's session
- **THEN** bob's session is unchanged

#### Scenario: Ending the current session
- **WHEN** alice, whose browser holds only her session for My profile, deletes her current session
- **THEN** the session no longer exists and the response clears the session cookie

#### Scenario: One entry per application
- **WHEN** alice's browser holds her sessions for My profile, the admin app and wiki, and she opens Security
- **THEN** "Sign-ins" lists three entries named "My profile", "Administration" and wiki's name, each marked "This browser"

#### Scenario: Ending an application's session
- **WHEN** alice ends the entry for wiki, whose session holds a refresh token of wiki made with `offline_access`
- **THEN** her session for wiki has ended, wiki's next refresh is refused with `invalid_grant`, and her session for My profile is valid

#### Scenario: Readable browser
- **WHEN** a session's user agent is `Mozilla/5.0 (X11; Linux x86_64; rv:161.0) Gecko/20100101 Firefox/161.0`
- **THEN** the Security section shows it as `Firefox 161 on Linux`

### Requirement: Removal after a recent proof
Removing a TOTP secret or a passkey and issuing recovery codes over the self-service API SHALL be refused
with 403 and the code `proof_required` unless the caller's session proved a factor the user holds (a TOTP
code, a passkey, or a recovery code followed by a `confirm` code), or enrolled one, within the last 5
minutes. The app SHALL then offer "Confirm it's you", a link to `/login?enrol=proof` returning to
`/profile/security`. A removal SHALL end every other session of the caller, those of this browser for
other applications and the admin sessions made from them included, every application sign-in of the
caller made with `offline_access`, and the caller's mail codes, SHALL keep the current session, and
SHALL mail the caller that the sign-in settings changed;
removing the last second factor SHALL also delete the recovery codes.

#### Scenario: No proof
- **WHEN** alice, signed in with her password alone, deletes her TOTP secret
- **THEN** the request is refused with 403 `proof_required` and the secret remains

#### Scenario: Proof too old
- **WHEN** alice's session proved her authenticator's code six minutes ago and she removes a passkey
- **THEN** the request is refused with 403 `proof_required`

#### Scenario: Removal ends other sessions
- **WHEN** alice, signed in on two devices, removes a passkey on one of them four minutes after proving her authenticator's code there
- **THEN** the passkey is gone, her session on the other device no longer exists, the session she used remains, and she is mailed that her sign-in settings changed

#### Scenario: Removal ends the browser's other applications
- **WHEN** alice, whose browser also holds her session for the admin app, removes her authenticator app in My profile with a recent proof
- **THEN** her session for the admin app and her admin session have ended, and her session for My profile remains

#### Scenario: Removal ends offline sign-ins
- **WHEN** alice, signed in to `wiki` with `offline_access`, removes her TOTP secret with a recent proof
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Confirm it's you
- **WHEN** alice's removal is refused with `proof_required`
- **THEN** Security offers "Confirm it's you" linking to `/login?enrol=proof&return=%2Fprofile%2Fsecurity`

