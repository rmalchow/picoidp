## MODIFIED Requirements

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the request's session, identified by the
session cookie alone, and SHALL answer 401 without a valid session. It SHALL accept a valid session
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

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a password, whether the caller has a TOTP secret
and since when, the caller's passkeys with id, name, creation, last use and whether it ever answered with
user verification, the number of the caller's unused recovery codes, the sign-in setting's effective
`second_factor_required`, `second_factor_methods`, `mail_fallback` and `passkey_first_factor`, and, while the session's proof is recent, until when it is. The Security section
SHALL list what the caller holds, one line each with a chip naming what it counts as: the password
(`set` or `not set`), the authenticator app (`second factor`), each passkey (`two factors` when it ever
answered with user verification, `second factor` otherwise, with the advice to give it a PIN to sign in
with it alone while `passkey_first_factor` is on) and the recovery codes (how many are left). "Change password"
SHALL be a link to the sign-in flow's enrolment link `password` returning to `/profile/security`. The
section SHALL NOT offer adding or replacing a second factor: second factors are added where a sign-in
asks for one. The section SHALL offer removing
the TOTP secret and each passkey, renaming passkeys and issuing new recovery codes. Removing the caller's last
factor of the server's `second_factor_methods`, while the server requires a second factor, SHALL show,
at the confirmation, the line "Your next sign-in to an application asks you to add one."

#### Scenario: Nothing set up
- **WHEN** bob, who has only a password, requests `GET /api/me/mfa`
- **THEN** the response names his password as set, no TOTP secret, no passkeys and zero recovery codes

#### Scenario: Chips
- **WHEN** alice has an authenticator app, a passkey `MacBook` that answered with its fingerprint and a security key `YubiKey 5` only ever touched, and `passkey_first_factor` is on
- **THEN** Security shows `second factor` for the app, `two factors` for `MacBook`, and `second factor` for `YubiKey 5` with "To sign in with this key alone, give it a PIN."

#### Scenario: Links into the flow
- **WHEN** alice presses "Change password" in Security
- **THEN** the browser opens `/login?enrol=password&return=%2Fprofile%2Fsecurity`

#### Scenario: Removing the last factor that counts
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, whose only second factor is her authenticator app, asks to remove it
- **THEN** the confirmation says "Your next sign-in to an application asks you to add one."

#### Scenario: Nothing to add
- **WHEN** `second_factor_methods` is `[totp, passkey]` and bob, who has only a password, or alice, who has an authenticator app, opens Security
- **THEN** no "Add an authenticator app", "Add a passkey" or "Replace" is offered
