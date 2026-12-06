## MODIFIED Requirements

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the request's session, identified by the
session cookie alone, and SHALL answer 401 without a valid session. It SHALL accept any valid session,
whatever its factor kinds. It SHALL enrol no factor and SHALL change no password. Responses SHALL be JSON with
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

#### Scenario: Short of the setting
- **WHEN** a second factor is required and bob, who has only a password, signs in at `/login?return=/profile/security`
- **THEN** his session is accepted by `GET /api/me/mfa`

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a password, whether the caller has a TOTP secret
and since when, the caller's passkeys with id, name, creation, last use and whether it ever answered with
user verification, the number of the caller's unused recovery codes, the sign-in setting's effective
`second_factors` and `passkey_sign_in`, and, while the session's proof is recent, until when it is. The Security section
SHALL list what the caller holds, one line each with a chip naming what it counts as: the password
(`set` or `not set`), the authenticator app (`second factor`), each passkey (`two factors` when it ever
answered with user verification, `second factor` otherwise, with the advice to give it a PIN to sign in
with it alone while `passkey_sign_in` is on) and the recovery codes (how many are left). "Change password",
"Add an authenticator app" (or "Replace" on the authenticator's line) and "Add a passkey" SHALL be links
to the sign-in flow's enrolment links returning to `/profile/security`, the latter two only while their
method is switched on. The section SHALL offer removing
the TOTP secret and each passkey, renaming passkeys and issuing new recovery codes. Removing the caller's last
factor of the methods switched on, while a second factor of those is required, SHALL show, at the
confirmation, the line "Your next sign-in asks you to add one."

#### Scenario: Nothing set up
- **WHEN** bob, who has only a password, requests `GET /api/me/mfa`
- **THEN** the response names his password as set, no TOTP secret, no passkeys and zero recovery codes

#### Scenario: Chips
- **WHEN** alice has an authenticator app, a passkey `MacBook` that answered with its fingerprint and a security key `YubiKey 5` only ever touched, and `passkey_sign_in` is on
- **THEN** Security shows `second factor` for the app, `two factors` for `MacBook`, and `second factor` for `YubiKey 5` with "To sign in with this key alone, give it a PIN."

#### Scenario: Links into the flow
- **WHEN** alice presses "Add a passkey" in Security
- **THEN** the browser opens `/login?enrol=passkey&return=%2Fprofile%2Fsecurity`

#### Scenario: Removing the last factor that counts
- **WHEN** `second_factors` is `[totp, passkey]` and alice, whose only second factor is her authenticator app, asks to remove it
- **THEN** the confirmation says "Your next sign-in asks you to add one."


#### Scenario: Method switched off
- **WHEN** `second_factors` is `[passkey]` and alice opens Security
- **THEN** no "Add an authenticator app" or "Replace" is offered, and "Add a passkey" is
