# profile Specification

## Purpose
"My profile" for a signed-in user: the Angular profile app at /profile and the self-service /api/me API behind it, covering the user's own profile, avatar, password and sessions.
## Requirements
### Requirement: Profile app
The profile app SHALL be served under `/profile/`. A request for a regular file of the app's build other
than its entry page SHALL be answered with that file without a session. A path whose last segment has a
file extension and that names no such file SHALL be answered with 404. Any other path under `/profile/`,
including the entry page's own file name and directories of the build, SHALL be answered with the app's
entry page when the browser holds a valid session for My profile, and SHALL redirect to `/login` with that path as the
return target otherwise; directory listings SHALL NOT be served. The app SHALL offer exactly four sections, each under its own path, in this order: My
apps (`/profile/apps`, the default, listing the user's applications), Groups (`/profile/groups`), Profile
(`/profile/profile`) and Security (`/profile/security`), each starting with one page headline naming it, in
the same style in every section, above the section's cards. It SHALL contain no administration functions. Its primary colour SHALL
follow the default theme's accent as the admin app's does. The top bar SHALL show the default theme's brand
as the sign-in pages' top bar shows a theme's: always a logo, the theme's, its text alternative the wordmark
or else `PicoIDP`, or else the built-in logo; beside it the wordmark as text only when the theme sets one,
hidden on a narrow window; in the dark colour scheme a theme's logo on a light plate. The top bar SHALL show the
user's avatar and display name as one button that opens a menu offering, in this order, "Administration"
linking to the profile's `admin_url` and carrying the picked theme, only when the profile carries one, a
switch to the other colour theme labelled by the theme it switches to, and, set apart and last, "Sign
out", which ends the session for My profile and lands on the sign-in page; the top bar SHALL hold no other link to the admin app. Before
that button the top bar SHALL show the language menu (platform, App languages), storing a choice through
`PATCH /api/me`. When the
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

#### Scenario: Four sections
- **WHEN** alice opens the profile app
- **THEN** its tabs are My apps, Groups, Profile and Security, in that order

#### Scenario: One headline per section
- **WHEN** alice opens each of the four sections in turn
- **THEN** each starts with its name as the page headline, in the same size, weight and position

#### Scenario: Language chosen in My profile
- **WHEN** alice, reading My profile in English, chooses "Deutsch" in the top bar's language menu
- **THEN** the sections, menus and buttons turn German without a reload, and `PATCH /api/me` carries `{"language":"de"}`

### Requirement: Profile app responses
Every response of the profile app SHALL carry `X-Content-Type-Options: nosniff`, `Referrer-Policy:
no-referrer` and a Content-Security-Policy that allows scripts, fonts and connections only from the idp
itself, images from the idp itself and from `data:` and `blob:` URLs, and no plugins; the app SHALL NOT be
framed (`frame-ancestors 'none'`).
The entry page SHALL be sent with `Cache-Control: no-store`; files whose name carries a content hash SHALL
be cacheable for a year as immutable. Scripts and stylesheets SHALL be sent compressed when the request
accepts gzip.

#### Scenario: Entry page
- **WHEN** a signed-in user loads `/profile/apps`
- **THEN** the response carries `Cache-Control: no-store` and a Content-Security-Policy containing `frame-ancestors 'none'`

#### Scenario: Compressed script
- **WHEN** a hashed script of the profile app is requested with `Accept-Encoding: gzip, br`
- **THEN** the response carries `Content-Encoding: gzip`, `Vary: Accept-Encoding` and `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Compression refused
- **WHEN** the same script is requested with `Accept-Encoding: gzip;q=0`
- **THEN** the response is the script uncompressed

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the browser's session for My profile,
identified by the session cookie alone, and SHALL answer 401 without a valid one; the browser's sessions
for other applications SHALL NOT be used. It SHALL accept a valid session
whose stored factor kinds meet My profile's effective requirement, the server's sign-in setting, and
SHALL answer 401 to any other, without ending it. It SHALL change no password. Responses SHALL be JSON with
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

#### Scenario: Nothing required
- **WHEN** no second factor is required and bob, who has only a password, signs in at `/login?return=/profile/security`
- **THEN** his session is accepted by `GET /api/me/mfa`

#### Scenario: Short of the setting
- **WHEN** bob holds a session of `password` made while no second factor was required, and `second_factor_required` is then switched on
- **THEN** `GET /api/me/mfa` is answered with 401, his session still exists, and the app sends him to `/login` with the current path as return target

### Requirement: Own profile
`GET /api/me` SHALL return the caller's id, username, email, whether the email is verified, display name, given name, family name, the
URL of their avatar or none, the list of fields the caller may change, the server's version, `brand`: the default
theme's wordmark (empty when unset), the URL of its logo (none without one), its accent (`#rrggbb`, lower case,
empty when unset) and the URL of its background image (none without one, and none when the theme has a background
preset), and `language`, the app's language for the requesting browser (platform, App languages); that list SHALL NOT
contain the email. It SHALL also return
`admin_url`, the absolute URL of the admin app, when the caller holds at least one ACL entry through any of
their principals, and SHALL omit it otherwise. `PATCH /api/me` SHALL apply the
fields it carries under the self-service rule of access-control: an update containing any field the caller
may not change SHALL be refused with 403 as a whole. An update that would change the caller's email
SHALL be refused that way whatever the caller holds, naming the field. Values SHALL be validated by the directory's rules, a
refused value named by field, a uniqueness conflict answered with 409. A successful update SHALL be
recorded with the caller as actor and SHALL return the updated profile. A username SHALL be changed only by an actor holding `admin` on the user, the user's own
included; any other update that changes it SHALL be refused with 403 as a whole, and `username` SHALL NOT be in the list
of fields a caller without that right may change. `PATCH /api/me` SHALL also accept `language`,
the caller's language, which needs no permission: an offered language SHALL be stored as the user's
language (authentication, Language of a user) and kept as the browser's pick as a pick on a page is
(authentication, Language picker), and the response's `language` SHALL be it; any other value SHALL be
refused with 422 naming `language` (Language field of the account API).

