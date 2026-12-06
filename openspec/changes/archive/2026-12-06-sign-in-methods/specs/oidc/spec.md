## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL need what the sign-in setting requires and, when `acr_values` contains
`mfa`, a second factor; no other `acr_values` value SHALL be honoured. A request with `mfa` while no
second factor is on and passkeys cannot sign in on their own SHALL be answered by a redirect with
`error=access_denied`, saying that no second factor is enabled on this server, before any other
check. It SHALL send the browser to `/login`, with the request as return target, when the request
carries no valid session; when `prompt=login` is given; and when `max_age` is given and more whole
seconds have passed since the session authenticated than it allows, `max_age=0` always. When the
session's stored factor kinds do not meet the need and the user holds a factor that would count, it
SHALL send the browser to the step-up, `/login/mfa` with the request as return target, `max_age`
included, since the step-up keeps the session's authentication time. The return target of `/login`
SHALL carry neither `prompt=login` nor `max_age`, which the sign-in satisfies. When the session does
not meet the need and the user holds no such factor, the response SHALL be a page saying that the
application needs a second factor, or a passkey where the passkey is the only second factor on,
linking to the enrolment link adding it with the request as return target, without redirecting.
With `prompt=none`, every case that would need the browser SHALL instead redirect with
`error=login_required`; `prompt=none` combined with another value SHALL be refused as
`invalid_request`; other `prompt` values SHALL be ignored. An admitted request SHALL redirect with
`code`, `state` and `iss`.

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
- **WHEN** `second_factors` is `[totp]`, alice holds a session of `password totp`, and the request carries `acr_values=mfa`
- **THEN** a code is issued with `acr` `mfa` without a form

#### Scenario: Second factor asked while none is on
- **WHEN** `second_factors` is empty, `passkey_sign_in` is off, and a request for wiki carries `acr_values=mfa`
- **THEN** the response redirects to the redirect URI with `error=access_denied`, and no page is shown

#### Scenario: Passkey alone meets mfa while none is on
- **WHEN** `second_factors` is empty, `passkey_sign_in` is on, alice's session comes from her passkey alone, and the request carries `acr_values=mfa`
- **THEN** a code is issued with `acr` `mfa`

#### Scenario: Other acr_values ignored
- **WHEN** `second_factors` is empty, alice holds a session of `password`, and the request carries `acr_values=urn:example:loa:3`
- **THEN** a code is issued with `acr` `pwd`

#### Scenario: Second factor asked from a user without one
- **WHEN** bob has no second factor, his session's factors are `password`, and the request carries `acr_values=mfa` while `second_factors` is `[totp, passkey]`
- **THEN** the response is a page linking to `/login?enrol=second-factor` with the request as return target, and no code is issued

#### Scenario: Second factor needed by the setting
- **WHEN** `second_factors` is `[totp, passkey]`, alice has a TOTP secret and her session's factors are `password`, and the request carries no `acr_values`
- **THEN** the response redirects to the step-up, and after her code the code is issued with `acr` `mfa`

#### Scenario: Step-up within max_age
- **WHEN** a second factor is required, alice's session's factors are `password` and it authenticated 50 minutes ago, the request carries `max_age=3600`, and she completes the step-up 15 minutes later
- **THEN** the step-up returns to the request with `max_age=3600`, and the response then redirects to `/login`

#### Scenario: Method switched off
- **WHEN** `second_factors` is `[passkey]`, and alice, who has a passkey and a TOTP secret, holds a session of `password totp`
- **THEN** the response redirects to the step-up, which offers only her passkey

#### Scenario: Passkey needed from a user without one
- **WHEN** `second_factors` is `[passkey]`, and bob, who has only a TOTP secret and holds a session of `password totp`, requests an authorization for crm
- **THEN** the response is a page saying that crm needs a passkey, linking to `/login?enrol=passkey` with the request as return target, and no code is issued

#### Scenario: Silent check against the setting
- **WHEN** a second factor is required, alice's session's factors are `password`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes unless the client sets another lifetime. Every token issued for a
user SHALL carry `iss`, `sub` (the user's id), `aud` (the client id), `iat`, `exp`, and the sign-in's
`auth_time`, `amr`, `acr` and `sid`, `amr` being the session's methods and `acr` `mfa` when, under the
sign-in setting at issue time, the sign-in used a second factor that counts or a passkey alone, and
`pwd` otherwise. An ID token SHALL carry the authorization request's `nonce`, when it had one, and the
claims of the granted scopes. An access token SHALL carry `client_id`, `scope` and a unique `jti`,
with the header type `at+jwt`. No token SHALL carry the kind of a passkey answer or the factor kinds by
their names.

#### Scenario: Sign-in with a passkey
- **WHEN** `passkey_sign_in` is on, alice signed in to the idp with a passkey whose answer carried user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk","mfa"]` and `acr` `mfa`

#### Scenario: Password and a touched security key
- **WHEN** the passkey is on as a second factor, alice signed in with her password and her security key touched without user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","hwk","mfa"]` and `acr` `mfa`

#### Scenario: Password alone
- **WHEN** `second_factors` is empty, alice signed in with her password alone, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd"]` and `acr` `pwd`

#### Scenario: Code by mail
- **WHEN** `second_factors` is `[mail]` and alice signed in with her password and a mailed code
- **THEN** the ID token carries `amr` `["pwd","mail"]` and `acr` `mfa`

#### Scenario: After a step-up
- **WHEN** alice signed in with her password, completed a step-up with her TOTP code, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","otp","mfa"]`, `acr` `mfa` and the `auth_time` of her password sign-in

#### Scenario: Nonce
- **WHEN** the authorization request carried `nonce=n-0S6_WzA2Mj`
- **THEN** the ID token from the code exchange carries `nonce` `n-0S6_WzA2Mj`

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
- **THEN** bob reaches `/profile/security`, whose "Add an authenticator app" links to `/login?enrol=totp`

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
