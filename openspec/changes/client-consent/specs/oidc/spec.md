## ADDED Requirements

### Requirement: Consent
An authorization for a client whose consent is not implicit SHALL, once the sign-in, the client gate and
the second-factor need are satisfied and before a code is issued, ask the user's consent unless the
user's stored consent for that client covers every scope the request is granted. The page SHALL show the
client band, the user's name with a link signing in as someone else, what each granted scope gives the
application in plain words, and "Allow" and "Deny" as a form protected like the sign-out forms. Allow
SHALL store for the user and the client the union of the stored and the granted scopes with the time, and
SHALL continue the authorization; Deny SHALL store nothing and SHALL redirect with
`error=access_denied`, `state` and `iss`. `prompt=consent` SHALL ask even when the stored consent covers
the request. With `prompt=none`, a request that would ask SHALL redirect with `error=consent_required`.
The built-in client `idp-admin` and every client whose consent is implicit SHALL never ask. A stored
consent SHALL end with its user, its client, and its withdrawal by the user; changing whether a client's
consent is implicit SHALL leave stored consents unchanged. Storing and withdrawing a consent SHALL be
recorded as audit events `consent.grant` and `consent.revoke`, naming the user, the client and the scopes.

#### Scenario: First authorization asks
- **WHEN** `wiki` is not implicit, alice has never consented to it, and she signs in for `openid profile email`
- **THEN** the consent page names `Company Wiki`, says it gets her name, username and email address, and no code is issued before she allows

#### Scenario: Allowed once
- **WHEN** alice allowed `wiki` `openid profile email` yesterday and signs in again for `openid email`
- **THEN** a code is issued without the consent page

#### Scenario: More scopes ask again
- **WHEN** alice allowed `wiki` `openid email` and `wiki` now requests `openid email offline_access`, which it is allowed
- **THEN** the consent page asks again, listing staying signed in, and after Allow her stored consent is `openid email offline_access`

#### Scenario: Denied
- **WHEN** alice chooses Deny on the consent page for `wiki` with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=access_denied` and `state=xyz`, and no consent is stored

#### Scenario: Implicit client
- **WHEN** `gitlab`'s consent is implicit and bob signs in to it for the first time
- **THEN** a code is issued without the consent page

#### Scenario: Silent check without consent
- **WHEN** alice holds a valid session, has not consented to `wiki`, and `wiki` requests `prompt=none` with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=consent_required` and `state=xyz`

#### Scenario: Asked again on request
- **WHEN** alice allowed `wiki` `openid email` and `wiki` requests `openid email` with `prompt=consent`
- **THEN** the consent page is shown

#### Scenario: Not admitted, not asked
- **WHEN** bob, whom `wiki` does not admit, signs in for `wiki`
- **THEN** the response is the 403 page of the client gate and no consent page is shown

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and alice signs in to the admin app for the first time
- **THEN** no consent page is shown

#### Scenario: Recorded
- **WHEN** alice allows `wiki` `openid email`
- **THEN** one `consent.grant` event names alice, `wiki` and the scopes `openid email`

## MODIFIED Requirements

### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, and exactly the features the provider supports: response
type `code`, response mode `query`, the grant types `authorization_code`, `refresh_token` and
`client_credentials`, the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `consent`), the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Consent prompt advertised
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login` and `consent`

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token` and `client_credentials`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether consent is implicit, and
optional token lifetimes. Every
redirect, post-logout and launch URL SHALL be an absolute URL without fragment, with scheme `https`, or
`http` when the host is `localhost` or a loopback address. The allowed grant types SHALL be a non-empty
subset of `authorization_code`, `refresh_token` and `client_credentials`; `refresh_token` SHALL require
`authorization_code`, and `client_credentials` SHALL require a confidential client. A client SHALL be
accepted without redirect URIs whatever its grant types; it cannot complete an authorization, since no
`redirect_uri` matches. A lifetime outside its bounds SHALL be refused. Invalid settings SHALL be refused
naming the field.

#### Scenario: Plain http redirect
- **WHEN** a client is saved with the redirect URI `http://wiki.example.org/callback`
- **THEN** it is refused naming the redirect URIs

#### Scenario: Public client with client credentials
- **WHEN** a public client is saved with the grant type `client_credentials`
- **THEN** it is refused naming the grant types

#### Scenario: Client without redirect URIs
- **WHEN** the client `notes`, allowed `authorization_code`, is saved without redirect URIs and then requested at `/oauth2/authorize` with `redirect_uri=https://notes.example.org/cb`
- **THEN** it is saved, and the authorization request is answered with an error page and no redirect

### Requirement: Authorization request
`GET /oauth2/authorize` SHALL first identify the client by `client_id` and the `redirect_uri`, compared as
exact strings with the client's registered redirect URIs. An unknown client, or a missing or unregistered
redirect URI, SHALL be answered with an error page and never with a redirect. Every other problem SHALL be
answered by redirecting to the redirect URI with `error`, the request's `state` and `iss`: a response type
other than `code`, a scope without `openid`, a missing code challenge or a method other than `S256`, a
client not allowed `authorization_code`, a request object, a parameter given more than once, a
`response_mode` other than `query`, and a request too long to survive the sign-in.
Unknown scopes SHALL be ignored; `offline_access` SHALL be dropped unless the client is allowed
`refresh_token`. Consent SHALL be asked as the consent requirement says.

#### Scenario: Unregistered redirect URI
- **WHEN** the client `wiki` is requested with `redirect_uri=https://evil.example/cb`
- **THEN** the response is an error page and no response redirects to `evil.example`

#### Scenario: Missing PKCE
- **WHEN** the client `wiki` is requested without `code_challenge` and with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: Unknown scope
- **WHEN** the client `wiki` requests `openid email calendar`
- **THEN** the authorization proceeds with the scopes `openid email`

#### Scenario: Repeated parameter
- **WHEN** the client `wiki` is requested with `scope` given twice and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: Unsupported response mode
- **WHEN** the client `wiki` is requested with `response_mode=form_post`
- **THEN** the response redirects to the redirect URI with `error=invalid_request`

