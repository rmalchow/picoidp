## MODIFIED Requirements

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether it asks for the
account at every authorization, whether its users' consent is implicit and whether it requires PKCE. Every
redirect, post-logout and launch URL SHALL be an absolute URL without fragment, with scheme `https`, or
`http` when the host is `localhost` or a loopback address. The allowed grant types SHALL be a non-empty
subset of `authorization_code`, `refresh_token`, `client_credentials` and the device grant
`urn:ietf:params:oauth:grant-type:device_code`; `refresh_token` SHALL require `authorization_code` or the
device grant, and `client_credentials` SHALL require a confidential client. A public client SHALL require
PKCE. A client SHALL be accepted
without redirect URIs whatever its grant types. Invalid
settings SHALL be refused naming the field.

#### Scenario: Plain http redirect
- **WHEN** a client is saved with the redirect URI `http://wiki.example.org/callback`
- **THEN** it is refused naming the redirect URIs

#### Scenario: Public client with client credentials
- **WHEN** a public client is saved with the grant type `client_credentials`
- **THEN** it is refused naming the grant types

#### Scenario: Public client without PKCE
- **WHEN** the public client `spa` is saved with `require_pkce` off
- **THEN** it is refused naming `require_pkce`

#### Scenario: Client without redirect URIs
- **WHEN** the client `notes`, allowed `authorization_code`, is saved without redirect URIs and then requested at `/oauth2/authorize` with `redirect_uri=https://notes.example.org/cb`
- **THEN** it is saved, and the authorization request is answered with an error page and no redirect

#### Scenario: Device client
- **WHEN** the public client `kubectl` is saved with the grant types `urn:ietf:params:oauth:grant-type:device_code` and `refresh_token` and no redirect URIs
- **THEN** it is saved

#### Scenario: Refresh alone
- **WHEN** a client is saved with the grant type `refresh_token` alone
- **THEN** it is refused naming the grant types

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes. Every token issued for a
user SHALL carry `iss`, `sub` (the user's id), `aud` (the client id), `iat`, `exp`, and the sign-in's
`auth_time`, `amr`, `acr` and `sid`, `amr` being the session's methods and `acr` `mfa` when, under the
client's effective requirement at issue time, the sign-in used a second factor that counts or a passkey
alone the requirement accepts, and `pwd` otherwise. An ID token SHALL carry the authorization request's
`nonce`, when it had one, and the claims of the granted scopes. An access token SHALL carry
`client_id`, `scope` and a unique `jti`, with the header type `at+jwt`; a user's access token SHALL also
carry `grant_ref`, a keyed hash naming its sign-in, from which the sign-in's id SHALL NOT be derivable. No token SHALL carry the kind
of a passkey answer or the factor kinds by their names.

#### Scenario: Sign-in with a passkey
- **WHEN** `passkey_first_factor` is on, alice signed in to the idp with a passkey whose answer carried user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk","mfa"]` and `acr` `mfa`

#### Scenario: Password and a touched security key
- **WHEN** the passkey is among the second-factor methods, alice signed in with her password and her security key touched without user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","hwk","mfa"]` and `acr` `mfa`

#### Scenario: Password alone
- **WHEN** `second_factor_required` is off, alice, who holds no second factor, signed in with her password alone, and a code of wiki is exchanged for her
- **THEN** the ID token carries `amr` `["pwd"]` and `acr` `pwd`

#### Scenario: Code by mail
- **WHEN** `mail_fallback` is on and carl, who holds no second factor, signed in with his password and a mailed code
- **THEN** the ID token carries `amr` `["pwd","mail"]` and `acr` `mfa`

#### Scenario: acr per client
- **WHEN** no second factor is required, Harbor's `second_factor_methods` is `[passkey]`, and alice signed in with her password and TOTP code
- **THEN** Harbor's ID token carries `acr` `pwd` and wiki's `acr` `mfa`

#### Scenario: After a step-up
- **WHEN** alice signed in with her password, completed a step-up with her TOTP code, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","otp","mfa"]`, `acr` `mfa` and the `auth_time` of her password sign-in

#### Scenario: Nonce
- **WHEN** the authorization request carried `nonce=n-0S6_WzA2Mj`
- **THEN** the ID token from the code exchange carries `nonce` `n-0S6_WzA2Mj`

#### Scenario: Grant reference
- **WHEN** a code is exchanged for alice and the access token is refreshed
- **THEN** both access tokens carry the same `grant_ref`, and the ID tokens carry none
