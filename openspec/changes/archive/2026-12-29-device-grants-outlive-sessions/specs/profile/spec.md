## MODIFIED Requirements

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

## ADDED Requirements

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