#### Scenario: Own names
- **WHEN** `alice`, holding no entry, patches her display name to `Alice Smith`
- **THEN** the response is her profile with display name `Alice Smith`, and a `user.update` event names `alice` as actor

#### Scenario: Username with write only
- **WHEN** `alice`, holding `write` on herself and no `admin`, patches her username
- **THEN** the request is refused with 403, the username is unchanged, and `GET /api/me` does not list `username` among her changeable fields

#### Scenario: Email without write
- **WHEN** `alice`, holding no entry, patches her display name and email in one request
- **THEN** the request is refused with 403 and neither field changes

#### Scenario: Verification state
- **WHEN** `dave`, whose email is not verified, requests `GET /api/me`
- **THEN** the response gives his email as not verified, and a `PATCH /api/me` naming the verification state is refused and changes nothing

#### Scenario: Email with write
- **WHEN** `alice` holds `write` on herself and patches her email
- **THEN** the request is refused with 403 naming `email`, the email is unchanged, and `GET /api/me` lists neither `username` nor `email` among her changeable fields

#### Scenario: Unchanged email sent back
- **WHEN** `alice`, holding no entry, patches her display name together with her current username and email
- **THEN** the display name changes

#### Scenario: Administrator
- **WHEN** `IDP_ADMIN_URL` is unset, `IDP_BASE_URL` is `https://www.idp.acmealias.org`, and carol's group holds `read` on a folder
- **THEN** carol's `GET /api/me` carries `admin_url` `https://www.idp.acmealias.org/admin/`

#### Scenario: No entries
- **WHEN** `alice`'s principals hold no ACL entry
- **THEN** her `GET /api/me` carries no `admin_url`

#### Scenario: Version
- **WHEN** the server was built as `v0.2.1` and alice requests `GET /api/me`
- **THEN** the response carries `version` `v0.2.1`

#### Scenario: Brand
- **WHEN** the default theme has the wordmark `ACME` and a logo, and alice requests `GET /api/me`
- **THEN** the response carries `brand` with `wordmark` `ACME` and a `logo_url` under `/theme/default/logo` with a version parameter

#### Scenario: Brand accent and background
- **WHEN** the default theme has the accent `#0b5cad` and a background image, and alice requests `GET /api/me`
- **THEN** `brand` carries `accent` `#0b5cad` and a `background_url` under `/theme/default/background` with a version parameter

#### Scenario: Brand without a background image
- **WHEN** the default theme has a background preset and no background image, and alice requests `GET /api/me`
- **THEN** `brand` carries `background_url` `null`

