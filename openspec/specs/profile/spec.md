# profile Specification

## Purpose
"My profile" for a signed-in user: the Angular profile app at /profile and the self-service /api/me API behind it, covering the user's own profile, avatar, password and sessions.
## Requirements
### Requirement: Profile app
The profile app SHALL be served under `/profile/`. A request for a regular file of the app's build other
than its entry page SHALL be answered with that file without a session. A path whose last segment has a
file extension and that names no such file SHALL be answered with 404. Any other path under `/profile/`,
including the entry page's own file name and directories of the build, SHALL be answered with the app's
entry page when the request carries a valid session, and SHALL redirect to `/login` with that path as the
return target otherwise; directory listings SHALL NOT be served. The app SHALL offer exactly three sections, each under its own path: My
apps (`/profile/apps`, the default, listing the user's applications), Profile (`/profile/profile`) and
Security (`/profile/security`). It SHALL contain no administration functions. The top bar SHALL show the
user's avatar and display name as one button that opens a menu offering, in this order, "Administration"
linking to the profile's `admin_url` and carrying the picked theme, only when the profile carries one, a
switch to the other colour theme labelled by the theme it switches to, and, set apart and last, "Sign
out"; the top bar SHALL hold no other link to the admin app. When the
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
- **WHEN** `GET /profile/security` arrives with a valid session cookie
- **THEN** the response is the app's entry page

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

### Requirement: Profile app responses
Every response of the profile app SHALL carry `X-Content-Type-Options: nosniff`, `Referrer-Policy:
no-referrer` and a Content-Security-Policy that allows scripts, fonts and connections only from the idp
itself, images from the idp itself and from `data:` and `blob:` URLs, and no plugins; the app SHALL NOT be
framed (`frame-ancestors 'none'`).
The entry page SHALL be sent with `Cache-Control: no-store`; files whose name carries a content hash SHALL
be cacheable for a year as immutable.

#### Scenario: Entry page
- **WHEN** a signed-in user loads `/profile/apps`
- **THEN** the response carries `Cache-Control: no-store` and a Content-Security-Policy containing `frame-ancestors 'none'`

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the request's session, identified by the
session cookie alone, and SHALL answer 401 without a valid session. Responses SHALL be JSON with
`Cache-Control: no-store`; errors of the defined endpoints SHALL carry a machine-readable code and, for a refused value, the field
name. A request with a method other than GET, HEAD or OPTIONS SHALL be refused with 403 when the browser
marks it as cross-origin. A request body SHALL be accepted only with the content type the endpoint
declares, and refused with 415 otherwise; a JSON body with an unknown field SHALL be refused. A JSON body
SHALL be at most 64 KiB, read no further, and a larger one SHALL be refused with 413; an image body SHALL
be bounded by its own rules.

#### Scenario: No session
- **WHEN** `GET /api/me` arrives without a session cookie
- **THEN** the response is 401 with a JSON error

#### Scenario: Cross-site write
- **WHEN** `PATCH /api/me` arrives with a valid session cookie and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and nothing changes

#### Scenario: Form post
- **WHEN** `POST /api/me/password` arrives with `Content-Type: application/x-www-form-urlencoded`
- **THEN** it is refused with 415 and the password is unchanged

#### Scenario: Oversized JSON body
- **WHEN** `PATCH /api/me` arrives with a JSON body of 100 KiB
- **THEN** it is refused with 413 and the profile is unchanged

### Requirement: Own profile
`GET /api/me` SHALL return the caller's id, username, email, whether the email is verified, display name, given name, family name, the
URL of their avatar or none, and the list of fields the caller may change; that list SHALL NOT contain
the email. It SHALL also return
`admin_url`, the absolute URL of the admin app, when the caller holds at least one ACL entry through any of
their principals, and SHALL omit it otherwise. `PATCH /api/me` SHALL apply the
fields it carries under the self-service rule of access-control: an update containing any field the caller
may not change SHALL be refused with 403 as a whole. An update that would change the caller's email
SHALL be refused that way whatever the caller holds, naming the field. Values SHALL be validated by the directory's rules, a
refused value named by field, a uniqueness conflict answered with 409. A successful update SHALL be
recorded with the caller as actor and SHALL return the updated profile.

#### Scenario: Own names
- **WHEN** `alice`, holding no entry, patches her display name to `Alice Smith`
- **THEN** the response is her profile with display name `Alice Smith`, and a `user.update` event names `alice` as actor

#### Scenario: Email without write
- **WHEN** `alice`, holding no entry, patches her display name and email in one request
- **THEN** the request is refused with 403 and neither field changes

#### Scenario: Verification state
- **WHEN** `dave`, whose email is not verified, requests `GET /api/me`
- **THEN** the response gives his email as not verified, and a `PATCH /api/me` naming the verification state is refused and changes nothing

#### Scenario: Email with write
- **WHEN** `alice` holds `write` on herself and patches her email
- **THEN** the request is refused with 403 naming `email`, the email is unchanged, and `GET /api/me` lists `username` but not `email` among her changeable fields

#### Scenario: Unchanged email sent back
- **WHEN** `alice`, holding no entry, patches her display name together with her current username and email
- **THEN** the display name changes

#### Scenario: Administrator
- **WHEN** `IDP_ADMIN_URL` is unset, `IDP_BASE_URL` is `https://www.idp.acmealias.org`, and carol's group holds `read` on a folder
- **THEN** carol's `GET /api/me` carries `admin_url` `https://www.idp.acmealias.org/admin/`

#### Scenario: No entries
- **WHEN** `alice`'s principals hold no ACL entry
- **THEN** her `GET /api/me` carries no `admin_url`

### Requirement: Own avatar
`PUT /api/me/avatar` SHALL take an image as the request body, declared by its content type, and store it as
the caller's avatar under the directory's avatar rules; a body over the size limit SHALL be refused with
413, an image the rules refuse with 422. `DELETE /api/me/avatar` SHALL remove the caller's avatar. Neither
SHALL need an ACL entry.

#### Scenario: Upload
- **WHEN** `alice` puts a 256×256 PNG to `/api/me/avatar`
- **THEN** `GET /api/me` returns an avatar URL and that URL serves a PNG

#### Scenario: Declared type ignored
- **WHEN** `alice` puts a JPEG declared as `image/png`
- **THEN** her avatar URL serves it as `image/jpeg`

#### Scenario: Not an image
- **WHEN** `alice` puts an HTML document declared as `image/png`
- **THEN** it is refused with 422 and her avatar is unchanged

### Requirement: Avatar URL
`GET /avatars/{user-id}` SHALL serve the user's avatar without authentication, with its stored content
type, an entity tag, `Cache-Control: no-cache`, `X-Content-Type-Options: nosniff`, a Content-Security-Policy
that allows nothing and sandboxes the response, and a cross-origin resource policy allowing other sites to
embed it. A user without avatar, a user who is not active and an unknown id SHALL all be answered with
404. The path of a user's
avatar SHALL NOT change when the image changes, and a query string SHALL NOT change the response.

#### Scenario: Revalidation
- **WHEN** the avatar is requested again with `If-None-Match` carrying its current entity tag
- **THEN** the response is 304 without a body

#### Scenario: No avatar
- **WHEN** `GET /avatars/{id}` names a user without avatar
- **THEN** the response is 404, as for an id that names no user

#### Scenario: Disabled user
- **WHEN** `GET /avatars/{id}` names a disabled user who has an avatar
- **THEN** the response is 404

### Requirement: Password change
`POST /api/me/password` SHALL change the caller's password. It SHALL require the current password, which
SHALL be checked through the sign-in throttle; a wrong current password SHALL be refused with a distinct
error code and change nothing. A current password over 1024 characters SHALL be such a wrong one,
refused without the stored password being read. A new password SHALL obey the password rules. A change SHALL end every other
session of the caller and every application sign-in of the caller made with `offline_access`, including
those made in the current session, invalidate any pending reset link, and keep the current session.

#### Scenario: Wrong current password
- **WHEN** alice posts a password change with a wrong current password
- **THEN** the change is refused and her password and sessions are unchanged

#### Scenario: Password changed
- **WHEN** alice changes her password while she has two other sessions
- **THEN** the other two sessions end and the current one stays

#### Scenario: Throttled
- **WHEN** alice posts a sixth password change within one second of her fifth wrong current password
- **THEN** it is refused with 429 and a `Retry-After` header

#### Scenario: Over-long current password
- **WHEN** alice posts a password change with a current password of 2000 characters
- **THEN** it is refused as a wrong current password, counted by the throttle, and her password is unchanged

### Requirement: Own sessions
`GET /api/me/sessions` SHALL list the caller's sessions with id, authentication time, last use, client
address and user agent, marking the current one. `DELETE /api/me/sessions/{id}` SHALL end that session when
it is the caller's, and SHALL leave another user's session unchanged. Ending the current session SHALL
clear the session cookie. The app SHALL show each session's browser and operating system in words rather
than the raw user agent.

#### Scenario: Foreign session id
- **WHEN** alice deletes `/api/me/sessions/{id}` with the id of bob's session
- **THEN** bob's session is unchanged

#### Scenario: Ending the current session
- **WHEN** alice deletes her current session
- **THEN** the session no longer exists and the response clears the session cookie

#### Scenario: Readable browser
- **WHEN** a session's user agent is `Mozilla/5.0 (X11; Linux x86_64; rv:161.0) Gecko/20100101 Firefox/161.0`
- **THEN** the Security section shows it as `Firefox 161 on Linux`

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a TOTP secret and since when, the caller's passkeys
with id, name, creation and last use, and the number of the caller's unused recovery codes. The Security
section SHALL show the same and offer setting up and removing TOTP, adding, renaming and removing
passkeys, and issuing new recovery codes.

#### Scenario: Nothing set up
- **WHEN** a user without second factors requests `GET /api/me/mfa`
- **THEN** the response names no TOTP secret, no passkeys and zero recovery codes

### Requirement: Recent authentication
Setting up or removing a TOTP secret, registering or removing a passkey and issuing recovery codes SHALL be
refused with 403 and the code `reauth_required` unless the caller's session authenticated within the last
15 minutes. The app SHALL then offer to sign in again, returning to `/profile/security`. Adding a second
factor while the caller has none SHALL end every other session of the caller and every application
sign-in of the caller made with `offline_access`, including those made in the current session.

#### Scenario: Old session
- **WHEN** alice, whose session authenticated two hours ago, deletes her TOTP secret
- **THEN** the request is refused with 403 `reauth_required` and the secret remains

#### Scenario: First factor ends other sessions
- **WHEN** alice, signed in on two devices with her password, sets up TOTP on one of them
- **THEN** her session on the other device no longer exists and the session she used remains

#### Scenario: First factor ends offline sign-ins
- **WHEN** alice, signed in to `wiki` with `offline_access` from her current session, sets up TOTP in that session
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Renaming allowed
- **WHEN** alice, whose session authenticated two hours ago, renames a passkey
- **THEN** the name changes

### Requirement: TOTP set-up
`POST /api/me/mfa/totp` SHALL answer a new secret as base32 text, as an `otpauth://` URI and as a QR code
image, with a sealed state bound to the caller's session and valid for five minutes, and SHALL store
nothing. `POST /api/me/mfa/totp/confirm` with that state and a code SHALL store the secret when the code is
correct for it, return the recovery codes when a set was issued, and refuse a wrong code with 400
`wrong_code`. Both SHALL be refused with 409 while the caller has a TOTP secret. `DELETE /api/me/mfa/totp`
SHALL remove the caller's secret.

#### Scenario: First factor
- **WHEN** alice, without second factors, confirms a new TOTP secret with a correct code
- **THEN** the secret is stored and the response carries ten recovery codes

#### Scenario: State from another session
- **WHEN** a state issued to one of alice's sessions is confirmed from another of her sessions
- **THEN** it is refused and nothing is stored

### Requirement: Passkey management
`POST /api/me/mfa/passkeys/options` SHALL answer registration options for the caller, excluding the
caller's existing passkeys, with a sealed state bound to the caller's session and valid for five minutes,
and SHALL be refused with 409 `passkeys_off` where the default sign-in policy accepts no kind of passkey
answer in any use. `POST /api/me/mfa/passkeys` with a name, that state and the browser's answer SHALL
register the passkey and return it, with the recovery codes when a set was issued; an answer that fails
verification or that the default's passkey uses do not accept SHALL be refused with 400
`passkey_failed`. `PATCH /api/me/mfa/passkeys/{id}` SHALL rename and `DELETE /api/me/mfa/passkeys/{id}`
SHALL remove a passkey of the caller's, and SHALL leave another user's passkey unchanged. The app SHALL
run the registration through the browser's credential API and SHALL not offer it where the browser
lacks that API; on `passkeys_off` it SHALL say that passkeys are turned off and SHALL keep the caller's
existing passkeys listed and removable.

#### Scenario: Garbage answer
- **WHEN** alice posts a registration whose credential is not a valid WebAuthn answer to the state's challenge
- **THEN** it is refused with 400 `passkey_failed` and no passkey is stored

#### Scenario: Foreign passkey
- **WHEN** alice deletes `/api/me/mfa/passkeys/{id}` with the id of bob's passkey
- **THEN** bob's passkey is unchanged

#### Scenario: Passkeys turned off
- **WHEN** the default sets every passkey use to `none` and alice asks for registration options
- **THEN** the response is 409 `passkeys_off`, and My profile says that passkeys are turned off and still lists her passkeys

### Requirement: Recovery codes over the API
`POST /api/me/mfa/recovery-codes` SHALL issue a new set of recovery codes for the caller, replacing the
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy and to download them.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten

### Requirement: My applications
`GET /api/me/applications` SHALL list the clients that have a launch URL and that the client gate admits
the caller to, each with its client id, name and launch URL and, when the client has a logo, its logo
URL, ordered by name. A client's login theme SHALL NOT supply its logo. The My apps section SHALL show
each of them as a tile linking to its launch URL, opening a new tab, with its logo, or a generic application
icon when it has none, its name and its launch URL's host, laid out and behaving as the admin Overview's
My applications, and an empty state when there is none. With more than 6 applications the section SHALL offer a filter
field narrowing the loaded list in the browser to the applications whose name or launch URL contains the
typed text, ignoring case, SHALL show a one-line "No applications match" in the list's place when none
does, and SHALL clear the field on Escape. The key "/" SHALL focus that field, unless the focus is in a
text field, select or editable element, a modifier other than Shift is held or a dialog or pop-up menu is open; elsewhere
in the profile app it SHALL do nothing.

#### Scenario: Gate applied
- **WHEN** the client `wiki` lists the group `wiki-editors`, the client `grafana` lists the root folder, both have a launch URL, and alice is not in `wiki-editors`
- **THEN** alice's list contains `grafana` and not `wiki`

#### Scenario: No launch URL
- **WHEN** the client `backup-job` lists the root folder and has no launch URL
- **THEN** no user's list contains `backup-job`

#### Scenario: Follows a move
- **WHEN** the client `wiki` has a launch URL and lists the folder `staff/engineering`, and alice is moved there from `staff/sales`
- **THEN** alice's list contains `wiki`

#### Scenario: Client logo, not theme logo
- **WHEN** alice may open `grafana`, which has the built-in logo `grafana`, and `wiki`, which has no logo while its login theme has one
- **THEN** `grafana`'s entry carries `/static/app-logos/grafana.svg` and `wiki`'s carries no logo URL, and My apps shows the generic icon for `wiki`

#### Scenario: Filtered by URL
- **WHEN** alice may open 8 applications and types `media.EXAMPLE` into the My apps filter, while only `jellyfin` has a launch URL on `media.example.org`
- **THEN** My apps lists only `jellyfin`

#### Scenario: Nothing matches
- **WHEN** alice may open 8 applications and types `zzz` into the My apps filter
- **THEN** My apps shows "No applications match" and no application

#### Scenario: Slash focuses the filter
- **WHEN** alice, with 8 applications, presses "/" on My apps with the focus outside any field
- **THEN** the filter field takes the focus and stays empty

#### Scenario: Slash typed into a field
- **WHEN** alice presses "/" while typing in the My apps filter
- **THEN** "/" is added to the filter text

### Requirement: Email in the profile app
The profile app SHALL show the user's email as text, never as an input, with a hint that only an
administrator changes it, and SHALL show whether it is verified, read-only.

#### Scenario: Editing names
- **WHEN** `alice`, holding `write` on herself, opens the Profile section and starts editing
- **THEN** her username is an input, and her email is text with the hint "Only an administrator can change this."

#### Scenario: Viewing
- **WHEN** `alice`, holding no entry, opens the Profile section without editing
- **THEN** her email is text with the hint "Only an administrator can change this."

#### Scenario: Unverified shown
- **WHEN** `dave`, whose email is not verified, opens the Profile section
- **THEN** his email carries a "Not verified" mark and nothing offers to verify it

#### Scenario: Verified shown
- **WHEN** `alice`, whose email is verified, opens the Profile section
- **THEN** her email carries a "Verified" mark

### Requirement: Profile section
The profile app's Profile section SHALL be one section headed "Profile" that shows the user's picture,
or their initials when there is none, beside the names and the read-only fields, and above them where
the section is too narrow for both. It SHALL have one edit mode, offered to every user, entered by an
Edit action in the section header and left by Save or Cancel in its place. The picture SHALL be
changeable only in edit mode, through a drop zone that takes a dropped or chosen image and an action
that removes the picture shown. A chosen or removed picture SHALL be shown at once but sent only on
Save, after the changed names; Cancel SHALL send nothing and discard both. When a request of a Save is
refused, the requests after it SHALL NOT be sent, and the section SHALL stay in edit mode with what was
not applied still pending.

#### Scenario: Viewing
- **WHEN** `alice` opens the Profile section without editing
- **THEN** her picture is shown beside her names, with no drop zone and no remove action

#### Scenario: Picture sent on Save
- **WHEN** `alice` clicks Edit, drops a JPEG onto the drop zone and clicks Save
- **THEN** the dropped picture is shown before Save, and `PUT /api/me/avatar` is sent only on Save

#### Scenario: Cancel
- **WHEN** `alice` clicks Edit, removes her picture, changes her display name and clicks Cancel
- **THEN** no request is sent, and her picture and display name are shown unchanged

#### Scenario: Names refused
- **WHEN** `alice`, holding `write` on herself, changes her username to one `bob` holds and chooses a new picture, and clicks Save
- **THEN** the username is refused with 409, no avatar request is sent, and the section stays in edit mode with the new picture still shown

#### Scenario: Nothing to edit but the picture
- **WHEN** a user whose changeable fields are none opens the Profile section
- **THEN** the Edit action is offered, and in edit mode only the picture can be changed

### Requirement: Attributions link
Every section of the profile app SHALL end with a footer holding in this order a link "Documentation" to
`/docs/`, a link "GitHub" with the GitHub mark to the project's public repository opening in a new
browsing context without opener or referrer, and a link "Attributions" to `/attributions`.
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer in My apps
- **WHEN** alice opens `/profile/apps`
- **THEN** the section ends with "Documentation" linking `/docs/`, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions`

#### Scenario: Short section
- **WHEN** alice opens a section whose content is shorter than the window
- **THEN** the footer sits at the bottom of the window, not directly under the content

