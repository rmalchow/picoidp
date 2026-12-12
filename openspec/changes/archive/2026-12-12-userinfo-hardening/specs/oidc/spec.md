## MODIFIED Requirements

### Requirement: Authorization code
An authorization code SHALL be 256 random bits, stored only as a hash, valid for 60 seconds, usable once,
and bound to the client, the redirect URI and the code challenge of its request, if any. Its exchange
SHALL require the same client and the same `redirect_uri`; for a code with a challenge, a
`code_verifier` whose S256 hash equals it; for a code without, no `code_verifier` and a client that does
not require PKCE. It SHALL answer with an access token, an ID token, the token type `Bearer`, the
lifetime and the granted scope, and a refresh token when the client is allowed `refresh_token`. A failed
exchange of an issued code, and every exchange after the first, SHALL be refused with `invalid_grant` and
SHALL revoke the sign-in: its refresh token and its access tokens.

#### Scenario: Exchange
- **WHEN** the client `wiki` posts its code with the right `redirect_uri` and `code_verifier`
- **THEN** the response carries an `access_token`, an `id_token`, `token_type` `Bearer` and `expires_in` `300`

#### Scenario: Wrong verifier
- **WHEN** a code is posted with a `code_verifier` that does not hash to its challenge
- **THEN** the response is 400 with `invalid_grant`

#### Scenario: Exchange without PKCE
- **WHEN** the client `legacy`, which does not require PKCE, posts a code issued without a challenge, without `code_verifier`
- **THEN** the response carries an `access_token` and an `id_token`

#### Scenario: Verifier for a code without a challenge
- **WHEN** the client `legacy` posts a code issued without a challenge together with a `code_verifier`
- **THEN** the response is 400 with `invalid_grant`

#### Scenario: PKCE required again before the exchange
- **WHEN** `legacy` receives a code issued without a challenge, and its `require_pkce` is switched on before it posts the code
- **THEN** the response is 400 with `invalid_grant`

#### Scenario: Code used twice
- **WHEN** a code that has been exchanged is posted again
- **THEN** it is refused with `invalid_grant`, the refresh token of the first exchange no longer works, and userinfo answers its access token with 401

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes unless the client sets another lifetime. Every token issued for a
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

### Requirement: Claims by scope
The claims SHALL be fixed by scope, with no per-client mapping. `openid` SHALL give `sub`. `profile` SHALL
give `name`, `preferred_username`, `given_name` and `family_name` when set, `picture`, the absolute URL
of the user's avatar, when the user has one, `locale`, the user's language tag, when the user has one, and
`updated_at`, the time of the user's last update in seconds since the epoch. `email` SHALL give `email` and `email_verified`, the
latter true exactly when the user's email is verified. `groups`
SHALL give `groups` when the client sends groups, and no `groups` claim otherwise: the groups the user is a
member of, without expired memberships, limited to the groups the client lists as principals, each named by
its name or, if the client chooses, by its path of folder names.

#### Scenario: Picture
- **WHEN** alice has an avatar and the scope includes `profile`
- **THEN** the ID token's `picture` is an absolute URL on the issuer that serves her avatar

#### Scenario: Email not verified
- **WHEN** an administrator changed alice's email and the scope includes `email`
- **THEN** the ID token carries her new `email` and `email_verified` `false`

#### Scenario: Email verified
- **WHEN** nina signed up through her sign-up link and the scope includes `email`
- **THEN** the ID token carries `email_verified` `true`

#### Scenario: Groups limited to the client
- **WHEN** alice is in `wiki-editors` and `staff`, the client `wiki` lists `wiki-editors`, and the scope includes `groups`
- **THEN** `groups` is `["wiki-editors"]`

#### Scenario: Folder principals add no groups
- **WHEN** alice is in `wiki-editors`, the client `wiki` lists only the folder `staff`, and the scope includes `groups`
- **THEN** `groups` is `[]`

