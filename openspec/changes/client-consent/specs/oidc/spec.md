## ADDED Requirements

### Requirement: Consent
An authorization for a client whose consent is not implicit SHALL, once the sign-in, the client gate and
the second-factor need are satisfied and before a code is issued, ask the user's consent unless the
user's stored consent for that client covers every effective scope of the request: the granted scopes
without `groups` while the client does not send groups. The page SHALL show the client band, the user's
name with "Not you?" leading to the sign-in with the request as return target, what each effective scope
gives the application in plain words, and "Allow" and "Deny" as one form posted to `POST
/oauth2/consent`, carrying the request sealed by the idp and bound to the session. The post SHALL be
answered as the authorization request would be answered at that time with the consent question taken as
answered: where that answer is a code, Allow SHALL store for the user and the client the union of the
stored and the effective scopes with the time and SHALL issue the code, and Deny SHALL store nothing and
redirect with `error=access_denied`, `state` and `iss`; every other answer (sign-in, step-up, refusal)
SHALL be given unchanged and store nothing. `prompt=consent` SHALL ask even when the stored consent
covers the request. With `prompt=none`, a request that would ask SHALL redirect with
`error=consent_required`. The built-in client `idp-admin` and every client whose consent is implicit
SHALL never ask. For a client whose consent is not implicit, a code exchange, a refresh, a userinfo
request and an introspection SHALL succeed only while the user's stored consent covers the grant's
effective scopes, decided at that time; a refused refresh SHALL answer `invalid_grant`. A stored consent
SHALL end with its user, its client, and its withdrawal by the user; changing whether a client's consent
is implicit SHALL leave stored consents unchanged. Storing a consent that changes the stored scopes and
withdrawing one SHALL be recorded as audit events `consent.grant` and `consent.revoke`, targeting the user,
naming the client as related object and the scopes in the detail.

#### Scenario: First authorization asks
- **WHEN** `notes` is not implicit, alice has never consented to it, and she signs in for `openid profile email`
- **THEN** the consent page names `Notes`, says it gets her name, username and email address, and no code is issued before she allows

#### Scenario: Allowed once
- **WHEN** alice allowed `notes` `openid profile email` yesterday and signs in again for `openid email`
- **THEN** a code is issued without the consent page

#### Scenario: More scopes ask again
- **WHEN** alice allowed `notes` `openid email` and `notes` now requests `openid email offline_access`, which it is allowed
- **THEN** the consent page asks again, listing staying signed in, and after Allow her stored consent is `openid email offline_access`

#### Scenario: Groups not sent
- **WHEN** `notes` does not send groups, requests `openid groups`, and alice allows it
- **THEN** her stored consent is `openid`, and after `notes` is set to send groups her next sign-in for `openid groups` asks again

#### Scenario: Denied
- **WHEN** alice chooses Deny on the consent page for `notes` with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=access_denied` and `state=xyz`, and no consent is stored

#### Scenario: Allow with prompt=consent
- **WHEN** `notes` requests `openid email` with `prompt=consent` and alice chooses Allow
- **THEN** a code is issued and the consent page is not shown again for that request

#### Scenario: Session changed while the page was open
- **WHEN** alice's consent page for `notes` is open in one tab, she signs in as bob in another, and then chooses Allow in the first
- **THEN** the post is refused with 403 and no consent is stored for alice or bob

#### Scenario: Session ended while the page was open
- **WHEN** alice's session ends while her consent page is open, and she chooses Allow
- **THEN** the response redirects to `/login` with the request as return target, and no consent is stored

#### Scenario: Implicit client
- **WHEN** `gitlab`'s consent is implicit and bob signs in to it for the first time
- **THEN** a code is issued without the consent page

#### Scenario: Silent check without consent
- **WHEN** alice holds a valid session, has not consented to `notes`, and `notes` requests `prompt=none` with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=consent_required` and `state=xyz`

#### Scenario: Asked again on request
- **WHEN** alice allowed `notes` `openid email` and `notes` requests `openid email` with `prompt=consent`
- **THEN** the consent page is shown

#### Scenario: Not admitted, not asked
- **WHEN** bob, whom `notes` does not admit, signs in for `notes`
- **THEN** the response is the 403 page of the client gate and no consent page is shown

#### Scenario: Switched from implicit
- **WHEN** bob holds a refresh token of `gitlab` made while it was implicit, holds no consent to it, and `gitlab` is set to ask
- **THEN** `gitlab`'s next refresh with that token is refused with `invalid_grant`, and his next sign-in to `gitlab` asks for consent

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and alice signs in to the admin app for the first time
- **THEN** no consent page is shown

#### Scenario: Recorded
- **WHEN** alice allows `notes` `openid email`, and later allows the same request again under `prompt=consent`
- **THEN** exactly one `consent.grant` event targets alice, names `notes` as related object, and records the scopes `openid email`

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
`invalid_request`; `consent` SHALL be handled as the consent requirement says, and other `prompt` values
SHALL be ignored. An admitted request SHALL, once its consent is satisfied, redirect with `code`, `state`
and `iss`.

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

### Requirement: Protocol responses
The token, userinfo, revocation and introspection endpoints SHALL answer JSON with
`Cache-Control: no-store`, errors as an `error` code with an optional `error_description`. The discovery,
JWKS, token, userinfo, revocation and introspection endpoints SHALL NOT use the session cookie, SHALL allow
requests from any origin without credentials, and SHALL answer CORS preflight requests. The token,
revocation and introspection endpoints SHALL read a body of at most 64 KiB and SHALL answer a larger one
with 400 and `invalid_request`. The authorization,
consent and logout endpoints SHALL answer with the headers of the server-rendered pages.

#### Scenario: Browser app preflight
- **WHEN** an `OPTIONS /oauth2/token` request arrives with `Origin: https://spa.example.org`
- **THEN** the response allows the origin `*` and the method `POST`, and does not allow credentials

#### Scenario: Token response not cached
- **WHEN** a code is exchanged
- **THEN** the response carries `Cache-Control: no-store`

#### Scenario: Oversized token request
- **WHEN** a token request with a body of 100 KiB arrives
- **THEN** it is refused with 400 and `invalid_request`, and no client is looked up
