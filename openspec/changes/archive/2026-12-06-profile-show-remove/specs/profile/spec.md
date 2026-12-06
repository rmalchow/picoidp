## MODIFIED Requirements

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the request's session, identified by the
session cookie alone, and SHALL answer 401 without a valid session. It SHALL accept any valid session,
whatever its level. It SHALL enrol no factor and SHALL change no password. Responses SHALL be JSON with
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

#### Scenario: Below the bar
- **WHEN** the bar is `second-factor` and bob, who has only a password, signs in at `/login?return=/profile/security`
- **THEN** his session is accepted by `GET /api/me/mfa`

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a password, whether the caller has a TOTP secret
and since when, the caller's passkeys with id, name, creation, last use and whether it ever answered with
user verification, the number of the caller's unused recovery codes, the sign-in setting's bar and
`passkey_sign_in`, and, while the session's proof is recent, until when it is. The Security section
SHALL list what the caller holds, one line each with a chip naming what it counts as: the password
(`set` or `not set`), the authenticator app (`second factor`), each passkey (`two factors` when it ever
answered with user verification, `second factor` otherwise, with the advice to give it a PIN to sign in
with it alone while `passkey_sign_in` is on) and the recovery codes (how many are left). "Change password",
"Add an authenticator app" (or "Replace" on the authenticator's line) and "Add a passkey" SHALL be links
to the sign-in flow's enrolment links returning to `/profile/security`. The section SHALL offer removing
the TOTP secret and each passkey, renaming passkeys and issuing new recovery codes. Removing what the bar
requires SHALL show, at the confirmation, the line "Your next sign-in asks you to add one."

#### Scenario: Nothing set up
- **WHEN** bob, who has only a password, requests `GET /api/me/mfa`
- **THEN** the response names his password as set, no TOTP secret, no passkeys and zero recovery codes

#### Scenario: Chips
- **WHEN** alice has an authenticator app, a passkey `MacBook` that answered with its fingerprint and a security key `YubiKey 5` only ever touched, and `passkey_sign_in` is on
- **THEN** Security shows `second factor` for the app, `two factors` for `MacBook`, and `second factor` for `YubiKey 5` with "To sign in with this key alone, give it a PIN."

#### Scenario: Links into the flow
- **WHEN** alice presses "Add a passkey" in Security
- **THEN** the browser opens `/login?enrol=passkey&return=%2Fprofile%2Fsecurity`

#### Scenario: Removing what the bar requires
- **WHEN** the bar is `second-factor` and alice, whose only second factor is her authenticator app, asks to remove it
- **THEN** the confirmation says "Your next sign-in asks you to add one."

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
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy and to download them.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set with a recent proof
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten

## ADDED Requirements

### Requirement: Removal after a recent proof
Removing a TOTP secret or a passkey and issuing recovery codes over the self-service API SHALL be refused
with 403 and the code `proof_required` unless the caller's session proved a factor the user holds (a TOTP
code, a passkey, or a recovery code followed by a `confirm` code), or enrolled one, within the last 5
minutes. The app SHALL then offer "Confirm it's you", a link to `/login?enrol=proof` returning to
`/profile/security`. A removal SHALL end every other session of the caller, every application sign-in of
the caller made with `offline_access`, including those made in the current session, and the caller's mail
codes, SHALL keep the current session, and SHALL mail the caller that the sign-in settings changed;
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

#### Scenario: Removal ends offline sign-ins
- **WHEN** alice, signed in to `wiki` with `offline_access` from her current session, removes her TOTP secret with a recent proof
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Confirm it's you
- **WHEN** alice's removal is refused with `proof_required`
- **THEN** Security offers "Confirm it's you" linking to `/login?enrol=proof&return=%2Fprofile%2Fsecurity`

## REMOVED Requirements

### Requirement: Password change
**Reason**: My profile no longer changes the password (rework-sign-in §4): "Change password" is the enrolment link `/login?enrol=password`, which asks the current password and every held factor first.
**Migration**: Use `/login?enrol=password&return=/profile/security`; `POST /api/me/password` is gone.

### Requirement: Recent authentication
**Reason**: Replaced by "Removal after a recent proof": a held factor proved within 5 minutes, not any sign-in within 15; adding a factor happens only in the sign-in flow.
**Migration**: The app links to `/login?enrol=proof` on `proof_required`; `reauth_required` is no longer answered.

### Requirement: TOTP set-up
**Reason**: Enrolment happens only in the sign-in flow, after every held factor (rework-sign-in §9 req. 16).
**Migration**: Use `/login?enrol=totp`; `POST /api/me/mfa/totp` and `POST /api/me/mfa/totp/confirm` are gone.