#### Scenario: Groups as paths
- **WHEN** `wiki-editors` sits in the folder `apps/wiki` and the client chooses paths
- **THEN** `groups` contains `/apps/wiki/wiki-editors`

#### Scenario: Groups not sent
- **WHEN** alice is in `wiki-editors`, `wiki` lists it and does not send groups, and the scope includes `groups`
- **THEN** the ID token has no `groups` claim

#### Scenario: Locale and update time
- **WHEN** alice's language is `de` and the scope includes `profile`
- **THEN** the ID token and userinfo carry `locale` `de` and `updated_at` the seconds of her last update

#### Scenario: No locale
- **WHEN** alice has no language and the scope includes `profile`
- **THEN** userinfo carries `updated_at` and no `locale`

### Requirement: UserInfo
`GET` and `POST /oauth2/userinfo` SHALL take an access token in the `Authorization: Bearer` header or, on a
`POST` with a form-encoded body, in its `access_token` parameter, and SHALL return `sub` and the claims of
the token's scopes, read from the directory at the time of the request. A token given both ways SHALL be
answered with 400 and `invalid_request`; the query string SHALL NOT be read. A missing, invalid or
expired token, a token issued by client credentials, a token whose sign-in no longer exists, a token whose client
no longer exists, was created after the token was issued or allows neither `authorization_code` nor the
device grant, an inactive user and a user the client no longer admits SHALL be answered with 401 and
`WWW-Authenticate: Bearer error="invalid_token"`.

#### Scenario: Disabled user
- **WHEN** alice's account is disabled and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

#### Scenario: Device-only client
- **WHEN** `kubectl`, allowed only the device grant and `refresh_token`, calls userinfo with alice's unexpired access token
- **THEN** the response is 200 with her claims

#### Scenario: Token in the body
- **WHEN** `wiki` posts `access_token=<alice's access token>` as `application/x-www-form-urlencoded` to userinfo
- **THEN** the response is 200 with her claims

#### Scenario: Token given twice
- **WHEN** `wiki` posts `access_token` in the body and also sends the `Authorization: Bearer` header
- **THEN** the response is 400 with `invalid_request`

#### Scenario: Token in the query string
- **WHEN** `wiki` calls `GET /oauth2/userinfo?access_token=<alice's access token>` without a header
- **THEN** the response is 401 with `error="invalid_token"`

#### Scenario: Signed out
- **WHEN** alice signs out of the browser in which she signed in to `wiki`, and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

### Requirement: Introspection
`POST /oauth2/introspect` SHALL be available to confidential clients only. It SHALL answer `active: true`
with `sub`, `client_id`, `scope`, `exp`, `iat` and `token_type` for an unexpired access token of the idp and
for a refresh token of the calling client, after checking the user's activity and admission as at a
refresh, for a user's access token that its sign-in still exists, and that the token's client still exists, was created before the token and still allows the grant
type the token came from: `client_credentials` for a machine's access token, `authorization_code` or the
device grant for a user's access token, `refresh_token` for a refresh token; for every other token it SHALL
answer `{"active": false}` and nothing else.

#### Scenario: Valid access token
- **WHEN** the confidential client `wiki-api` introspects a valid access token issued to `wiki`
- **THEN** the response has `active` `true` and `client_id` `wiki`

#### Scenario: Garbage
- **WHEN** a confidential client introspects the string `abc`
- **THEN** the response is exactly `{"active": false}`

#### Scenario: Access token of a device client
- **WHEN** `wiki-api` introspects alice's valid access token issued to `kubectl`, allowed only the device grant and `refresh_token`
- **THEN** the response has `active` `true` and `client_id` `kubectl`

#### Scenario: Sign-in revoked
- **WHEN** `wiki` revokes alice's refresh token and `wiki-api` introspects an access token of the same sign-in
- **THEN** the response is exactly `{"active": false}`