#### Scenario: Own language
- **WHEN** alice, holding no entry, patches `{"language":"de"}` from a browser sending `Accept-Language: en`
- **THEN** the response is her profile with `language` `de`, her language is `de`, her update time is unchanged, no event is recorded, and the response sets `__Host-idp_lang=de`

#### Scenario: Browser's own language chosen
- **WHEN** alice patches `{"language":"en"}` from a browser sending `Accept-Language: en` and holding `__Host-idp_lang=de`
- **THEN** her language is `en` and the response deletes `__Host-idp_lang`

#### Scenario: Language of the browser, not the account
- **WHEN** alice, whose language is `de`, requests `GET /api/me` from a browser without a pick sending `Accept-Language: en`
- **THEN** the response carries `language` `en`

#### Scenario: Unoffered language
- **WHEN** alice patches `{"language":"xx"}`
- **THEN** the request is refused with 422 naming `language`, and her language is unchanged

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

### Requirement: Own sessions
`GET /api/me/sessions` SHALL list the caller's sessions, for every application, each with id, its
application (`app`: `profile`, `admin`, or the client's client id; and `app_name`, the application's
display name), authentication time, last use, client address and user agent, marking the current one
(My profile's in this browser) and every one held by the requesting browser. `DELETE
/api/me/sessions/{id}` SHALL end that session when it is the caller's, revoking every sign-in made in it, an admin session included, except device sign-ins with `offline_access`, which SHALL stay, and SHALL leave another user's session unchanged. Ending the current
session SHALL clear the session cookie when the browser then holds no valid session, and the app SHALL
then go to `/login` with `noresume=1`, so that a remembered sign-in is offered but not resumed. The
Security section SHALL list the sessions under the heading "Sign-ins", each named by its application,
with its browser and operating system in words rather than the raw user agent, those of this browser
marked "This browser".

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

#### Scenario: Ending the current session while remembered
- **WHEN** alice, remembered, ends her current session in Security
- **THEN** the app goes to `/login` with `noresume=1`, which shows her card and does not resume

#### Scenario: Ending a session keeps a device sign-in
- **WHEN** alice ends the entry for `kubectl`, in whose session she allowed `kubectl`'s device authorization for `openid offline_access`
- **THEN** her session for `kubectl` has ended, and `kubectl`'s next refresh succeeds

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a password, whether the caller has a TOTP secret, since when and its last use, the caller's passkeys with id, name, creation, last use and whether it ever answered with
user verification, the number of the caller's unused recovery codes, the sign-in setting's effective
`second_factor_required`, `second_factor_methods`, `mail_fallback` and `passkey_first_factor`, and, while the session's proof is recent, until when it is. The Security section
SHALL list what the caller holds, one line each with a chip naming what it counts as and, for the authenticator app and each passkey, its
last use or, while unused, when it was added: the password
(`set` or `not set`), the authenticator app (`second factor`), each passkey (`two factors` when it ever
answered with user verification, `second factor` otherwise, with the advice to give it a PIN to sign in
with it alone while `passkey_first_factor` is on) and the recovery codes (how many are left). "Change password"
SHALL be a link to the sign-in flow's enrolment link `password` returning to `/profile/security`. The
section SHALL offer adding an authenticator app while the caller has none and a passkey, each while its
method is among the server's `second_factor_methods`, removing the TOTP secret and each passkey, and
issuing new recovery codes, each in a form opened in place under what it concerns. A new set of recovery
codes SHALL be shown where the recovery codes are listed. Removing the caller's last
factor of the server's `second_factor_methods`, while the server requires a second factor, SHALL show,
at the confirmation, the line "Your next sign-in to an application asks you to add one."

#### Scenario: Nothing set up
- **WHEN** bob, who has only a password, requests `GET /api/me/mfa`
- **THEN** the response names his password as set, no TOTP secret, no passkeys and zero recovery codes

#### Scenario: Chips
- **WHEN** alice has an authenticator app, a passkey `MacBook` that answered with its fingerprint and a security key `YubiKey 5` only ever touched, and `passkey_first_factor` is on
- **THEN** Security shows `second factor` for the app, `two factors` for `MacBook`, and `second factor` for `YubiKey 5` with "To sign in with this key alone, give it a PIN."

#### Scenario: Authenticator app's last use
- **WHEN** alice, who added her authenticator app on 2026-12-01, last signed in with it on 2026-12-10
- **THEN** Security shows the app as used on 2026-12-10, and before her first use with it as added on 2026-12-01

#### Scenario: Links into the flow
- **WHEN** alice presses "Change password" in Security
- **THEN** the browser opens `/login?enrol=password&return=%2Fprofile%2Fsecurity`

#### Scenario: Removing the last factor that counts
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, whose only second factor is her authenticator app, asks to remove it
- **THEN** the confirmation says "Your next sign-in to an application asks you to add one."

#### Scenario: What can be added
- **WHEN** `second_factor_methods` is `[totp, passkey]` and alice, who has an authenticator app, opens Security
- **THEN** adding a passkey is offered and adding an authenticator app is not

#### Scenario: Method switched off
- **WHEN** `second_factor_methods` is `[passkey]` and bob, who has only a password, opens Security
- **THEN** adding a passkey is offered and adding an authenticator app is not

### Requirement: Passkey management
`PATCH /api/me/mfa/passkeys/{id}` SHALL rename and `DELETE /api/me/mfa/passkeys/{id}` SHALL remove a
passkey of the caller's, and SHALL leave another user's passkey unchanged. `DELETE /api/me/mfa/totp` SHALL
remove the caller's TOTP secret. Renaming SHALL need no proof.

#### Scenario: Foreign passkey
- **WHEN** alice, with a recent proof, deletes `/api/me/mfa/passkeys/{id}` with the id of bob's passkey
- **THEN** bob's passkey is unchanged

#### Scenario: Renaming allowed
- **WHEN** alice, whose session proved no held factor, renames a passkey
- **THEN** the name changes

### Requirement: Recovery codes over the API
`POST /api/me/mfa/recovery-codes` SHALL issue a new set of recovery codes for the caller, replacing the
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`. It
SHALL need a recent proof and SHALL end the caller's other sessions as a removal does. The Security
section SHALL list the sessions anew after a removal or a new set.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy them, one per line, and to download
them, and SHALL let them be closed only once the box "I have saved the codes" is ticked.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set with a recent proof
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten

#### Scenario: Closing the new set
- **WHEN** alice's new set is shown in Security
- **THEN** "Done" is disabled until she ticks "I have saved the codes"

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
- **WHEN** alice may open `grafana`, which has an uploaded logo, and `wiki`, which has no logo while its login theme has one
- **THEN** `grafana`'s entry carries `/client-logos/{grafana}?v=…` and `wiki`'s carries no logo URL, and My apps shows the generic icon for `wiki`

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
The profile app SHALL show the user's username and email as text, never as inputs, each with a hint that only an
administrator changes it, and SHALL show whether the email is verified, read-only.

#### Scenario: Editing names
- **WHEN** `alice`, holding `write` on herself, opens the Profile section and starts editing
- **THEN** her username and her email are text, each with the hint "Only an administrator can change this."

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
The profile app's Profile section SHALL be one card below the page headline "Profile" that shows the user's picture,
or their initials when there is none, beside the names and the read-only fields, and above them where
the section is too narrow for both. It SHALL have one edit mode, offered to every user, entered by an
Edit action in the card's header and left by Save or Cancel in its place. The picture SHALL be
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
- **WHEN** `alice`, holding `admin` on herself, changes her username to one `bob` holds and chooses a new picture, and clicks Save
- **THEN** the username is refused with 409, no avatar request is sent, and the section stays in edit mode with the new picture still shown

#### Scenario: Nothing to edit but the picture
- **WHEN** a user whose changeable fields are none opens the Profile section
- **THEN** the Edit action is offered, and in edit mode only the picture can be changed

### Requirement: Attributions link
Every section of the profile app SHALL end with a footer holding in this order "PicoIDP" followed by the
server's version, a link "Documentation" to
`/docs/`, a link "GitHub" with the GitHub mark to the project's public repository opening in a new
browsing context without opener or referrer, and a link "Attributions" to `/attributions`.
The footer SHALL sit at the bottom of the window when the content is shorter than the window, and
after the content, at least a fixed gap below it, when the content is longer; it SHALL never cover
content.

#### Scenario: Footer in My apps
- **WHEN** alice opens `/profile/apps` on a server whose version is `v0.2.1`
- **THEN** the section ends with "PicoIDP v0.2.1", "Documentation" linking `/docs/`, "GitHub" linking `https://github.com/rmalchow/picoidp`, and "Attributions" linking `/attributions`

#### Scenario: Short section
- **WHEN** alice opens a section whose content is shorter than the window
- **THEN** the footer sits at the bottom of the window, not directly under the content

### Requirement: Removal after a recent proof
Removing a TOTP secret or a passkey and issuing recovery codes over the self-service API SHALL be refused
with 403 and the code `proof_required` unless the caller's session proved a factor the user holds (a TOTP
code, a passkey, or a recovery code followed by a `confirm` code), or enrolled one, within the last 5
minutes, or proved one in My profile within them. The app SHALL ask for that proof in place, as the
requirement on the proof in My profile says, before the action. A removal SHALL end every other session of the caller, those of this browser for
other applications and the admin sessions made from them included, the caller's remembered sign-ins
except the one this browser holds, every application sign-in of the
caller made with `offline_access`, and the caller's mail codes, SHALL keep the current session and this
browser's remembered sign-in, and
SHALL mail the caller that the sign-in settings changed;
removing the last second factor SHALL also delete the recovery codes.

