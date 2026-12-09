## ADDED Requirements

### Requirement: Account choice
An authorization SHALL show the account choice when its client is set to ask every time or it carries
`prompt=select_account`, and it arrives with a valid session that neither `prompt=login` nor `max_age`
sends to the sign-in: it SHALL first show "Continue as" naming the session's user by display name and
username, with "Continue" and "Use a different account", before the second-factor need, the client gate
or consent are judged; without a session the sign-in SHALL be asked as always, and no choice SHALL be
shown to a session authenticated within the last 30 seconds. "Continue" SHALL go on with the session as
if the choice had not been shown. "Use a different account" SHALL start a sign-in for that request that,
on completion, SHALL create a session the browser does not keep, SHALL leave the browser's session and
its cookie unchanged, and SHALL issue the code to that sign-in's user under every other rule of the
authorization; it SHALL NOT be locked to the session's user. With `prompt=none`, a request that would
show the choice SHALL redirect with `error=account_selection_required`. The built-in client `idp-admin`
SHALL never show it. The choice SHALL be a form protected like the sign-out forms, and SHALL be shown
once per request: neither "Continue" nor a sign-in started from it SHALL show it again.

#### Scenario: Asked although signed in
- **WHEN** `harbor` asks every time and alice, holding a valid session, is sent to it
- **THEN** the page says "Continue as Alice Smith (alice)" with "Continue" and "Use a different account", and no code is issued yet

#### Scenario: Continue
- **WHEN** alice chooses "Continue" on that page
- **THEN** a code is issued for alice without a sign-in, and the page is not shown again for that request

#### Scenario: Different account
- **WHEN** alice chooses "Use a different account" and signs in as `deploy-bot`
- **THEN** a code is issued for `deploy-bot`, the browser still holds alice's session cookie unchanged, and `/profile/` shows alice

#### Scenario: Different account, session kept valid
- **WHEN** the sign-in as `deploy-bot` of the case above completes
- **THEN** alice's next authorization for `wiki`, which does not ask every time, issues a code for alice without a sign-in

#### Scenario: No session
- **WHEN** `harbor` asks every time and a browser without a session is sent to it
- **THEN** the response redirects to `/login`, and after the sign-in a code is issued without the choice

#### Scenario: Requested by the application
- **WHEN** `wiki` does not ask every time and alice, holding a valid session, is sent to it with `prompt=select_account`
- **THEN** the choice is shown

#### Scenario: Silent check
- **WHEN** `harbor` asks every time and requests `prompt=none` with `state=xyz` while alice holds a valid session
- **THEN** the response redirects to the redirect URI with `error=account_selection_required` and `state=xyz`

#### Scenario: Before the gate
- **WHEN** `harbor` asks every time, does not admit alice, and admits `deploy-bot`, and alice chooses "Use a different account" and signs in as `deploy-bot`
- **THEN** no 403 page is shown to alice before the choice, and a code is issued for `deploy-bot`

## MODIFIED Requirements

### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, and exactly the features the provider supports: response
type `code`, response mode `query`, the grant types `authorization_code`, `refresh_token` and
`client_credentials`, the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `consent`, `select_account`), the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Consent prompt advertised
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login`, `consent` and `select_account`

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token` and `client_credentials`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether consent is implicit, whether to ask every time, and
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
