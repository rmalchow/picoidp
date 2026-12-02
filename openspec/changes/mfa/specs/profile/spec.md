## ADDED Requirements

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
factor while the caller has none SHALL end every other session of the caller.

#### Scenario: Old session
- **WHEN** alice, whose session authenticated two hours ago, deletes her TOTP secret
- **THEN** the request is refused with 403 `reauth_required` and the secret remains

#### Scenario: First factor ends other sessions
- **WHEN** alice, signed in on two devices with her password, sets up TOTP on one of them
- **THEN** her session on the other device no longer exists and the session she used remains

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
caller's existing passkeys, with a sealed state bound to the caller's session and valid for five minutes.
`POST /api/me/mfa/passkeys` with a name, that state and the browser's answer SHALL register the passkey and
return it, with the recovery codes when a set was issued; an answer that fails verification SHALL be
refused with 400 `passkey_failed`. `PATCH /api/me/mfa/passkeys/{id}` SHALL rename and
`DELETE /api/me/mfa/passkeys/{id}` SHALL remove a passkey of the caller's, and SHALL leave another user's
passkey unchanged. The app SHALL run the registration through the browser's credential API and SHALL not
offer it where the browser lacks that API.

#### Scenario: Garbage answer
- **WHEN** alice posts a registration whose credential is not a valid WebAuthn answer to the state's challenge
- **THEN** it is refused with 400 `passkey_failed` and no passkey is stored

#### Scenario: Foreign passkey
- **WHEN** alice deletes `/api/me/mfa/passkeys/{id}` with the id of bob's passkey
- **THEN** bob's passkey is unchanged

### Requirement: Recovery codes over the API
`POST /api/me/mfa/recovery-codes` SHALL issue a new set of recovery codes for the caller, replacing the
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy and to download them.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten
