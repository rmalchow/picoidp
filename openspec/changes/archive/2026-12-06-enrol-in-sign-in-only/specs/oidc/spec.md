## MODIFIED Requirements

### Requirement: Sign-in policy
The idp SHALL keep one server-wide sign-in setting, with no per-client values: `second_factors`, the
second-factor methods switched on, a set of `totp` (authenticator app), `passkey` and `mail` (code by
mail), built-in `totp` and `passkey`; `passkey_sign_in`, whether passkeys can sign in on their own,
built-in false; and the sign-up fields of the `signup` capability. The password SHALL always be on as
a first factor. A sign-in SHALL store with its session and every grant made from it the kinds of
factor it checked: `password`; `totp`; `recovery` for a recovery code; `passkey` for a passkey after
the password; `passkey_alone` for a passkey alone whose answer carried user verification while
`passkey_sign_in` is on; and `mail` for a mailed second-factor code. A passkey alone without user
verification SHALL create no session, and no session or grant SHALL be stored without `password` or
`passkey_alone`. A kind SHALL count while its method is on: `totp` and `recovery` while `totp` is,
`passkey` while `passkey` is, `mail` while `mail` is. Every judgement of a sign-in SHALL compare its
stored kinds with the setting at that time and SHALL NOT read its methods: `passkey_alone` meets the
setting and `mfa` while `passkey_sign_in` is on; otherwise a sign-in without `password` meets nothing;
one with a kind that counts meets the setting and `mfa`; one with none meets the setting only while
no second factor is on, and never `mfa`. The setting SHALL govern authorizations, the built-in client
`idp-admin` and the admin app; the profile app and its API SHALL accept any valid session. A code
exchange or a refresh of a sign-in that does not meet the setting at that time SHALL be refused with
`invalid_grant` without revoking the sign-in, and introspecting the refresh token of such a sign-in
SHALL answer `{"active": false}`. Switching `passkey_sign_in` off SHALL end, in the same transaction,
every session and grant made without a password; while it is off, the binary SHALL end them at start
as well.

#### Scenario: Nothing set
- **WHEN** no sign-in setting is stored or configured
- **THEN** the authenticator app and the passkey are on as second factors, code by mail is off, and passkeys cannot sign in on their own

#### Scenario: Kinds stored
- **WHEN** alice signs in with her password alone, then with her password and an authenticator code, then with her password and her security key touched without user verification
- **THEN** the sessions' factors are `password`, `password totp` and `password passkey`

#### Scenario: Passkey alone with user verification
- **WHEN** `passkey_sign_in` is on and alice signs in with her synced passkey alone and its biometric
- **THEN** the session's factors are `passkey_alone`

#### Scenario: Only a passkey counts
- **WHEN** `second_factors` is `[passkey]`, `passkey_sign_in` is off, and alice holds a session of `password passkey`
- **THEN** her authorization for crm is answered with a code

#### Scenario: Profile short of the setting
- **WHEN** a second factor is required and bob, who has no second factor, signs in with his password at `/login?return=/profile/security`
- **THEN** bob reaches `/profile/security` without adding a second factor, Security offers none to add, and his authorization for crm afterwards links to `/login?enrol=second-factor`

#### Scenario: Refresh after a method was switched off
- **WHEN** alice signed in to crm with `offline_access` with her password and TOTP code, and `second_factors` is then set to `[passkey]`
- **THEN** crm's next refresh is refused with `invalid_grant`, and introspecting its refresh token answers `{"active": false}`

#### Scenario: Method switched on again
- **WHEN** `second_factors` of the case above is set back to `[totp, passkey]` before the refresh token expires
- **THEN** crm's next refresh with that token succeeds

#### Scenario: Recovery codes follow the authenticator app
- **WHEN** alice holds a session of `password recovery`, and `second_factors` is set to `[passkey, mail]`
- **THEN** her session no longer meets the setting

#### Scenario: Code in flight
- **WHEN** a code is issued to crm for a session of `password` while `second_factors` is empty, and `second_factors` is set to `[totp]` before the code is exchanged
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Passkey sign-in switched off
- **WHEN** alice holds a session made with her passkey alone and a refresh token of crm made in it, bob a session of his password and his passkey, and an administrator switches `passkey_sign_in` off
- **THEN** alice's session and crm's refresh token have ended, and bob's session is still valid

#### Scenario: Switched off by configuration
- **WHEN** the stored `passkey_sign_in` is on, alice holds a session made with her passkey alone, and the binary restarts with `IDP_SETTING_PASSKEY_SIGN_IN=false`
- **THEN** alice's session has ended

#### Scenario: Methods not judged
- **WHEN** alice's session's methods are `pwd hwk mfa` and its factors `password passkey`, and `second_factors` is `[totp]`
- **THEN** her session does not meet the setting

