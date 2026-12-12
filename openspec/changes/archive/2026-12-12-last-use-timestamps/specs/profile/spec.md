## MODIFIED Requirements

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