The inline "Confirm it's you" SHALL show, beside its title, a decorative mark naming the proof it asks for: a phone for the authenticator app's code, an envelope for a mailed code, a fingerprint for a passkey.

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
- **WHEN** alice, whose session proved no factor within 5 minutes, asks to remove a passkey in Security
- **THEN** the form under the passkey asks for her proof before the removal, and no sign-in page opens

#### Scenario: Removal forgets the other browsers
- **WHEN** alice, remembered on her laptop and her phone, removes a passkey in My profile on her laptop with a recent proof
- **THEN** her phone's remembered sign-in has ended and her laptop's is still valid

#### Scenario: Proof mark in the inline form
- **WHEN** alice, holding an authenticator app, and carol, holding no second factor, start a removal or an addition without a recent proof
- **THEN** alice's "Confirm it's you" has a phone beside it and carol's an envelope

### Requirement: Remembered sign-ins in My profile
`GET /api/me/remembered` SHALL list the caller's remembered sign-ins, each with id, when it was made,
last resumed and ends, client address and user agent, marking the one the requesting browser holds.
`DELETE /api/me/remembered/{id}` SHALL end that remembered sign-in when it is the caller's and SHALL
leave another user's unchanged; ending the one the requesting browser holds SHALL also end the caller's
sessions in this browser and clear the cookies as forgetting on the sign-in page does, SHALL be
audited as forgotten in My profile, and the app SHALL then go to `/login` with `noresume=1`. The Security section SHALL list the remembered sign-ins under
"Sign-ins", before the sessions, each named "Remembered" with its browser and operating system in words
and when it ends, the requesting browser's marked "This browser" and offering "Forget this browser",
every other offering "Forget".

