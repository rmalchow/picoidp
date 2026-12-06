## MODIFIED Requirements

### Requirement: Passkey management
`POST /api/me/mfa/passkeys/options` SHALL answer registration options for the caller, excluding the
caller's existing passkeys, with a sealed state bound to the caller's session and valid for five minutes.
`POST /api/me/mfa/passkeys` with a name, that state and the browser's answer SHALL register the passkey
and return it, with the recovery codes when a set was issued; an answer that fails verification SHALL be
refused with 400 `passkey_failed`. `PATCH /api/me/mfa/passkeys/{id}` SHALL rename and `DELETE
/api/me/mfa/passkeys/{id}` SHALL remove a passkey of the caller's, and SHALL leave another user's passkey
unchanged. The app SHALL run the registration through the browser's credential API and SHALL not offer it
where the browser lacks that API.

#### Scenario: Garbage answer
- **WHEN** alice posts a registration whose credential is not a valid WebAuthn answer to the state's challenge
- **THEN** it is refused with 400 `passkey_failed` and no passkey is stored

#### Scenario: Foreign passkey
- **WHEN** alice deletes `/api/me/mfa/passkeys/{id}` with the id of bob's passkey
- **THEN** bob's passkey is unchanged

#### Scenario: Whatever the sign-in setting
- **WHEN** `passkey_sign_in` is off and alice registers a security key that answers without user verification
- **THEN** the passkey is registered
