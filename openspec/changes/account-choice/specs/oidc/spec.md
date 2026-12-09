## ADDED Requirements

### Requirement: Account choice for authorization
An authorization request SHALL ask for the account when its client has `ask_every_time` on or its
`prompt` includes `select_account`. A request that asks SHALL be answered from the browser's session
for its client only when it carries a valid choice mark for that session's user. Otherwise, once its
requirement is found meetable, it SHALL send the browser to `/login` with the request as return
target, keeping `max_age` as a sign-in without a session does, or, where the sign-in is forced, to
`/login` with `prompt=login` and the request without `max_age` as return target; with `prompt=none`
it SHALL instead redirect with `error=login_required` when the browser holds no valid session for the
client or the sign-in would be forced, and with `error=account_selection_required` otherwise. A
choice mark SHALL be the parameter `idp_chosen`, a value only the idp can make, bound to one user and
to the request without `idp_chosen`, `prompt=login` and `max_age`, valid for one hour, and made only
on the user's answer under the `authentication` capability; no response of the authorization endpoint
SHALL make one. A mark that does not verify, has expired or names another user than the session's
SHALL be treated as absent. A request answered on a valid mark SHALL be answered as a request that
does not ask, and every return target it leads to (the step-up, an enrolment link, "Confirm it's
you", the sign-out of the refusal page) SHALL keep the mark. A request that asks SHALL be refused with
`invalid_request` ("request too long") when its return target with `max_age` and a mark, as the
pending sign-in flow stores it (JSON), would exceed the flow's return limit of 1024 bytes. The mark
SHALL NOT be sent to the client.

#### Scenario: Asked although signed in
- **WHEN** Harbor has `ask_every_time` on and alice's browser holds her valid session for Harbor, and Harbor requests an authorization
- **THEN** the response redirects to `/login` with Harbor's request as return target, the return target carries no `idp_chosen`, and no code is issued

#### Scenario: Asked by the request
- **WHEN** wiki has `ask_every_time` off, alice's browser holds her valid session for wiki, and wiki requests an authorization with `prompt=select_account`
- **THEN** the response redirects to `/login` with the request, `prompt=select_account` included, as return target

#### Scenario: No mark without an answer
- **WHEN** Harbor asks every time and its request is sent by a program without cookies, or by alice's browser holding her session for Harbor and her remembered cookie
- **THEN** no response of the authorization endpoint, its redirect's `Location` included, carries `idp_chosen`

#### Scenario: Not asked again
- **WHEN** alice chose her card on the account choice for Harbor's request and the browser returns to that request with the mark made for her, holding her valid session for Harbor
- **THEN** a code is issued without a form

#### Scenario: Mark of another user
- **WHEN** Harbor's request carries a valid mark made for alice and the browser's session for Harbor is deploy-bot's
- **THEN** the mark is treated as absent and the response redirects to `/login` with the request

#### Scenario: Not asked after a step-up
- **WHEN** Harbor asks every time and requires a second factor, and alice, remembered with the factors `password`, presses her card on the account choice
- **THEN** the request with her mark redirects to the step-up with a return target keeping the mark, and after her authenticator's code a code is issued without the account choice

#### Scenario: A new request asks again
- **WHEN** alice was given a code for Harbor after choosing her account, and Harbor then sends a new authorization request with another `state` and code challenge
- **THEN** the response redirects to `/login` with the new request

#### Scenario: Mark of another request
- **WHEN** a mark made for alice and one request of Harbor is added to another request of Harbor while she holds her session for Harbor
- **THEN** the mark is treated as absent and the response redirects to `/login`

#### Scenario: Expired mark
- **WHEN** the browser returns to Harbor's request with a mark made for alice 61 minutes ago
- **THEN** the response redirects to `/login` with the request

#### Scenario: Silent check, signed in
- **WHEN** Harbor asks every time, alice's browser holds her valid session for Harbor, and Harbor requests an authorization with `prompt=none` and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=account_selection_required` and `state=xyz`

#### Scenario: Silent check, signed out
- **WHEN** Harbor asks every time, alice is remembered, her browser holds no session for Harbor, and Harbor requests an authorization with `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`

#### Scenario: select_account with none
- **WHEN** wiki requests an authorization with `prompt=none select_account`
- **THEN** the response redirects to the redirect URI with `error=invalid_request`

#### Scenario: Forced sign-in that asks
- **WHEN** Harbor asks every time and requests an authorization with `max_age=0`
- **THEN** the response redirects to `/login` with `prompt=login` and a return target without `max_age`, and after the sign-in, which adds a mark for the user signed in, a code is issued without the account choice

#### Scenario: No room for the mark
- **WHEN** Harbor asks every time and requests an authorization whose return target with its `max_age` and a mark would be 1025 bytes long as the sign-in flow stores it, with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: Mark not sent to the client
- **WHEN** the request with its mark issues a code
- **THEN** the redirect to Harbor carries `code`, `state` and `iss`, and no `idp_chosen`

## MODIFIED Requirements

### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, and exactly the features the provider supports: response
type `code`, response mode `query`, the grant types `authorization_code`, `refresh_token` and
`client_credentials`, the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `select_account`), the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token` and `client_credentials`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

#### Scenario: Prompt values
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login` and `select_account`

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether it asks for the
account at every authorization, and optional token lifetimes. Every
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