#### Scenario: Listed
- **WHEN** alice is remembered on her laptop's Firefox and on her phone's Safari, and opens Security on the laptop
- **THEN** "Sign-ins" begins with two entries named "Remembered", `Firefox 161 on Linux` marked "This browser" with "Forget this browser", and `Safari 19 on iOS` with "Forget"

#### Scenario: Forget another browser
- **WHEN** alice chooses "Forget" on her phone's entry
- **THEN** her phone's remembered sign-in has ended, and her laptop's remembered sign-in and her sessions on the laptop are valid

#### Scenario: Forget this browser
- **WHEN** alice chooses "Forget this browser" on her laptop
- **THEN** her laptop's remembered sign-in and her sessions in that browser, My profile's included, have ended, both cookies are cleared, and the app goes to the sign-in page, which shows no remembered account

#### Scenario: Foreign remembered sign-in
- **WHEN** alice deletes `/api/me/remembered/{id}` with the id of bob's remembered sign-in
- **THEN** bob's remembered sign-in is unchanged

### Requirement: Allowed applications
`GET /api/me/consents` SHALL list the caller's stored consents to clients that ask for consent, each
with the client's object id, client id, name and, when it has a logo, logo URL, the consented scopes
and when they last grew, ordered by name. `DELETE /api/me/consents/{id}`, `{id}` being the client's
object id as listed, SHALL withdraw the caller's consent to that client and, in the same transaction,
revoke every sign-in of the caller to that client, leaving the caller's sessions unchanged; it SHALL be
answered with 404 when the caller holds no listed consent to that client, and SHALL leave every other
user's consent unchanged. The Security section SHALL list the consents under "Allowed apps", each with
its logo or the generic application icon, its name, one icon per consented scope except `openid`,
named to assistive technology as the consent page's rows, the date, and "Revoke", which asks for
confirmation; it SHALL say when there is none.

