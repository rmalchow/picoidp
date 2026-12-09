## ADDED Requirements

### Requirement: Consent
An authorization request for a client that asks for consent SHALL, once its account choice, sign-in,
requirement, client gate and admin proof are satisfied and before a code is issued, be answered with
the consent page of the `authentication` capability, unless the user's stored consent for the client
covers every effective scope of the request and `prompt` does not include `consent`. Every client SHALL
ask for consent except one whose `implicit_consent` is on and the built-in client `idp-admin`. The
effective scopes of a request or grant SHALL be its granted scopes without `groups` while the client
does not send groups, judged on the client as it stands at that time. With `prompt=none`, a request
that would be answered with the consent page SHALL instead redirect with `error=consent_required`.
Once a post to `POST /oauth2/consent` passes the checks of the consent page, Deny, and an answer that
is missing or other than Allow, SHALL leave the stored consent unchanged and redirect to the sealed
request's redirect URI, while its client still registers it, with `error=access_denied`, `state` and
`iss`, without judging the request again. Allow SHALL be answered as the authorization endpoint would
answer the sealed request, its `max_age` and choice mark included, at that time with the consent
question answered: where that answer is a code, Allow SHALL, in one transaction, store for the user and
the client the union of the stored scopes and the scopes the page showed and issue the code, or SHALL
answer with the consent page again when that union does not cover the request's effective scopes;
every other answer (a sign-in, a step-up, an enrolment page, a refusal) SHALL be given unchanged and
SHALL store nothing. Deviation: `prompt=consent` SHALL NOT ask for a client whose consent is implicit
or for `idp-admin`, although OIDC Core §3.1.2.1 says the provider SHOULD prompt; their stored consent
is never checked, so an answer would have no lasting effect.

#### Scenario: First authorization asks
- **WHEN** `notes` asks for consent, alice has never allowed it, and she signs in for `openid profile email`
- **THEN** the response is the consent page for `Notes` with the rows Name and Email, and no code is issued

#### Scenario: Allowed
- **WHEN** alice chooses Allow on that page
- **THEN** her stored consent for `notes` is `email openid profile`, and the response redirects to `notes` with a code

#### Scenario: Covered
- **WHEN** alice allowed `notes` `openid profile email` and `notes` requests `openid email` from her session for `notes` in another browser
- **THEN** a code is issued without the consent page

#### Scenario: More scopes ask again
- **WHEN** alice allowed `notes` `openid email`, and `notes`, allowed `refresh_token`, requests `openid email offline_access`
- **THEN** the consent page shows the rows Email and Stay signed in, and after Allow her stored consent is `email offline_access openid`

#### Scenario: Groups not sent
- **WHEN** `crm` does not send groups, requests `openid groups`, and alice allows it
- **THEN** the page showed no Groups row, her stored consent is `openid`, and after `crm` is set to send groups her next authorization for `openid groups` shows the consent page with Groups

#### Scenario: Denied
- **WHEN** alice chooses Deny on the consent page for `notes` with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=access_denied` and `state=xyz`, and her stored consent is unchanged

#### Scenario: Asked again on request
- **WHEN** alice allowed `notes` `openid email` and `notes` requests `openid email` with `prompt=consent`
- **THEN** the consent page is shown

#### Scenario: Allow under prompt=consent
- **WHEN** alice chooses Allow on that page
- **THEN** a code is issued without a second consent page, and her stored consent is unchanged

#### Scenario: Silent check without consent
- **WHEN** alice holds a valid session for `notes`, has never allowed it, and `notes` requests an authorization with `prompt=none` and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=consent_required` and `state=xyz`

#### Scenario: Implicit client
- **WHEN** `gitlab` has `implicit_consent` on and bob signs in to it for the first time, once without and once with `prompt=consent`
- **THEN** both times a code is issued without the consent page, and no consent is stored

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and alice signs in to the admin app for the first time
- **THEN** no consent page is shown

#### Scenario: Not admitted, not asked
- **WHEN** bob, whom `notes` does not admit, signs in for `notes`
- **THEN** the response is the 403 page of the client gate and no consent page is shown

#### Scenario: Upgrade before consent
- **WHEN** `notes` requires a second factor, alice, who has a TOTP secret and has never allowed `notes`, holds a session for `notes` of `password`
- **THEN** the response redirects to the step-up, and after her code the consent page is shown

#### Scenario: Session ended while the page was open
- **WHEN** alice's session for `notes` idles out while her consent page is open, and she chooses Allow
- **THEN** the response redirects to `/login` with the request as return target, and no consent is stored

#### Scenario: max_age exceeded while the page was open
- **WHEN** `notes` requests `openid email` with `max_age=600` from alice's session for `notes` that authenticated 5 minutes earlier, and she chooses Allow on the consent page 10 minutes later
- **THEN** the response redirects to `/login` with `prompt=login` and the request without `max_age` as return target, and no consent is stored