### Requirement: Sign-in for authorization
An authorization request SHALL need the effective requirement of its client, `mfa` in `acr_values`
included; no other `acr_values` value SHALL be honoured. A request whose requirement is unmeetable
SHALL be answered by a redirect with `error=access_denied`, saying that no second factor is enabled
for this application, before any other check. The session it judges SHALL be the browser's session for
its client, the admin app's for `idp-admin`; the browser's sessions for other applications SHALL NOT
count. A request that asks for the account SHALL be decided under the account choice for authorization
before that session is used. It SHALL send the browser to `/login`, with the request as return target, when the browser holds
no valid session for the client, where the `authentication` rules decide whether the browser's
remembered sign-in is resumed. It SHALL force a sign-in, sending the browser to `/login` with
`prompt=login` beside the request as return target, so that the sign-in page neither offers nor resumes
the remembered sign-in: when `prompt=login` is given; when `max_age` is given and more whole seconds have
passed since the session authenticated than it allows, `max_age=0` always; and when the session was made
with a passkey alone and the requirement accepts none. When the session's stored factor kinds do
not meet the requirement and the user holds a factor
of one of its methods, it SHALL send the browser to the step-up, `/login/mfa` with the request as
return target, `max_age` included, since the step-up keeps the session's authentication time. The
return target of a forced sign-in SHALL carry neither `prompt=login` nor `max_age`, which the sign-in
satisfies; the return target of `/login` without a session for the client SHALL keep `max_age`. When the session does not meet the requirement and the user holds no such factor, the
response SHALL be a page saying that the application needs a second factor, or a passkey where the
passkey is the requirement's only method, linking to the enrolment link adding it with the request
as return target, without redirecting; where the requirement allows the mail fallback, the link SHALL
lead to the enrolment choice, which offers "Email me a code instead" beside the passkey to a user
holding no factor that counts, as a fresh sign-in would. With `prompt=none`, every case that would need the browser,
a resume of a remembered sign-in included, SHALL instead redirect with `error=login_required`;
`prompt=none` combined with another value SHALL be
refused as `invalid_request`; `select_account` SHALL be honoured under the account choice for
authorization; other `prompt` values SHALL be ignored. An admitted request SHALL
redirect with `code`, `state` and `iss`.

#### Scenario: Not signed in
- **WHEN** a browser without a session requests an authorization for the client `wiki`
- **THEN** the response redirects to `/login?return=/oauth2/authorize?…` carrying the request

#### Scenario: Signed in to another application only
- **WHEN** bob's browser holds a valid session for My profile and none for wiki, and wiki requests an authorization
- **THEN** the response redirects to `/login` with wiki's request as return target, and with `prompt=none` it redirects with `error=login_required`