#### Scenario: Listed
- **WHEN** alice allowed `notes` `openid profile email offline_access` and opens Security
- **THEN** "Allowed apps" lists `Notes` with the icons for Name, Email and Stay signed in, the date, and "Revoke"

#### Scenario: Revoked
- **WHEN** alice holds a consent to `notes`, a refresh token of `notes` and a session for `notes`, and confirms "Revoke" for `notes`
- **THEN** her consent is gone, `notes`'s next refresh is refused with `invalid_grant`, her session for `notes` is valid, and her next authorization for `notes` shows the consent page

#### Scenario: Implicit client not listed
- **WHEN** alice holds a consent to `notes` and `notes` is switched to implicit
- **THEN** `GET /api/me/consents` does not list `notes`, and `DELETE /api/me/consents/{notes}` is answered with 404

#### Scenario: Another user's consent
- **WHEN** alice deletes `/api/me/consents/{notes}` while only bob holds a consent to `notes`
- **THEN** the response is 404 and bob's consent is unchanged

#### Scenario: None
- **WHEN** bob, who has allowed no application, opens Security
- **THEN** "Allowed apps" says that there is none

### Requirement: Proof in My profile
`POST /api/me/proof` SHALL record a proof of the caller's session, setting the time the session last
proved a factor to now and changing nothing else, when it carries one of: a correct TOTP code of the
caller's; a passkey answer of one of the caller's passkeys to request options from
`POST /api/me/proof/passkey`, which SHALL be bound to the session and refused with 409
`no_second_factor` for a caller without a passkey; or, only for a caller holding no second factor, the
`confirm` code `POST /api/me/proof/mail` mailed to the caller's address for this session, under the
mail code's rules, entered as on the code step in two fields of four; a TOTP code SHALL be entered,
here and when adding an authenticator app, in six boxes of one digit as on the sign-in pages; code fields SHALL
show the sign-in pages' placeholders. A recovery code SHALL NOT be a proof here. A caller holding a second factor SHALL be
refused the mailed code with 409 `has_second_factor`. A wrong proof SHALL be answered with 400
`wrong_code`, throttled, counted and audited as the second-factor step (a mailed code as the code step).
A proof SHALL answer until when it counts and, for a mailed code, a mail proof: a token sealed for the
session and its user, valid as long as the proof. The app SHALL start the proof with the factor the action
does not concern when the caller holds both kinds, otherwise with the factor held, and with a mailed code
for a caller holding none; it SHALL offer switching to the other held factor.

#### Scenario: The other factor first
- **WHEN** alice, holding an authenticator app and a passkey, asks to remove her authenticator app without a recent proof
- **THEN** the form asks for her passkey and offers "Use your authenticator app instead"

#### Scenario: Authenticator code in six boxes
- **WHEN** alice's form asks for her authenticator code and she types `4`, `8`, `2`
- **THEN** the code is taken in six boxes of one digit, each typed digit moves the focus to the next box, and a whole code autofilled into the first box fills all six

#### Scenario: Mailed code for a user holding nothing
- **WHEN** bob, holding no second factor and no recent proof, asks to add an authenticator app
- **THEN** a `confirm` code is mailed to him, and once he enters it his session counts as recently proved and the answer carries a mail proof

#### Scenario: No mailed code with a factor
- **WHEN** alice, holding an authenticator app, posts to `POST /api/me/proof/mail`
- **THEN** the response is 409 `has_second_factor` and no mail is sent

#### Scenario: Recovery code refused
- **WHEN** alice posts one of her recovery codes to `POST /api/me/proof`
- **THEN** the response is 400 `wrong_code` and the code is not used up

