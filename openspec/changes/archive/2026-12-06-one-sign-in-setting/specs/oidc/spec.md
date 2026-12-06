## MODIFIED Requirements

### Requirement: Sign-in policy
The idp SHALL keep one server-wide sign-in setting, with no per-client values: the bar `sign_in`, one of
`password`, `second-factor` and `passkey`, built-in `second-factor`; `passkey_sign_in`, whether passkeys
can sign in on their own, built-in false; and the sign-up fields of the `signup` capability. A sign-in's
level SHALL be the highest bar the factors it checked complete: `password` for a password;
`second-factor` for a password and a TOTP or recovery code; `passkey` for a password and any passkey, or
for a passkey alone whose answer carried user verification while `passkey_sign_in` is on; a passkey
alone without user verification SHALL complete no bar and SHALL create no session. The level SHALL be
computed when the sign-in completes and stored with the session and every grant made from it. Every
judgement of a sign-in SHALL compare its stored level with the level needed, in the order `password` <
`second-factor` < `passkey`, and SHALL NOT read its methods. The level needed SHALL be the bar, raised to
`second-factor` for an authorization request whose `acr_values` contains `mfa`. The setting SHALL govern
authorizations, the built-in client `idp-admin` and the admin app; the profile app and its API SHALL
accept any valid session. A code exchange or a refresh of a sign-in whose stored level is below the bar
at that time SHALL be refused with `invalid_grant` without revoking the sign-in, and introspecting the
refresh token of such a sign-in SHALL answer `{"active": false}`. Switching `passkey_sign_in` off SHALL
end, in the same transaction, every session and grant made without a password; while it is off, the
binary SHALL end them at start as well.

#### Scenario: Nothing set
- **WHEN** no sign-in setting is stored or configured
- **THEN** the bar is `second-factor` and passkeys cannot sign in on their own

#### Scenario: Levels
- **WHEN** alice signs in with her password alone, then with her password and an authenticator code, then with her password and her security key touched without user verification
- **THEN** the sessions' levels are `password`, `second-factor` and `passkey`

#### Scenario: Passkey alone with user verification
- **WHEN** `passkey_sign_in` is on and alice signs in with her synced passkey alone and its biometric
- **THEN** the session's level is `passkey`

#### Scenario: Passkey bar without passkey sign-in
- **WHEN** the bar is `passkey`, `passkey_sign_in` is off, and alice holds a session of her password and her passkey
- **THEN** her authorization for crm is answered with a code

#### Scenario: Profile below the bar
- **WHEN** the bar is `second-factor` and bob, who has no second factor, signs in with his password at `/login?return=/profile/security`
- **THEN** bob reaches `/profile/security` and can enrol a second factor

#### Scenario: Refresh after the bar was raised
- **WHEN** alice signed in to crm with `offline_access` at the level `second-factor`, and the bar is then set to `passkey`
- **THEN** crm's next refresh is refused with `invalid_grant`, and introspecting its refresh token answers `{"active": false}`

#### Scenario: Bar lowered again
- **WHEN** the bar of the case above is set back to `second-factor` before the refresh token expires
- **THEN** crm's next refresh with that token succeeds

#### Scenario: Code in flight
- **WHEN** a code is issued to crm for a session at the level `password` while the bar is `password`, and the bar is set to `second-factor` before the code is exchanged
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Passkey sign-in switched off
- **WHEN** alice holds a session made with her passkey alone and a refresh token of crm made in it, bob a session of his password and his passkey, and an administrator switches `passkey_sign_in` off
- **THEN** alice's session and crm's refresh token have ended, and bob's session is still valid

#### Scenario: Switched off by configuration
- **WHEN** the stored `passkey_sign_in` is on, alice holds a session made with her passkey alone, and the binary restarts with `IDP_SETTING_PASSKEY_SIGN_IN=false`
- **THEN** alice's session has ended

#### Scenario: Methods not judged
- **WHEN** alice's session's methods are `pwd hwk mfa` from her security key touched without user verification, and the bar is `passkey`
- **THEN** her session meets the bar

### Requirement: Sign-in for authorization
An authorization request SHALL need the level of the sign-in setting: the bar, raised to
`second-factor` when `acr_values` contains `mfa`; no other `acr_values` value SHALL be honoured. It SHALL
send the browser to `/login`, with the request as return target, when the request carries no valid
session; when `prompt=login` is given; and when `max_age` is given and more whole seconds have passed
since the session authenticated than it allows, `max_age=0` always. When the session's stored level is
below the level needed and the user has a factor that would raise it there — a passkey where `passkey`
is needed, a TOTP secret or a passkey otherwise — it SHALL send the browser to the step-up, `/login/mfa`
with the request as return target, `max_age` included, since the step-up keeps the session's
authentication time. The return target of `/login` SHALL carry neither `prompt=login` nor `max_age`,
which the sign-in satisfies. When the session's level is below the level needed and the user has no such
factor, the response SHALL be a page saying that the application needs a second factor, or a passkey
where `passkey` is needed, linking to `/profile/security`, without redirecting. With `prompt=none`,
every case that would need the browser SHALL instead redirect with `error=login_required`;
`prompt=none` combined with another value SHALL be refused as `invalid_request`; other `prompt` values
SHALL be ignored. An admitted request SHALL redirect with `code`, `state` and `iss`.

