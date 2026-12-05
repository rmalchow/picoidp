## MODIFIED Requirements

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