### Requirement: Adding a second factor in My profile
`POST /api/me/mfa/totp/setup` SHALL return a new authenticator key (the key, its `otpauth` URI and a QR
code) with a state sealed for the caller's session, storing nothing; `POST /api/me/mfa/totp` SHALL
store it once a code is correct for it. `POST /api/me/mfa/passkeys/setup` SHALL return registration
options with a state sealed for the session, asking user verification where My profile's requirement
does; `POST /api/me/mfa/passkeys` SHALL verify the answer and store the passkey under the name given.
A set-up SHALL be refused with 403 `proof_required` without a recent proof, the sign-in's included, and,
for a caller holding no second factor, without the mail proof of the caller's session, which it SHALL
take as `{"mail_proof": …}` (a sign-in with the password alone SHALL NOT add a first factor in My
profile); it SHALL be refused with 409 `method_off` while its method is not among the server's `second_factor_methods`; an
authenticator app SHALL be refused with 409 `totp_exists` while the caller has one. A state SHALL be
accepted only for the session it was sealed for and within its lifetime, refused with 409 `expired`
otherwise; a wrong code SHALL be answered with 400 `wrong_code`. Adding SHALL end the caller's other
sessions, remembered sign-ins and mail codes as adding a factor in the sign-in does, SHALL mail the
caller that the sign-in settings changed, SHALL count as a proof of the session, and for the caller's
first second factor SHALL issue and return a set of recovery codes.

#### Scenario: First factor
- **WHEN** bob, who holds no second factor, proves a mailed code, sets up an authenticator app with the answer's mail proof and posts a correct code
- **THEN** the secret is stored, the response carries ten recovery codes, his other sessions have ended and he is mailed

#### Scenario: First factor right after a password sign-in
- **WHEN** bob, who just signed in with his password and holds no second factor, posts to `POST /api/me/mfa/totp/setup` or `POST /api/me/mfa/passkeys/setup` without a mail proof
- **THEN** the response is 403 `proof_required`, nothing is stored, and the app asks for a code mailed to him

#### Scenario: Mail proof of another session
- **WHEN** a mail proof made for bob's session is posted with a set-up from carol's session
- **THEN** the response is 403 `proof_required`

#### Scenario: State of another session
- **WHEN** a set-up state made for alice's session is posted with a correct code from another session
- **THEN** the response is 409 `expired` and nothing is stored

#### Scenario: Second authenticator
- **WHEN** alice, who has an authenticator app, posts to `POST /api/me/mfa/totp/setup`
- **THEN** the response is 409 `totp_exists`

### Requirement: Own groups
`GET /api/me/groups` SHALL list, by name and paged by the listing cursor, the groups the caller is a current
member of, each with its name, description, the folders above it from the root folder (id and name), the
membership's expiry and the caller's open request for it, if any, and `q` SHALL keep those it matches as the
admin search matches.
`GET /api/me/groups/available` SHALL list, by name and paged by the listing cursor, the groups the caller
holds `read` on and is not a current member of, each with its name, description, the folders above it from
the root folder and the caller's open request for it, if any, and `q` SHALL keep those it matches as the
admin search matches. Neither SHALL carry anything else about a group. `POST
/api/me/groups/{id}/request` SHALL make the caller's `join` or `extend` request for the group under the
directory's rules, answering 404 for a group that does not exist or that the caller neither reads nor is a
current member of, 409 when the directory refuses it, and 422 naming `reason` for a refused reason. `DELETE
/api/me/groups/{id}/request` SHALL withdraw the caller's open request for the group, answering 404 when there
is none. The Groups section SHALL show the two lists as sub-tabs directly below its headline, "Your groups"
(the default) and "Available groups", each under its own path, each a list as the admin app's object lists:
a search field whose text is kept in the URL, numbered pages with a page size, 10 at first, the range shown
and the total, and an empty state that offers to clear a search. Each group SHALL be shown as the admin app's list
chip of a group: its icon, its name, the folders above it as plain text, and its description or a "no
description" placeholder. "Your groups" SHALL mark a membership's expiry and offer "Request extension" for a
membership with an expiry; "Available groups" SHALL offer "Apply" on each. These actions and "Withdraw" SHALL
be icons, named by their tooltip, faint until the row is hovered or focused. Both SHALL take an optional reason in a row below the group
before sending, and a group with an open request SHALL show that it was requested and offer to withdraw it
instead.

#### Scenario: Your groups
- **WHEN** alice is a member of `engineering`, and of `wiki-editors` until 2027-01-31, and her membership in `oncall` expired yesterday
- **THEN** "Your groups" lists `engineering` and `wiki-editors`, marks `wiki-editors` "Expires 2027-01-31", and offers "Request extension" on `wiki-editors` only

#### Scenario: Group shown as a chip
- **WHEN** alice is a member of `oncall` in the folder `teams` below the root folder, described "Pager rotation"
- **THEN** its row shows the group icon, `oncall`, "Directory › teams" and "Pager rotation"

#### Scenario: Folders of a group read through membership
- **WHEN** alice's principals hold no entry and she is a member of the group `board` in the root folder
- **THEN** `GET /api/me/groups` lists `board` with the root folder as its path

#### Scenario: Your groups paged and searched
- **WHEN** alice is a member of 30 groups and opens `/profile/groups/mine?q=eng`
- **THEN** `GET /api/me/groups?q=eng&limit=10` is sent, and the list shows the first 10 of the groups it answers and their total

#### Scenario: Sub-tabs
- **WHEN** alice opens `/profile/groups`
- **THEN** she lands on "Your groups" at `/profile/groups/mine`, and "Available groups" is the other sub-tab, at `/profile/groups/available`

#### Scenario: Nothing matches
- **WHEN** alice searches "Available groups" for `zz` and no group matches
- **THEN** the list says "No group matches “zz”." and offers "Clear search"

#### Scenario: Available through a folder
- **WHEN** the folder `staff` holds a recursive `read` on `teams`, which holds the groups `oncall` and `finance`, and alice in `staff/engineering` is a member of `oncall`
- **THEN** "Available groups" lists `finance` and not `oncall`

#### Scenario: Unreadable group not offered
- **WHEN** alice holds nothing on the group `board`
- **THEN** "Available groups" does not list `board`, and `POST /api/me/groups/{board}/request` is answered with 404

#### Scenario: Apply with a reason
- **WHEN** alice chooses "Apply" on `finance`, types "Quarter-end help" and sends
- **THEN** `finance` shows that it was requested and offers to withdraw it

#### Scenario: Withdrawn
- **WHEN** alice withdraws her request for `finance`
- **THEN** her request no longer exists, a `membership.request.withdraw` event names her, and `finance` offers "Apply" again

#### Scenario: Reason too long
- **WHEN** alice applies to `finance` with a reason of 201 characters
- **THEN** the response is 422 naming `reason` and nothing is stored

#### Scenario: Extension of a membership without expiry
- **WHEN** alice requests an extension of her membership in `engineering`, which has no expiry
- **THEN** the response is 409 and nothing is stored

#### Scenario: Extension without read on the group
- **WHEN** alice, holding nothing on `wiki-editors`, is its member until 2027-01-31 and requests an extension
- **THEN** her request is stored

### Requirement: Language field of the account API
`PATCH /api/me` SHALL accept `language` as the name of the caller's language, and no other name for it. A refused
value SHALL be refused with 422 naming `language`, and the language SHALL be unchanged.

#### Scenario: Language
- **WHEN** alice, holding no entry, patches `{"language":"de"}`
- **THEN** her language is `de` and the response is her profile with `language` `de`

#### Scenario: Refused
- **WHEN** alice patches `{"language":"xx"}`
- **THEN** the request is refused with 422 naming `language`, and her language is unchanged

### Requirement: Own device sign-ins
`GET /api/me/device-sign-ins` SHALL list the caller's sign-ins made by the device grant with
`offline_access` whose device code has been exchanged and which have not ended, each with a reference that
is not the sign-in's id, the client's client id and name, the time it was allowed, the time of its last
use (the exchange or the last refresh) and the time it ends, newest first. `DELETE
/api/me/device-sign-ins/{ref}` SHALL revoke that sign-in when it is the caller's and SHALL change nothing
and answer the same for any other reference. The time of last use SHALL be written only by a token request
of the client. The Security section SHALL list them under the heading "Device sign-ins", each named by its
application with the three times and an action to end it, and SHALL show neither heading nor list when
there is none.

#### Scenario: Listed after the session ended
- **WHEN** alice allowed `kubectl` for `openid offline_access`, `kubectl` exchanged the code and refreshed an hour ago, and alice has since signed out of every session and signed in again
- **THEN** "Device sign-ins" lists one entry named by `kubectl`'s name, last used an hour ago

#### Scenario: Ending a device sign-in
- **WHEN** alice ends that entry
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`, and her sessions are unchanged

#### Scenario: Foreign reference
- **WHEN** alice deletes `/api/me/device-sign-ins/{ref}` with the reference of bob's device sign-in
- **THEN** bob's sign-in is unchanged, and the response is the same as for her own

#### Scenario: Other sign-ins are not listed
- **WHEN** alice holds a sign-in of `wiki` made by the authorization code grant with `offline_access`, a device sign-in of `tv` without it, and a pending device authorization of `kubectl`
- **THEN** the list is empty