#### Scenario: Silent check while signed out
- **WHEN** a browser without a session requests an authorization with `prompt=none` and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=login_required` and `state=xyz`

#### Scenario: Session too old
- **WHEN** alice's session authenticated two hours ago and the request carries `max_age=3600`
- **THEN** the response redirects to `/login` with `prompt=login`

#### Scenario: Forced sign-in by max_age=0
- **WHEN** a signed-in browser requests an authorization with `max_age=0`
- **THEN** the response redirects to `/login` with `prompt=login` and a return target without `max_age`, and after the sign-in a code is issued

#### Scenario: max_age kept without a session
- **WHEN** a browser without a session for wiki requests an authorization with `max_age=3600`
- **THEN** the response redirects to `/login` without `prompt=login`, and the return target keeps `max_age=3600`

#### Scenario: Second factor asked by the request
- **WHEN** `second_factor_methods` is `[totp]`, alice holds a session of `password totp`, and the request carries `acr_values=mfa`
- **THEN** a code is issued with `acr` `mfa` without a form

#### Scenario: Second factor asked while none is possible
- **WHEN** `second_factor_required` is off, `second_factor_methods` is empty, `passkey_first_factor` and `mail_fallback` are off, and a request for wiki carries `acr_values=mfa`
- **THEN** the response redirects to the redirect URI with `error=access_denied`, and no page is shown

#### Scenario: Passkey alone meets mfa while no method is on
- **WHEN** `second_factor_methods` is empty, `passkey_first_factor` is on, alice's session comes from her passkey alone, and the request carries `acr_values=mfa`
- **THEN** a code is issued with `acr` `mfa`

#### Scenario: Other acr_values ignored
- **WHEN** `second_factor_required` is off, alice holds a session of `password`, and the request for wiki carries `acr_values=urn:example:loa:3`
- **THEN** a code is issued with `acr` `pwd`

#### Scenario: Second factor asked from a user without one
- **WHEN** bob has no second factor, his session's factors are `password`, `second_factor_methods` is `[totp, passkey]`, and the request carries `acr_values=mfa`
- **THEN** the response is a page linking to `/login?enrol=second-factor` with the request as return target, and no code is issued

#### Scenario: Second factor needed by the setting
- **WHEN** `second_factor_required` is on, alice has a TOTP secret and her session's factors are `password`, and the request carries no `acr_values`
- **THEN** the response redirects to the step-up, and after her code the code is issued with `acr` `mfa`

#### Scenario: Second factor needed by the client
- **WHEN** `second_factor_required` is off, GitLab has `require_second_factor` on, and alice, who has a TOTP secret, holds a session of `password`
- **THEN** her authorization for GitLab redirects to the step-up

#### Scenario: Step-up within max_age
- **WHEN** a second factor is required, alice's session's factors are `password` and it authenticated 50 minutes ago, the request carries `max_age=3600`, and she completes the step-up 15 minutes later
- **THEN** the step-up returns to the request with `max_age=3600`, and the response then redirects to `/login`

#### Scenario: Method switched off
- **WHEN** `second_factor_methods` is `[passkey]`, a second factor is required, and alice, who has a passkey and a TOTP secret, holds a session of `password totp`
- **THEN** the response redirects to the step-up, which offers only her passkey

#### Scenario: Passkey needed from a user without one
- **WHEN** Harbor requires a second factor with `second_factor_methods` `[passkey]`, and bob, who has only a TOTP secret, holds a session of `password totp`
- **THEN** the response is a page saying that Harbor needs a passkey, linking to `/login?enrol=passkey` with the request as return target, and no code is issued

#### Scenario: Passkey needed, mail fallback on
- **WHEN** Harbor requires a second factor with `second_factor_methods` `[passkey]`, `mail_fallback` is on, and bob, who has only a TOTP secret, holds a session of `password totp`
- **THEN** the page saying that Harbor needs a passkey links to `/login?enrol=second-factor` with the request as return target, and after his sign-in the enrolment offers adding a passkey and "Email me a code instead"

#### Scenario: Passkey alone refused by the client
- **WHEN** `passkey_first_factor` is on, Harbor has `refuse_passkey_alone` on, and erin holds a session made with her passkey alone
- **THEN** her authorization for Harbor redirects to `/login` with `prompt=login` and the request as return target, and with `prompt=none` it redirects with `error=login_required`

#### Scenario: Unmeetable for the client
- **WHEN** Harbor's effective requirement is unmeetable and alice requests an authorization for Harbor
- **THEN** the response redirects to Harbor's redirect URI with `error=access_denied`, and no page is shown

#### Scenario: Silent check against the setting
- **WHEN** a second factor is required, alice's session's factors are `password`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`

#### Scenario: Remembered browser
- **WHEN** alice's browser holds no session for wiki and its remembered cookie names her valid remembered sign-in, and wiki requests an authorization
- **THEN** the response redirects to `/login` with the request as return target, and no challenge is issued by the authorization endpoint

#### Scenario: Silent check with a remembered sign-in
- **WHEN** alice's browser holds no session for wiki, its remembered cookie names her valid remembered sign-in, and wiki requests an authorization with `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`, and no challenge is issued

#### Scenario: Forced sign-in with a remembered sign-in
- **WHEN** alice is remembered and wiki requests an authorization with `prompt=login`
- **THEN** the response redirects to `/login` with `prompt=login` and the request without `prompt=login` as return target, and nothing is resumed

#### Scenario: Remembered authentication time in tokens
- **WHEN** alice's remembered sign-in authenticated on Saturday at 10:02 and wiki's authorization is answered after a resume on Monday
- **THEN** the ID token of the code's exchange carries Saturday 10:02 as `auth_time`
