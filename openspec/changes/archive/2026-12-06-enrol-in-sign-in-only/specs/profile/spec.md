## MODIFIED Requirements

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a password, whether the caller has a TOTP secret
and since when, the caller's passkeys with id, name, creation, last use and whether it ever answered with
user verification, the number of the caller's unused recovery codes, the sign-in setting's effective
`second_factors` and `passkey_sign_in`, and, while the session's proof is recent, until when it is. The Security section
SHALL list what the caller holds, one line each with a chip naming what it counts as: the password
(`set` or `not set`), the authenticator app (`second factor`), each passkey (`two factors` when it ever
answered with user verification, `second factor` otherwise, with the advice to give it a PIN to sign in
with it alone while `passkey_sign_in` is on) and the recovery codes (how many are left). "Change password"
SHALL be a link to the sign-in flow's enrolment link `password` returning to `/profile/security`. The
section SHALL NOT offer adding or replacing a second factor: second factors are added where a sign-in
asks for one. The section SHALL offer removing
the TOTP secret and each passkey, renaming passkeys and issuing new recovery codes. Removing the caller's last
factor of the methods switched on, while a second factor of those is required, SHALL show, at the
confirmation, the line "Your next sign-in to an application asks you to add one."

#### Scenario: Nothing set up
- **WHEN** bob, who has only a password, requests `GET /api/me/mfa`
- **THEN** the response names his password as set, no TOTP secret, no passkeys and zero recovery codes

#### Scenario: Chips
- **WHEN** alice has an authenticator app, a passkey `MacBook` that answered with its fingerprint and a security key `YubiKey 5` only ever touched, and `passkey_sign_in` is on
- **THEN** Security shows `second factor` for the app, `two factors` for `MacBook`, and `second factor` for `YubiKey 5` with "To sign in with this key alone, give it a PIN."

#### Scenario: Links into the flow
- **WHEN** alice presses "Change password" in Security
- **THEN** the browser opens `/login?enrol=password&return=%2Fprofile%2Fsecurity`

#### Scenario: Removing the last factor that counts
- **WHEN** `second_factors` is `[totp, passkey]` and alice, whose only second factor is her authenticator app, asks to remove it
- **THEN** the confirmation says "Your next sign-in to an application asks you to add one."

#### Scenario: Nothing to add
- **WHEN** `second_factors` is `[totp, passkey]` and bob, who has only a password, or alice, who has an authenticator app, opens Security
- **THEN** no "Add an authenticator app", "Add a passkey" or "Replace" is offered

### Requirement: Recovery codes over the API
`POST /api/me/mfa/recovery-codes` SHALL issue a new set of recovery codes for the caller, replacing the
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`. It
SHALL need a recent proof and SHALL end the caller's other sessions as a removal does. The Security
section SHALL list the sessions anew after a removal or a new set.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy them, one per line, and to download
them, and SHALL let them be closed only once the box "Yes, I stored these safely" is ticked.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set with a recent proof
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten

#### Scenario: Closing the new set
- **WHEN** alice's new set is shown in Security
- **THEN** "I have saved them" is disabled until she ticks "Yes, I stored these safely"