#### Scenario: Answer missing
- **WHEN** a post to `/oauth2/consent` that passes the checks of the consent page carries no `answer`
- **THEN** the response redirects to the redirect URI with `error=access_denied`, and no consent is stored

#### Scenario: Gate refuses while the page was open
- **WHEN** alice is removed from the group through which `notes` admits her while her consent page is open, and she chooses Allow
- **THEN** the response is the 403 page and no consent is stored

#### Scenario: Scopes grew while the page was open
- **WHEN** `crm` does not send groups, alice's consent page for `openid groups` is open, an administrator sets `crm` to send groups, and she chooses Allow
- **THEN** the response is the consent page with the row Groups, no consent is stored, and no code is issued

#### Scenario: Remembered sign-in resumed
- **WHEN** alice is remembered, her browser holds no session for `notes`, she has never allowed `notes`, and `notes` requests an authorization
- **THEN** her remembered sign-in is resumed for `notes`, and the request is then answered with the consent page

#### Scenario: Switch leaves consents
- **WHEN** alice allowed `notes` `openid email`, and `notes` is switched to implicit and back
- **THEN** her stored consent is `email openid`, and her next authorization for `openid email` issues a code without the consent page

### Requirement: Consent at use
A code exchange, a refresh, a userinfo request and an introspection SHALL, where the token's client
asks for consent, succeed only while the user's stored consent for that client covers the token's
effective scopes, decided at that time: for a code or a refresh token, its grant's client and scopes;
for an access token, its audience and its `scope`, whichever client calls. A refused code exchange or
refresh SHALL be answered with `invalid_grant`, a refused userinfo request with 401 and
`WWW-Authenticate: Bearer error="invalid_token"`, and a refused introspection with
`{"active": false}`. A refused refresh SHALL leave its grant unchanged, so that its refresh token works
again once the stored consent covers it.

#### Scenario: Revoked
- **WHEN** alice holds a refresh token and an unexpired access token of `notes`, and revokes her consent to `notes`
- **THEN** `notes`'s userinfo request with that access token is answered with 401, and its introspection of it with `{"active": false}`

#### Scenario: Switched from implicit
- **WHEN** bob holds a refresh token of `gitlab` made while `gitlab` was implicit, holds no consent to it, and `gitlab` is switched to ask
- **THEN** `gitlab`'s next refresh with that token is refused with `invalid_grant`, and his next authorization for `gitlab` shows the consent page

#### Scenario: Allowed afterwards
- **WHEN** `gitlab`'s refresh of bob's token was refused for want of consent, and bob then signs in to `gitlab` and allows it
- **THEN** `gitlab`'s next refresh with that same token succeeds

#### Scenario: Another client introspects
- **WHEN** alice revoked her consent to `notes`, and the confidential client `wiki-api`, whose consent is implicit, introspects her unexpired access token of `notes`
- **THEN** the response is `{"active": false}`

#### Scenario: Groups sent later
- **WHEN** alice allowed `crm`, which does not send groups, `openid groups`, holds a refresh token of it, and `crm` is set to send groups
- **THEN** `crm`'s next refresh is refused with `invalid_grant`

#### Scenario: Revoked between code and exchange
- **WHEN** a code is issued to `notes` for alice, and she revokes her consent to `notes` before `notes` exchanges it
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Implicit client not checked
- **WHEN** `gitlab` has `implicit_consent` on and bob, who holds no consent to it, refreshes his token of `gitlab`
- **THEN** the refresh succeeds

## MODIFIED Requirements

### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, and exactly the features the provider supports: response
type `code`, response mode `query`, the grant types `authorization_code`, `refresh_token` and
`client_credentials`, the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `select_account`, `consent`), the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token` and `client_credentials`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

#### Scenario: Prompt values
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login`, `select_account` and `consent`

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether it asks for the
account at every authorization, whether its users' consent is implicit, and optional token lifetimes. Every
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
a resume of a remembered sign-in included, SHALL instead redirect with `error=login_required`, except
the consent page, answered under the consent requirement;
`prompt=none` combined with another value SHALL be
refused as `invalid_request`; `select_account` SHALL be honoured under the account choice for
authorization and `consent` under the consent requirement; other `prompt` values SHALL be ignored.
An admitted request SHALL, once its consent is settled under the consent requirement, redirect with
`code`, `state` and `iss`.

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
you", the sign-out of the refusal page) and the request the consent page's form carries SHALL keep
the mark. A request that asks SHALL be refused with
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

#### Scenario: Mark kept through the consent page
- **WHEN** Harbor asks every time and asks for consent, alice presses her card on the account choice, and the request with her mark is answered with the consent page, on which she chooses Allow
- **THEN** a code is issued without the account choice, and the redirect to Harbor carries no `idp_chosen`
