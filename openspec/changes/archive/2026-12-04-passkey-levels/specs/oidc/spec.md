## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL send the browser to `/login`, with the request as return target, when the
request carries no valid session; when `prompt=login` is given; when `max_age` is given and more whole
seconds have passed since the session authenticated than it allows, `max_age=0` always; and when
`acr_values` contains `mfa`, the session's level is `pwd` and the user has a second factor. The return
target SHALL carry neither `prompt=login` nor `max_age`, which the sign-in satisfies. When `acr_values` contains `mfa` and the user has
no second factor, the response SHALL be a page saying that the application needs a second factor, linking
to `/profile/security`, without redirecting. With `prompt=none`, every case that would need the browser
SHALL instead redirect with `error=login_required`; `prompt=none` combined with another value SHALL be
refused as `invalid_request`; other `prompt` values SHALL be ignored. An admitted request SHALL redirect
with `code`, `state` and `iss`.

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

#### Scenario: Second factor demanded
- **WHEN** alice has a TOTP secret, her session's level is `pwd`, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login`, and after her sign-in with password and code the code is issued with `acr` `mfa`

#### Scenario: Second factor demanded after a touch-only passkey sign-in
- **WHEN** `IDP_PASSKEY_LEVEL` is `sign-in`, alice's session comes from her security key alone without user verification, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login`

#### Scenario: Second factor demanded from a user without one
- **WHEN** bob has no second factor and the request carries `acr_values=mfa`
- **THEN** the response is a page linking to `/profile/security` and no code is issued

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes unless the client sets another lifetime. Every token issued for a
user SHALL carry `iss`, `sub` (the user's id), `aud` (the client id), `iat`, `exp`, and the sign-in's
`auth_time`, `amr`, `acr` and `sid`. An ID token SHALL carry the authorization request's `nonce`, when it
had one, and the claims of the granted scopes. An access token SHALL carry `client_id`,
`scope` and a unique `jti`, with the header type `at+jwt`.

#### Scenario: Sign-in with a passkey
- **WHEN** alice signed in to the idp with a passkey whose answer carried user verification and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk","mfa"]` and `acr` `mfa`

#### Scenario: Sign-in with a passkey without user verification
- **WHEN** `IDP_PASSKEY_LEVEL` is `sign-in`, alice signed in to the idp with her security key alone without user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk"]` and `acr` `pwd`

#### Scenario: Nonce
- **WHEN** the authorization request carried `nonce=n-0S6_WzA2Mj`
- **THEN** the ID token from the code exchange carries `nonce` `n-0S6_WzA2Mj`