#### Scenario: Not signed in
- **WHEN** a browser without a session requests an authorization for the client `wiki`
- **THEN** the response redirects to `/login?return=/oauth2/authorize?…` carrying the request

#### Scenario: Silent check while signed out
- **WHEN** a browser without a session requests an authorization with `prompt=none` and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=login_required` and `state=xyz`

#### Scenario: Session too old
- **WHEN** alice's session authenticated two hours ago and the request carries `max_age=3600`
- **THEN** the response redirects to `/login`

#### Scenario: Forced sign-in by max_age=0
- **WHEN** a signed-in browser requests an authorization with `max_age=0`
- **THEN** the response redirects to `/login` with a return target without `max_age`, and after the sign-in a code is issued

#### Scenario: Second factor asked by the request
- **WHEN** the bar is `password`, alice has a TOTP secret, her session's level is `password`, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login/mfa?return=/oauth2/authorize?…`, and after her code the code is issued with `acr` `mfa`

#### Scenario: Other acr_values ignored
- **WHEN** the bar is `password`, alice's session's level is `password`, and the request carries `acr_values=urn:example:loa:3`
- **THEN** a code is issued with `acr` `pwd`

#### Scenario: Second factor asked from a user without one
- **WHEN** bob has no second factor, his session's level is `password`, and the request carries `acr_values=mfa`
- **THEN** the response is a page linking to `/profile/security` and no code is issued

#### Scenario: Second factor needed by the bar
- **WHEN** the bar is `second-factor`, alice has a TOTP secret and her session's level is `password`, and the request carries no `acr_values`
- **THEN** the response redirects to the step-up, and after her code the code is issued with `acr` `mfa`

#### Scenario: Step-up within max_age
- **WHEN** the bar is `second-factor`, alice's session's level is `password` and it authenticated 50 minutes ago, the request carries `max_age=3600`, and she completes the step-up 15 minutes later
- **THEN** the step-up returns to the request with `max_age=3600`, and the response then redirects to `/login`

#### Scenario: Passkey needed after a TOTP sign-in
- **WHEN** the bar is `passkey`, alice has a passkey and a TOTP secret, and her session's level is `second-factor`
- **THEN** the response redirects to the step-up, which offers only her passkey

#### Scenario: Passkey needed from a user without one
- **WHEN** the bar is `passkey`, and bob, who has only a TOTP secret and holds a session at the level `second-factor`, requests an authorization for crm
- **THEN** the response is a page saying that crm needs a passkey, linking to `/profile/security`, and no code is issued

#### Scenario: Passkey session meets every need
- **WHEN** the bar is `passkey`, `passkey_sign_in` is on, alice's session comes from her passkey alone with user verification, and the request carries `acr_values=mfa`
- **THEN** a code is issued without a form

#### Scenario: Silent check against the bar
- **WHEN** the bar is `second-factor`, alice's session's level is `password`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes unless the client sets another lifetime. Every token issued for a
user SHALL carry `iss`, `sub` (the user's id), `aud` (the client id), `iat`, `exp`, and the sign-in's
`auth_time`, `amr`, `acr` and `sid`, `amr` being the session's methods and `acr` `mfa` when the sign-in's
stored level is `second-factor` or `passkey`, and `pwd` otherwise. An ID token SHALL carry the
authorization request's `nonce`, when it had one, and the claims of the granted scopes. An access token
SHALL carry `client_id`, `scope` and a unique `jti`, with the header type `at+jwt`. No token SHALL carry
the kind of a passkey answer or the level by its name.

#### Scenario: Sign-in with a passkey
- **WHEN** `passkey_sign_in` is on, alice signed in to the idp with a passkey whose answer carried user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk","mfa"]` and `acr` `mfa`

#### Scenario: Password and a touched security key
- **WHEN** alice signed in with her password and her security key touched without user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","hwk","mfa"]` and `acr` `mfa`

#### Scenario: Password alone
- **WHEN** the bar is `password`, alice signed in with her password alone, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd"]` and `acr` `pwd`

#### Scenario: After a step-up
- **WHEN** alice signed in with her password, completed a step-up with her TOTP code, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","otp","mfa"]`, `acr` `mfa` and the `auth_time` of her password sign-in

#### Scenario: Nonce
- **WHEN** the authorization request carried `nonce=n-0S6_WzA2Mj`
- **THEN** the ID token from the code exchange carries `nonce` `n-0S6_WzA2Mj`
