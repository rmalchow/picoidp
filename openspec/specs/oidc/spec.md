# oidc Specification

## Purpose
The OpenID Connect provider: discovery and signing keys, client settings and authentication, the authorization-code flow with PKCE behind the sign-in and client gate, refresh tokens and client credentials, claims by scope, userinfo, revocation, introspection and RP-initiated logout.
## Requirements
### Requirement: Discovery
`GET /.well-known/openid-configuration` SHALL describe the provider: the issuer, which SHALL be
`IDP_BASE_URL`, the endpoints under `/oauth2/`, the device authorization endpoint included, and exactly the
features the provider supports: response type `code`, response mode `query`, the grant types
`authorization_code`, `refresh_token`, `client_credentials` and `urn:ietf:params:oauth:grant-type:device_code`,
the PKCE method `S256`, the signing algorithm `RS256`, the client authentication
methods `client_secret_basic`, `client_secret_post` and `none`, the supported scopes, claims, `acr` values
(`pwd`, `mfa`) and `prompt` values (`none`, `login`, `select_account`, `consent`), the offered languages as
`ui_locales_supported`, the `iss` parameter in authorization responses, and
that neither request objects nor the claims parameter are supported.

#### Scenario: Grant types
- **WHEN** the discovery document is requested
- **THEN** `grant_types_supported` is exactly `authorization_code`, `refresh_token`, `client_credentials` and `urn:ietf:params:oauth:grant-type:device_code`

#### Scenario: Device authorization endpoint
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org` and the discovery document is requested
- **THEN** `device_authorization_endpoint` is `https://www.idp.acmealias.org/oauth2/device_authorization`

#### Scenario: Issuer and endpoints
- **WHEN** `IDP_BASE_URL` is `https://www.idp.acmealias.org`
- **THEN** `issuer` is `https://www.idp.acmealias.org` and every endpoint URL starts with it

#### Scenario: Prompt values
- **WHEN** the discovery document is requested
- **THEN** `prompt_values_supported` is exactly `none`, `login`, `select_account` and `consent`

#### Scenario: Supported languages
- **WHEN** the discovery document is requested
- **THEN** `ui_locales_supported` is exactly the offered languages: `en`, `de`, `es`, `fr`, `ja`, `ko` and `zh-Hans`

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

### Requirement: Client authentication
At the token, revocation and introspection endpoints a confidential client SHALL authenticate with its
client id and secret, either by HTTP Basic authentication or by form parameters, not both. A public client
SHALL identify itself by `client_id` alone and SHALL NOT present a secret. A failed authentication SHALL be
answered with 401 and `invalid_client`. A secret SHALL be compared by its hash in constant time.

#### Scenario: Wrong secret
- **WHEN** the client `wiki` posts to `/oauth2/token` with a wrong secret
- **THEN** the response is 401 with `invalid_client`

#### Scenario: Public client with a secret
- **WHEN** a public client presents a client secret
- **THEN** the response is 401 with `invalid_client`

### Requirement: Authorization request
`GET /oauth2/authorize` SHALL first identify the client by `client_id` and the `redirect_uri`, compared as
exact strings with the client's registered redirect URIs. An unknown client, or a missing or unregistered
redirect URI, SHALL be answered with an error page and never with a redirect. Every other problem SHALL be
answered by redirecting to the redirect URI with `error`, the request's `state` and `iss`: a response type
other than `code`, a scope without `openid`, a missing code challenge when the client requires PKCE, a code
challenge that is not 43 base64url characters, a code challenge method other than `S256` or one given
without a code challenge, a client not allowed `authorization_code`, a request object, a parameter given
more than once, a `response_mode` other than `query`, and a request too long to survive the sign-in.
Unknown scopes SHALL be ignored; `offline_access` SHALL be dropped unless the client is allowed
`refresh_token`.

A form-encoded `POST /oauth2/authorize` SHALL be accepted from any origin and SHALL be answered with a
redirect (303) to `GET /oauth2/authorize` carrying the parameters of its body, which is then decided as
any GET; the POST's query SHALL be ignored.

#### Scenario: Unregistered redirect URI
- **WHEN** the client `wiki` is requested with `redirect_uri=https://evil.example/cb`
- **THEN** the response is an error page and no response redirects to `evil.example`

#### Scenario: Missing PKCE
- **WHEN** the client `wiki`, which requires PKCE, is requested without `code_challenge` and with `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: PKCE not required
- **WHEN** the confidential client `legacy`, which does not require PKCE, is requested by a signed-in user without `code_challenge`
- **THEN** a code is issued

#### Scenario: Challenge sent though not required
- **WHEN** the client `legacy`, which does not require PKCE, is requested with `code_challenge_method=plain`
- **THEN** the response redirects to the redirect URI with `error=invalid_request`

#### Scenario: Unknown scope
- **WHEN** the client `wiki` requests `openid email calendar`
- **THEN** the authorization proceeds with the scopes `openid email`

#### Scenario: Repeated parameter
- **WHEN** the client `wiki` is requested with `scope` given twice and `state=xyz`
- **THEN** the response redirects to the redirect URI with `error=invalid_request` and `state=xyz`

#### Scenario: Unsupported response mode
- **WHEN** the client `wiki` is requested with `response_mode=form_post`
- **THEN** the response redirects to the redirect URI with `error=invalid_request`

#### Scenario: Request posted from the application's page
- **WHEN** a page of `wiki.example.org` posts the form `client_id=wiki&redirect_uri=…&state=xyz&…` to `/oauth2/authorize` with `Sec-Fetch-Site: cross-site`
- **THEN** the response is 303 to `/oauth2/authorize?` with the same parameters, and alice's browser, holding a session for `wiki`, then receives a code without signing in again

### Requirement: Sign-in for authorization
An authorization request SHALL need the effective requirement of its client, the second factor preferred
by `mfa` in `acr_values` included; no other `acr_values` value SHALL be honoured. A request whose
requirement is unmeetable SHALL be answered, before any other check, by a redirect with
`error=access_denied` saying that no second factor is enabled for this application.

The session judged SHALL be the browser's session for the request's client, the admin app's for
`idp-admin`; the browser's sessions for other applications SHALL NOT count. A request that asks for the
account SHALL be decided under the account choice for authorization before that session is used.

A sign-in SHALL be forced when `prompt=login` is given, when `max_age` is `0`, when more whole seconds than
`max_age` allows have passed since the session authenticated, and when the session was made with a passkey
alone and the requirement accepts none. A forced sign-in SHALL send the browser to `/login` with
`prompt=login` and, as return target, the request without `prompt=login` and `max_age`; the sign-in page
then neither offers nor resumes the remembered sign-in. Otherwise, a browser holding no valid session for
the client SHALL be sent to `/login` with the request, `max_age` kept, as return target, where the
`authentication` rules decide whether the remembered sign-in is resumed.

When the session's stored factor kinds do not meet the requirement and the user holds a factor of one of
its methods, the browser SHALL be sent to the step-up, `/login/mfa`, with the request, `max_age` kept, as
return target. When the user holds no such factor and the second factor is only preferred, the request
SHALL go on with the session as it is. Otherwise the response SHALL be a page, without redirect, saying
that the application needs a second factor, or a passkey where the passkey is the requirement's only
method, and linking to the enrolment adding it with the request as return target; where the requirement
allows the mail fallback, the link SHALL lead to the enrolment choice, which offers "Email me a code
instead" beside the passkey to a user holding no factor that counts, as a fresh sign-in would.

With `prompt=none`, every case that would need the browser, a resume of a remembered sign-in included,
SHALL instead redirect with `error=login_required`, except the consent page, answered under the consent
requirement. `prompt=none` combined with another value SHALL be refused as `invalid_request`;
`select_account` SHALL be honoured under the account choice for authorization and `consent` under the
consent requirement; other `prompt` values SHALL be ignored. An admitted request SHALL, once its consent
is settled under the consent requirement, redirect with `code`, `state` and `iss`.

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

#### Scenario: Second factor preferred while none is possible
- **WHEN** `second_factor_required` is off, `second_factor_methods` is empty, `passkey_first_factor` and `mail_fallback` are off, and alice, holding a session of `password`, is requested for wiki with `acr_values=pwd mfa`
- **THEN** a code is issued with `acr` `pwd`, and no page is shown

#### Scenario: Passkey alone meets mfa while no method is on
- **WHEN** `second_factor_methods` is empty, `passkey_first_factor` is on, alice's session comes from her passkey alone, and the request carries `acr_values=mfa`
- **THEN** a code is issued with `acr` `mfa`

#### Scenario: Other acr_values ignored
- **WHEN** `second_factor_required` is off, alice holds a session of `password`, and the request for wiki carries `acr_values=urn:example:loa:3`
- **THEN** a code is issued with `acr` `pwd`

#### Scenario: Second factor preferred from a user without one
- **WHEN** bob has no second factor, his session's factors are `password`, `second_factor_methods` is `[totp, passkey]`, and the request carries `acr_values=mfa`
- **THEN** a code is issued with `acr` `pwd`, and no page is shown

#### Scenario: Second factor preferred from a user with one
- **WHEN** `second_factor_required` is off, alice has a TOTP secret, her session's factors are `password`, and the request carries `acr_values=mfa`
- **THEN** the response redirects to the step-up, and after her code the code is issued with `acr` `mfa`

#### Scenario: Second factor needed by the client from a user without one
- **WHEN** GitLab has `require_second_factor` on, `second_factor_methods` is `[totp, passkey]`, and bob, who has no second factor, holds a session of `password`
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

### Requirement: Client gate
A client SHALL admit exactly the principals listed on it: a listed user, the members of a listed group,
through memberships that have not expired, and the users whose folder is a
listed folder or lies below one. Only active users SHALL be admitted. A client with an empty list SHALL
admit nobody. The built-in client `idp-admin` SHALL have no list and SHALL admit every active user.
Admission SHALL be decided on the directory as it stands at the time of the check. An authorization for
a user who is not admitted SHALL be answered with a page refusing access and offering to sign out, with
status 403, or with `prompt=none` by a redirect with `error=access_denied`. Admission SHALL be checked
again at every code exchange, every refresh, every userinfo request and every introspection.

#### Scenario: Not in a listed group
- **WHEN** the client `wiki` lists the group `wiki-editors`, and bob, who is not a member, requests an authorization
- **THEN** the response is 403 with a page offering to sign out, and no code is issued

#### Scenario: Membership removed after sign-in
- **WHEN** alice signed in to `wiki` through `wiki-editors` and is then removed from that group
- **THEN** her next refresh is refused with `invalid_grant`

#### Scenario: Listed user
- **WHEN** the client `wiki` lists the user carol, and carol requests an authorization
- **THEN** a code is issued

#### Scenario: Folder below a listed folder
- **WHEN** the client `wiki` lists the folder `staff`, and dave, who sits in `staff/engineering/qa`, requests an authorization
- **THEN** a code is issued

#### Scenario: Moved into a listed folder
- **WHEN** the client `wiki` lists the folder `staff/engineering`, and alice is moved from `staff/sales` to `staff/engineering`
- **THEN** her next authorization for `wiki` issues a code

#### Scenario: Moved out of a listed folder
- **WHEN** the client `crm` lists the folder `staff/sales`, alice holds a refresh token and an unexpired access token of `crm`, and she is moved to `staff/engineering`
- **THEN** `crm`'s next userinfo request with her access token is answered with 401, and its next refresh is refused with `invalid_grant`

#### Scenario: Folder holding a group
- **WHEN** the client `wiki` lists the folder `apps/wiki`, where the group `wiki-editors` sits, and alice, who sits in `staff/sales`, is a member of `wiki-editors`
- **THEN** her authorization for `wiki` is answered with 403 and no code is issued

#### Scenario: Disabled user in a listed folder
- **WHEN** the client `wiki` lists the folder `staff`, and the disabled user erin, who sits in `staff/sales`, requests an authorization
- **THEN** no code is issued

#### Scenario: Root folder listed
- **WHEN** the client `dev-rp` lists the root folder and a user is created in `staff/sales`
- **THEN** that user is admitted to `dev-rp`

#### Scenario: Empty list
- **WHEN** the client `crm` lists no principal, and an active user requests an authorization
- **THEN** the response is 403 and no code is issued

#### Scenario: Deleting the only principal does not open the client
- **WHEN** the client `wiki` lists only `wiki-editors`, and that group is deleted
- **THEN** no user is admitted to `wiki`

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and an active user without any ACL entry requests an authorization for `idp-admin`
- **THEN** a code is issued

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

### Requirement: Refresh tokens
A refresh token SHALL be opaque, carry 256 random bits and be stored only as a hash. Every use SHALL return
a new refresh token and end the one used. Presenting a refresh token that has been replaced SHALL be
refused with `invalid_grant` and SHALL revoke the sign-in's current refresh token. A sign-in without
`offline_access` SHALL keep its refresh token only while the session it was issued in, the browser's
session for its client, is valid, and at most 8 hours after the sign-in; one with `offline_access` SHALL keep it for 30 days after its last use and at most 90 days after the code exchange, except a device sign-in with `offline_access`, made by the device flow, which SHALL keep it for `IDP_DEVICE_TOKEN_IDLE` (default 90 days) after its last use and at most `IDP_DEVICE_TOKEN_MAX` (default 365 days) after the first exchange of the device code, both judged at each use by the limits in force then. A refresh SHALL issue an access token and an ID token carrying the
sign-in's original `auth_time`, `amr` and `sid`, and the `acr` the token format computes under the
client's effective requirement at the time of the refresh. A `scope` parameter on a refresh SHALL narrow the new
tokens' scope and SHALL be refused with `invalid_scope` if it names a scope not granted. A session signed
in again or stepped up by the same user keeps its id, so the sign-ins made in it SHALL stay with it and
their `sid` SHALL stay the same.
When a user becomes inactive, every sign-in of that user SHALL be revoked and SHALL NOT become valid again
when the user is re-enabled. Every new password, every deletion of a password and every factor added, replaced or removed SHALL revoke every sign-in of that user made with `offline_access`, including those made in a session
that stays, and every sign-in made in a session the change ends; the user's other sign-ins SHALL keep depending only on their session. Every explicit end of a session SHALL revoke the sign-ins made in it, except device sign-ins with `offline_access`, which SHALL stay and SHALL keep the `sid` of the ended session. Ended sign-ins SHALL be deleted by a periodic purge.

#### Scenario: Rotation
- **WHEN** the client `wiki` refreshes with its refresh token
- **THEN** the response carries a new refresh token, and the one used is refused afterwards

#### Scenario: Replayed refresh token
- **WHEN** an old refresh token of a sign-in is presented after it was rotated
- **THEN** it is refused, and the sign-in's current refresh token is refused as well

#### Scenario: Online sign-in ends with the session
- **WHEN** alice signed in to `wiki` without `offline_access` and her session for `wiki` then ends after 8 idle hours
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Offline sign-in outlives the session
- **WHEN** alice signed in to `wiki` with `offline_access` and her session for `wiki` then ends after 8 idle hours
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Signing out of My profile leaves the wiki
- **WHEN** alice signed in to `wiki` without `offline_access` and then signs out of My profile
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Step-up for one app keeps another app's online sign-in
- **WHEN** alice is signed in to `wiki` without `offline_access`, and `grafana` sends her through `/login` and its step-up with `acr_values=mfa`
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Re-enabled user's offline sign-in stays revoked
- **WHEN** alice signed in to `wiki` with `offline_access`, and her account is disabled and then re-enabled
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Factor removal ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and to `grafana` without it, and then removes her authenticator app in My profile
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`, and so is `grafana`'s, its session having ended with the removal

#### Scenario: Online sign-in of the session that stays
- **WHEN** alice holds an online sign-in of `wiki` made in her session for `wiki`, and signs in again for `wiki` in that browser, adding a passkey at that sign-in's enrolment step
- **THEN** her session for `wiki` keeps its id, and `wiki`'s next refresh succeeds

#### Scenario: Password change ends the other sessions' sign-ins
- **WHEN** alice signed in to `wiki` without `offline_access` on her laptop, and sets a new password on her phone
- **THEN** the sign-in of `wiki` made on the laptop is revoked, and `wiki`'s access token of it is refused at userinfo

#### Scenario: Device sign-in outlives a sign-out
- **WHEN** alice allowed `kubectl`'s device authorization for `openid offline_access` in her session for `kubectl`, `kubectl` exchanged the device code, and alice then signs out of that session
- **THEN** `kubectl`'s next refresh succeeds, and userinfo accepts the access token it returns

#### Scenario: Browser sign-in with offline_access ends at the sign-out
- **WHEN** alice signed in to `wiki` with `offline_access` by the authorization code grant and then signs out of her session for `wiki`
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Device sign-in without offline_access ends at the sign-out
- **WHEN** alice allowed `tv`'s device authorization for `openid` and then signs out of the session she allowed it in
- **THEN** `tv`'s next refresh is refused with `invalid_grant`

#### Scenario: Password change ends a device sign-in whose session is gone
- **WHEN** alice allowed `kubectl` for `openid offline_access`, signed out of that session, and then sets a new password
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

#### Scenario: Disabled user's device sign-in
- **WHEN** alice allowed `kubectl` for `openid offline_access`, signed out of that session, and her account is then disabled
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

#### Scenario: Device sign-in unused for 80 days
- **WHEN** `kubectl` exchanged alice's device code for `openid offline_access` and refreshes for the first time 80 days later
- **THEN** the refresh succeeds

#### Scenario: Device sign-in unused for 91 days
- **WHEN** `kubectl` exchanged alice's device code for `openid offline_access` and refreshes for the first time 91 days later
- **THEN** the refresh is refused with `invalid_grant`

#### Scenario: Device sign-in after a year
- **WHEN** `kubectl` exchanged alice's device code for `openid offline_access`, refreshed every 80 days, and refreshes again on day 366
- **THEN** the refresh is refused with `invalid_grant`

#### Scenario: Shortened idle limit
- **WHEN** `kubectl` last refreshed 20 days ago and the idp is restarted with `IDP_DEVICE_TOKEN_IDLE=240h`
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

### Requirement: Client credentials
A confidential client allowed `client_credentials` SHALL obtain an access token for itself, whose subject
is the client's object id, without an ID token, a refresh token or user claims. Any other client SHALL be
refused with `unauthorized_client`.

#### Scenario: Machine token
- **WHEN** the confidential client `backup-job`, allowed `client_credentials`, requests a token
- **THEN** the response carries an access token whose `sub` is the client's id and no `id_token` or `refresh_token`

#### Scenario: Public client asks for a machine token
- **WHEN** a public client requests a token with `grant_type=client_credentials`
- **THEN** the response is refused with `unauthorized_client`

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

### Requirement: Signing keys
Signing keys SHALL be RSA keys of 2048 bits whose private part is stored only encrypted under the key
encryption key, bound to its key id. Each key SHALL sign during one 30-day window of a fixed schedule
derived from the clock alone, and SHALL be published from 7 days before its window until 1 day after it.
The signing key SHALL be chosen by the current time alone. The binary SHALL ensure a key for the current
window before serving, and keys for later windows in time to publish them; concurrent creation by several
replicas SHALL yield one key per window. Keys past their publication SHALL be deleted. `GET /oauth2/jwks`
SHALL publish the public part of every published key, and nothing else.

#### Scenario: Next key published early
- **WHEN** the current window ends in 6 days
- **THEN** the JWKS contains the current key and the key of the next window, and tokens are signed by the current one

#### Scenario: Retired key still published
- **WHEN** a key's window ended 12 hours ago
- **THEN** the JWKS still contains it

#### Scenario: Two replicas start at once
- **WHEN** two replicas start at the same time against a database without signing keys
- **THEN** one key exists for the current window

### Requirement: UserInfo
`GET` and `POST /oauth2/userinfo` SHALL take an access token in the `Authorization: Bearer` header or, on a
`POST` with a form-encoded body, in its `access_token` parameter, and SHALL return `sub` and the claims of
the token's scopes, read from the directory at the time of the request. A token given both ways SHALL be
answered with 400 and `invalid_request`; the query string SHALL NOT be read. A missing, invalid or
expired token, a token issued by client credentials, a token whose sign-in no longer exists or, made without `offline_access`, whose session has ended, a token whose client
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

#### Scenario: Session ended without a sign-out
- **WHEN** alice signed in to `wiki` without `offline_access`, her session for `wiki` ends after 8 idle hours, and `wiki` calls userinfo with her unexpired access token
- **THEN** the response is 401 with `error="invalid_token"`

### Requirement: Revocation
`POST /oauth2/revoke` SHALL revoke the sign-in of a refresh token presented by the client it was issued to,
when it is the sign-in's current refresh token. It SHALL answer 200, changing nothing, also for an unknown
or replaced token, another client's token and an access token.

#### Scenario: Revoked refresh token
- **WHEN** `wiki` revokes its refresh token
- **THEN** a later refresh with it is refused with `invalid_grant`

### Requirement: Introspection
`POST /oauth2/introspect` SHALL be available to confidential clients only. It SHALL answer `active: true`
with `sub`, `client_id`, `scope`, `exp`, `iat` and `token_type` for an unexpired access token of the idp and
for a refresh token of the calling client, after checking the user's activity and admission as at a
refresh, for a user's access token that its sign-in still exists and, made without `offline_access`, that its session is valid, and that the token's client still exists, was created before the token and still allows the grant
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

#### Scenario: Session ended
- **WHEN** alice's session for `wiki`, in which she signed in without `offline_access`, has ended, and `wiki-api` introspects her unexpired access token
- **THEN** the response is exactly `{"active": false}`

### Requirement: RP-initiated logout
`GET /oauth2/logout` SHALL take an optional `id_token_hint`, `client_id`, `post_logout_redirect_uri` and
`state`. A `client_id` over 64 characters, or a `post_logout_redirect_uri` or `state` over 512, SHALL be
answered with an error page in the default theme before the hint is checked or a client is looked up; an
`id_token_hint` SHALL be bounded by the request's own limits alone. An ID token hint SHALL be accepted only
when signed by a published key of the idp, expired or not. A post-logout redirect URI SHALL be honoured
only when it is registered for the client named by the hint or by `client_id`, which SHALL agree when both
are given. A request failing any of these checks SHALL be answered with an error page, and nothing SHALL
end.

The sign-out target SHALL be the post-logout redirect URI with `state`, or without one the signed-out
page: `/login` with `noresume=1` and `signedout=1`, the sign-in page saying that the user has been signed
out. A request naming a client SHALL name a session: with a hint, the browser's session for the hint's
audience whose id is the hint's `sid`; without one, the browser's session for `client_id`. A request
naming neither a hint nor `client_id` SHALL name every valid session the browser holds. A request that
names no session the browser holds SHALL end nothing and redirect to the sign-out target. Otherwise the
user SHALL always be asked, with a form protected like every sign-out form, to sign out or to cancel:
headed by the question naming the client ("Sign out of Harbor?"), or, naming every session, by the
question naming the idp by its theme's wordmark ("Sign out of PicoIDP?") and saying that every
application in this browser is signed out. Signing out SHALL delete the sessions named, revoke every sign-in made in them, except device sign-ins with `offline_access`, which SHALL stay, and redirect to the sign-out target. Cancelling SHALL end nothing and redirect to the
post-logout redirect URI with `state`, or to My profile (`/profile/`) without one. Neither SHALL touch the
browser's sessions not named or its remembered sign-in; the session cookie SHALL be cleared only when the
browser then holds no valid session.

#### Scenario: Logout with a hint
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her session for `wiki`, its registered post-logout URI and `state=abc`, and she chooses "Sign out"
- **THEN** her session for `wiki` ends, `wiki`'s refresh token from that session is refused, her session for My profile is valid, and the response redirects to that URI with `state=abc`

#### Scenario: Cancel
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her session for `wiki` and its registered post-logout URI, and she chooses "Cancel"
- **THEN** her session for `wiki` and `wiki`'s refresh token from it remain, and the response redirects to that URI

#### Scenario: Crafted logout link
- **WHEN** a page on another site sends alice's browser to `/oauth2/logout?client_id=wiki`
- **THEN** the response is the confirmation page, and her session for `wiki` remains until she chooses "Sign out"

#### Scenario: Hint after a step-up
- **WHEN** alice's session for `wiki` was stepped up after the ID token was issued, and `wiki` sends her to `/oauth2/logout` with that ID token
- **THEN** the hint names her session for `wiki`, and she is asked to sign out of `wiki`

#### Scenario: Hint of a session the browser does not hold
- **WHEN** `wiki` sends a browser to `/oauth2/logout` with an ID token whose `sid` names no session of that browser, and its registered post-logout URI
- **THEN** nothing ends and the response redirects to that URI without a form

#### Scenario: Unregistered post-logout URI
- **WHEN** a logout request names `post_logout_redirect_uri=https://evil.example/`
- **THEN** the response is an error page and the session remains

#### Scenario: Post-logout URI without a client
- **WHEN** a signed-in browser opens `/oauth2/logout` with a `post_logout_redirect_uri` and `state` but neither `id_token_hint` nor `client_id`
- **THEN** the response is an error page and the session remains

#### Scenario: Forged hint
- **WHEN** a logout request carries an `id_token_hint` not signed by a published key of the idp
- **THEN** the response is an error page and the session remains

#### Scenario: No hint
- **WHEN** alice, whose browser holds a session for `wiki`, opens `/oauth2/logout?client_id=wiki` without `id_token_hint`
- **THEN** the response is a page asking to confirm the sign-out of `wiki`, and the session remains until confirmed

#### Scenario: Nothing named
- **WHEN** alice, whose browser holds sessions for My profile and `wiki`, opens `/oauth2/logout?state=abc` and chooses "Sign out" on the page asking "Sign out of PicoIDP?"
- **THEN** both sessions end, `wiki`'s refresh token from its session is refused, the cookie is cleared, and the response redirects to `/login?noresume=1&signedout=1`, which says she has been signed out

#### Scenario: Nothing named while signed out
- **WHEN** a browser without a session opens `/oauth2/logout?state=abc`
- **THEN** the response redirects to `/login?noresume=1&signedout=1` without a form

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

#### Scenario: Sign-out without a post-logout URI while remembered
- **WHEN** alice, remembered, is sent by `wiki` to `/oauth2/logout` with an ID token of her session for `wiki` and no post-logout URI, and chooses "Sign out"
- **THEN** her session for `wiki` ends, her remembered sign-in is still valid, and the response redirects to `/login` with `noresume=1` and `signedout=1`, which shows her card and does not resume

#### Scenario: Logout keeps a device sign-in
- **WHEN** alice allowed `kubectl`'s device authorization for `openid offline_access` in her session for `kubectl`, and `kubectl` signs her out through `/oauth2/logout` naming that session
- **THEN** `kubectl`'s next refresh succeeds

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

### Requirement: Sign-in policy
The idp SHALL keep one server-wide sign-in setting, with these fields and built-in values:

- `passkey_first_factor`, whether a passkey whose answer carries user verification signs in on its own;
  built-in false;
- `second_factor_required`, whether every sign-in needs a second factor; built-in true;
- `second_factor_methods`, the second-factor methods users may enrol and that count, a set of `totp`
  (authenticator app) and `passkey`; built-in both;
- `second_factor_user_verification`, whether a passkey counts as second factor only with user
  verification; built-in false;
- `mail_fallback`, whether a mailed code stands in as second factor for a user holding no factor that
  counts for the target; built-in false;
- the admin app's fields of the effective sign-in requirement; built-in a second factor required, the
  server's methods and nothing else; `admin_require_second_factor` is set only by configuration;
- the sign-up fields of the `signup` capability.

The password SHALL always be on as a first factor.

A sign-in SHALL store with its session and every grant made from it the kinds of factor it checked:
`password`; `totp`; `recovery` for a recovery code; `passkey` for a passkey after the password, with
`passkey_uv` besides when that answer carried user verification; `passkey_alone` for a passkey alone whose
answer carried user verification while `passkey_first_factor` is on; and `mail` for a mailed second-factor
code. A passkey alone without user verification SHALL create no session, and no session or grant SHALL be
stored without `password` or `passkey_alone`.

Every judgement of a sign-in SHALL compare its stored kinds with the effective requirement of its target
at that time and SHALL NOT read its methods. A kind SHALL count as a second factor for a requirement:
`totp` and `recovery` while `totp` is among its methods; `passkey` while `passkey` is, and only together
with `passkey_uv` where the requirement asks user verification; and `mail` while it accepts the mail
fallback. `passkey_alone` SHALL meet a requirement exactly when that accepts a passkey alone; otherwise a
sign-in without `password` SHALL meet nothing; one with a kind that counts SHALL meet the requirement; one
with none SHALL meet it only while it requires no second factor.

A code exchange or a refresh of a sign-in that does not meet its client's effective requirement at that
time SHALL be refused with `invalid_grant` without revoking the sign-in, and introspecting the refresh
token of such a sign-in SHALL answer `{"active": false}`. Switching `passkey_first_factor` off SHALL end,
in the same transaction, every session and grant made without a password; while it is off, the binary
SHALL end them at start as well.

A setting stored before these fields SHALL carry over: an empty `second_factors` as no second factor
required, both methods and no mail fallback; any other as a second factor required, its methods without
`mail`, and the mail fallback exactly when it named `mail`; `passkey_sign_in` as `passkey_first_factor`;
an unset field as unset.

#### Scenario: Nothing set
- **WHEN** no sign-in setting is stored or configured
- **THEN** a second factor is required, the authenticator app and the passkey count with or without user verification, there is no mail fallback, passkeys cannot sign in on their own, and the admin app adds nothing to requiring a second factor

#### Scenario: Kinds stored
- **WHEN** alice signs in with her password alone, then with her password and an authenticator code, then with her password and her security key touched without user verification, then with her password and her synced passkey and its fingerprint
- **THEN** the sessions' factors are `password`, `password totp`, `password passkey` and `password passkey passkey_uv`

#### Scenario: Passkey alone with user verification
- **WHEN** `passkey_first_factor` is on and alice signs in with her synced passkey alone and its biometric
- **THEN** the session's factors are `passkey_alone`

#### Scenario: Only a passkey counts
- **WHEN** `second_factor_methods` is `[passkey]`, `passkey_first_factor` is off, and alice holds a session of `password passkey`
- **THEN** her authorization for crm is answered with a code

#### Scenario: Refresh after a method was switched off
- **WHEN** alice signed in to crm with `offline_access` with her password and TOTP code, a second factor is required, and `second_factor_methods` is then set to `[passkey]`
- **THEN** crm's next refresh is refused with `invalid_grant`, and introspecting its refresh token answers `{"active": false}`

#### Scenario: Method switched on again
- **WHEN** `second_factor_methods` of the case above is set back to `[totp, passkey]` before the refresh token expires
- **THEN** crm's next refresh with that token succeeds

#### Scenario: Refresh after the client was tightened
- **WHEN** alice signed in to GitLab with `offline_access` with her password alone while nothing required a second factor, and GitLab's `require_second_factor` is then switched on
- **THEN** GitLab's next refresh is refused with `invalid_grant`

#### Scenario: Recovery codes follow the authenticator app
- **WHEN** alice holds a session of `password recovery`, a second factor is required, and `second_factor_methods` is set to `[passkey]`
- **THEN** her session no longer meets the setting

#### Scenario: Mail fallback switched off
- **WHEN** carl holds a session of `password mail` with a refresh token of wiki, a second factor is required, and `mail_fallback` is switched off
- **THEN** wiki's next refresh is refused with `invalid_grant`

#### Scenario: Code in flight
- **WHEN** a code is issued to crm for a session of `password` while `second_factor_required` is off, and it is switched on before the code is exchanged
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Passkey sign-in switched off
- **WHEN** alice holds a session made with her passkey alone and a refresh token of crm made in it, bob a session of his password and his passkey, and an administrator switches `passkey_first_factor` off
- **THEN** alice's session and crm's refresh token have ended, and bob's session is still valid

#### Scenario: Switched off by configuration
- **WHEN** the stored `passkey_first_factor` is on, alice holds a session made with her passkey alone, and the binary restarts with `IDP_SETTING_PASSKEY_FIRST_FACTOR=false`
- **THEN** alice's session has ended

#### Scenario: Methods not judged
- **WHEN** alice's session's methods are `pwd hwk mfa` and its factors `password passkey`, a second factor is required, and `second_factor_methods` is `[totp]`
- **THEN** her session does not meet the setting

#### Scenario: Setting carried over
- **WHEN** the stored setting held `second_factors` `totp,mail` and `passkey_sign_in` true before the upgrade
- **THEN** afterwards `second_factor_required` is on, `second_factor_methods` is `[totp]`, `mail_fallback` is on, `passkey_first_factor` is on and `second_factor_user_verification` is unset

#### Scenario: Mail-only setting carried over
- **WHEN** the stored setting held `second_factors` `mail` before the upgrade, and bob, an administrator who holds only a TOTP secret, signs in for the admin app
- **THEN** the sign-in asks his TOTP code, offers "Email me a code instead" since no method counts, completes with a session of `password totp mail`, and the admin app is then served without another form

#### Scenario: No second factor carried over
- **WHEN** the stored setting held an empty `second_factors` before the upgrade
- **THEN** afterwards `second_factor_required` is off, `second_factor_methods` is `[totp, passkey]` and `mail_fallback` is off

### Requirement: Refused token requests
A refused token request or device authorization request SHALL be logged with its error code, its reason,
its grant type when that is one the token endpoint supports, and its client when the request identified an
existing client; `invalid_client` at warning level. A device authorization request refused by its limit per
client address SHALL be logged once per address and limit window, without a client. A sign-in
revoked by a refused token request or a refused admin sign-in SHALL be logged with the reason, the client
that presented the code or token, and the user. These lines SHALL carry nothing else taken from the
request.

#### Scenario: Wrong client secret
- **WHEN** `wiki` exchanges a code at `POST /oauth2/token` with a wrong `client_secret`
- **THEN** the refusal is logged with `invalid_client` and `wiki`, and the log contains neither the submitted secret nor the code

#### Scenario: Unknown client id
- **WHEN** a token request names a `client_id` that matches no client
- **THEN** the refusal is logged without that `client_id`

#### Scenario: Code presented by another client
- **WHEN** `grafana` presents an authorization code issued to `wiki` for alice
- **THEN** the request is refused with `invalid_grant`, and the revoked sign-in is logged with `grafana` as presenter and alice's user id

#### Scenario: Replayed refresh token
- **WHEN** a replaced refresh token of alice's sign-in at `wiki` is presented
- **THEN** the revoked sign-in is logged with the reason that the refresh token was already used

#### Scenario: Device authorization with a wrong secret
- **WHEN** `deploy-cli` posts a device authorization request with a wrong secret
- **THEN** the refusal is logged at warning level with `invalid_client` and `deploy-cli`, and the log does not contain the secret

#### Scenario: Device authorizations over the limit
- **WHEN** 100 device authorization requests arrive from one client address within a minute
- **THEN** one refusal by the limit is logged

#### Scenario: Device poll
- **WHEN** `kubectl` polls with the device code of a pending authorization
- **THEN** the refusal is logged with `authorization_pending`, the device grant and `kubectl`, and the log does not contain the device code

### Requirement: Client logo
A client SHALL have no logo or one uploaded image; uploading a logo SHALL replace the previous one, and
removing it SHALL remove it. A logo given by name SHALL be refused naming `logo`; a name stored by an
earlier release SHALL count as no logo. An uploaded logo SHALL be accepted under the
rules of theme images for format, recognition by decoding, upload size, pixel limits, the order of checks
and normalising one image at a time, SHALL be scaled down, keeping its aspect ratio and never scaling up,
to fit 256×256 pixels, and SHALL be stored only as the idp's own encoder produces it from the pixels: as
JPEG when uploaded as JPEG and as PNG otherwise. A refused image SHALL leave the previous logo in place.
Every change of a logo SHALL be recorded as a `client.update` event naming `logo` with its old and new
value, an uploaded image by its format and byte size and, when new, its pixel size, never its data.
Deleting a client SHALL delete its uploaded logo.

#### Scenario: Logo by name
- **WHEN** the logo of `wiki` is set to `confluence`
- **THEN** it is refused naming `logo`, and the logo of `wiki` is unchanged

#### Scenario: Name stored by an earlier release
- **WHEN** `jellyfin`'s stored logo is the name `jellyfin`
- **THEN** `jellyfin` has no logo URL, and the pages and apps show the generic application icon for it

#### Scenario: Upload fitted
- **WHEN** a 1024×1024 PNG is uploaded as the logo of `immich`, which has an uploaded logo
- **THEN** `immich`'s logo is a PNG of 256×256 pixels and no longer the previous one

#### Scenario: Upload refused
- **WHEN** an SVG document is uploaded as the logo of `wiki`, which has an uploaded logo
- **THEN** it is refused naming `logo`, and the previous image remains

### Requirement: Client logo files
The idp SHALL serve without authentication a client's uploaded logo at `GET /client-logos/{client object
id}` with its stored content type, an entity tag derived from its content and `Cache-Control: no-cache`;
a query string SHALL NOT change the response. It SHALL be served with `X-Content-Type-Options: nosniff`,
a Content-Security-Policy that sandboxes them, and `Cross-Origin-Resource-Policy: same-origin`. A client
without an uploaded logo and any other id SHALL be answered with 404. A client's logo URL SHALL be
host-relative: the uploaded logo's file with a version parameter derived from its content; a client
without a logo SHALL have none.

#### Scenario: Revalidated
- **WHEN** `wiki`'s uploaded logo is requested with `If-None-Match` carrying its current entity tag
- **THEN** the response is 304 without a body

#### Scenario: New upload, new URL
- **WHEN** `wiki`'s uploaded logo is replaced
- **THEN** `wiki`'s logo URL differs from the one before

#### Scenario: Client without an upload
- **WHEN** `GET /client-logos/{jellyfin}` is requested while `jellyfin` has no uploaded logo
- **THEN** the response is 404

### Requirement: Built-in admin client needs a recent proof
The authorization endpoint SHALL issue no code for the built-in client `idp-admin` to the admin app's
session when it meets the admin app's effective requirement but proved no factor its user holds within the last 5
minutes: it SHALL send the browser to "Confirm it's you" (`/login?enrol=proof`) with the canonical
request as the return target, or, with `prompt=none`, answer `login_required` on the redirect URI.
Other clients SHALL NOT ask for it.

#### Scenario: Right after a sign-in
- **WHEN** alice signed in for the admin app with her password and authenticator code 2 minutes ago and requests an authorization for `idp-admin`
- **THEN** a code is issued

#### Scenario: Later
- **WHEN** alice's session for the admin app last proved a factor 20 minutes ago and she requests an authorization for `idp-admin`
- **THEN** no code is issued and the browser is sent to `/login?enrol=proof&return=%2Foauth2%2Fauthorize%3F…`

#### Scenario: Other clients
- **WHEN** alice's session for `wiki` last proved a factor 20 minutes ago and she requests an authorization for `wiki`
- **THEN** a code is issued

### Requirement: Effective sign-in requirement
Every target of a sign-in SHALL have an effective requirement: the server's sign-in setting tightened by
the application, never loosened. For a directory client it SHALL be:

- a second factor required while `second_factor_required` or the client's `require_second_factor` is on;
- as methods, the server's `second_factor_methods`, narrowed to the client's `second_factor_methods` when
  that is not empty;
- user verification asked of a passkey while `second_factor_user_verification` or the client's
  `require_user_verification` is on;
- a passkey alone accepted while `passkey_first_factor` is on and the client's `refuse_passkey_alone` is
  off;
- the mail fallback accepted while `mail_fallback` is on and the client's `refuse_mail_fallback` is off.

The built-in admin client `idp-admin`, and with it the admin app, SHALL require a second factor unless
`admin_require_second_factor` is false, and SHALL be tightened in the same way by the setting's fields
`admin_second_factor_methods`, `admin_require_user_verification`, `admin_refuse_passkey_alone` and
`admin_refuse_mail_fallback`. A device confirmation (`/device/confirm?id=…`) of a stored, unexpired device
authorization SHALL have the effective requirement of that authorization's client. My profile, its API and
every other return target of the sign-in flow that is not an authorization request SHALL have the server's
setting itself as requirement.

An authorization request with `mfa` in `acr_values` SHALL prefer a second factor when its requirement
does not already require one and requiring one would not make it unmeetable. A preferred second factor
SHALL be required of a user who holds a factor of one of the requirement's methods, and SHALL NOT be
required of a user who holds none, neither by the sign-in nor by the authorization.

A requirement SHALL be unmeetable when it requires a second factor while it has no method, accepts no
passkey alone and accepts no mail fallback, and, whatever else it accepts, when the application's own
non-empty method list shares no method with the server's. A client that narrows the methods without
requiring a second factor SHALL have only its methods offered and counted.

#### Scenario: Application stricter than the server
- **WHEN** `second_factor_required` is off, GitLab has `require_second_factor` on, and bob holds a session of `password`
- **THEN** his authorization for GitLab does not issue a code, and his authorization for wiki does

#### Scenario: Application cannot loosen
- **WHEN** `second_factor_required` is on and Harbor has `require_second_factor` off
- **THEN** Harbor's effective requirement requires a second factor

#### Scenario: Methods narrowed
- **WHEN** a second factor is required, `second_factor_methods` is `[totp, passkey]`, Harbor's is `[passkey]`, and alice holds a session of `password totp`
- **THEN** her session does not meet Harbor's requirement and meets wiki's

#### Scenario: User verification asked
- **WHEN** GitLab has `require_second_factor` and `require_user_verification` on, and alice holds a session of `password passkey` from her security key touched without a PIN
- **THEN** her session does not meet GitLab's requirement, and a session of `password passkey passkey_uv` would

#### Scenario: Passkey alone refused
- **WHEN** `passkey_first_factor` is on, Harbor has `refuse_passkey_alone` on, and erin holds a session of `passkey_alone`
- **THEN** her session does not meet Harbor's requirement and meets wiki's

#### Scenario: Admin app requires a second factor
- **WHEN** `second_factor_required` is off and alice, who has a TOTP secret, holds a session of `password`
- **THEN** her session meets My profile's requirement and does not meet the admin app's

#### Scenario: Admin app made stricter
- **WHEN** `admin_second_factor_methods` is `[passkey]` and alice holds a session of `password totp`
- **THEN** her session does not meet the admin app's requirement

#### Scenario: My profile takes the server's setting
- **WHEN** `second_factor_required` is on and bob, who holds no second factor, signs in at `/login?return=/profile/security`
- **THEN** the sign-in adds a second factor before it creates his session

#### Scenario: Preferred second factor in the sign-in
- **WHEN** `second_factor_required` is off, `second_factor_methods` is `[totp]`, and a browser without a session is requested for wiki with `acr_values=mfa`
- **THEN** alice, who has a TOTP secret, is asked her code after her password, and bob, who has none, gets his session after his password without adding a second factor

#### Scenario: Device confirmation takes the client's
- **WHEN** `second_factor_required` is off, `kubectl` has `require_second_factor` on, and bob, who holds no second factor, signs in at `/login?return=/device/confirm?id=…` for a pending authorization of `kubectl`
- **THEN** the sign-in adds a second factor before it creates his session for `kubectl`

#### Scenario: Unmeetable after the server narrowed
- **WHEN** Harbor's `second_factor_methods` is `[passkey]`, `mail_fallback` is on, and the server's `second_factor_methods` is set to `[totp]`
- **THEN** Harbor's effective requirement is unmeetable

#### Scenario: Server asks user verification
- **WHEN** `second_factor_user_verification` is on, a second factor is required, and alice holds a session of `password passkey`
- **THEN** her session meets neither My profile's nor wiki's requirement, and a session of `password passkey passkey_uv` meets both

#### Scenario: Break-glass for the admin app
- **WHEN** `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` is set, `second_factor_required` is off, and alice holds a session of `password`
- **THEN** her session meets the admin app's requirement

### Requirement: Account choice for authorization
An authorization request SHALL ask for the account when its client has `ask_every_time` on or its
`prompt` includes `select_account`. A request that asks SHALL be answered from the browser's session for
its client only when it carries a valid choice mark for that session's user. Otherwise, once its
requirement is found meetable, it SHALL send the browser to `/login` with the request as return target,
keeping `max_age` as a sign-in without a session does, or, where the sign-in is forced, to `/login` with
`prompt=login` and the request without `max_age` as return target. With `prompt=none` it SHALL instead
redirect with `error=login_required` when the browser holds no valid session for the client or the
sign-in would be forced, and with `error=account_selection_required` otherwise.

A choice mark SHALL be the parameter `idp_chosen`, a value only the idp can make, bound to one user and to
the request without `idp_chosen`, `prompt=login` and `max_age`, valid for one hour, and made only on the
user's answer under the `authentication` capability; no response of the authorization endpoint SHALL make
one. A mark that does not verify, has expired or names another user than the session's SHALL be treated
as absent. A request answered on a valid mark SHALL be answered as a request that does not ask; every
return target it leads to, and the request the consent page's form carries, SHALL keep the mark. The mark
SHALL NOT be sent to the client.

A request that asks SHALL be refused with `invalid_request` ("request too long") when its return target
with `max_age` and a mark, as the pending sign-in flow stores it (JSON), would exceed the flow's return
limit of 1024 bytes.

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

### Requirement: Requested language
`/oauth2/authorize` and `/oauth2/logout` SHALL take an optional `ui_locales`, a space-separated list of
language tags in order of preference, as the application's hint for the language of the pages they lead
to. Its tags SHALL be taken one by one in the order given; malformed tags SHALL be skipped, and the first tag
that matches an offered language SHALL decide that language as the page language rules
state; a `ui_locales` that matches none, or is malformed, SHALL be ignored and SHALL NOT make the request
fail. The return target with which an authorization request reaches the sign-in SHALL carry, as
`ui_locales`, only the offered language matched, and no `ui_locales` when none matched. The sign-out
confirmation of `/oauth2/logout` SHALL keep the matched language through its form.

#### Scenario: Hint kept through the sign-in
- **WHEN** wiki's request carries `ui_locales=de-AT pt` and the browser holds no session for wiki
- **THEN** the browser is sent to `/login` with a return target carrying `ui_locales=de` and no other `ui_locales`, and the sign-in pages of that request are German unless a language is picked

#### Scenario: Order of the hint kept
- **WHEN** wiki's request carries `ui_locales=gsw en`
- **THEN** its pages are German, Swiss German matching German before English is considered

#### Scenario: Unmatched hint
- **WHEN** wiki's request carries `ui_locales=pt`, or `ui_locales=zh-TW`, or `ui_locales` of 2,000 characters naming no offered language
- **THEN** the request proceeds as without it, and its return target carries no `ui_locales`

#### Scenario: Sign-out in the hint's language
- **WHEN** Harbor sends a signed-in browser to `/oauth2/logout` with `client_id=harbor` and `ui_locales=de`, and the browser sends `Accept-Language: en`
- **THEN** the question "Sign out of Harbor?" is asked in German

### Requirement: Device authorization request
`POST /oauth2/device_authorization` SHALL start a device sign-in (RFC 8628) for a client allowed the grant
type `urn:ietf:params:oauth:grant-type:device_code` (the device grant). It SHALL authenticate the client as
the token endpoint does and SHALL answer as the token endpoint does under the protocol responses. A client
not allowed the device grant, and the built-in admin client `idp-admin` whatever its grant types, SHALL be
refused with `unauthorized_client`. Its scopes SHALL be filtered as an
authorization request's: unknown scopes ignored, `offline_access` dropped unless the client is allowed
`refresh_token`; a scope without `openid` SHALL be refused with `invalid_scope`. Every other parameter SHALL be
ignored. An accepted request SHALL store a pending device authorization and answer with its device code, its
user code, `verification_uri` (`/device` on the issuer), `verification_uri_complete` (the same with
`user_code`), `expires_in` 600 and `interval` 5. The device code SHALL be 256 random bits; the user code eight
random letters from `BCDFGHJKLMNPQRSTVWXZ`, written as two groups of four joined by a dash. Each SHALL be
stored only as a hash, unique among stored authorizations, and SHALL be valid for 10 minutes. At most 30
requests a minute SHALL be admitted per client address, on a count of their own; a further one SHALL be
answered with 429, `slow_down` and `Retry-After`, and SHALL store nothing.

#### Scenario: Started
- **WHEN** the public client `kubectl`, allowed the device grant and `refresh_token`, posts `client_id=kubectl&scope=openid offline_access calendar`
- **THEN** the response is 200 with a `device_code`, a `user_code` such as `KDRT-WQPL`, `verification_uri` `https://www.idp.acmealias.org/device`, `verification_uri_complete` `https://www.idp.acmealias.org/device?user_code=KDRT-WQPL`, `expires_in` 600 and `interval` 5, and the authorization's scope is `openid offline_access`

#### Scenario: Client without the grant
- **WHEN** the client `wiki`, allowed `authorization_code` only, posts a device authorization request
- **THEN** it is refused with 400 and `unauthorized_client`, and nothing is stored

#### Scenario: Admin client
- **WHEN** a device authorization request names `client_id=idp-admin`
- **THEN** it is refused with 400 and `unauthorized_client`, and nothing is stored

#### Scenario: No openid
- **WHEN** `kubectl` posts a device authorization request with `scope=profile`
- **THEN** it is refused with 400 and `invalid_scope`

#### Scenario: offline_access without refresh_token
- **WHEN** the client `tv`, allowed the device grant but not `refresh_token`, requests `openid offline_access`
- **THEN** the authorization's scope is `openid`

#### Scenario: Wrong secret
- **WHEN** the confidential client `deploy-cli`, allowed the device grant, posts a device authorization request with a wrong secret
- **THEN** it is refused with 401 and `invalid_client`

#### Scenario: Codes stored hashed
- **WHEN** the table holding device authorizations is read
- **THEN** no column holds a device code or a user code in plain text

#### Scenario: Too many from one address
- **WHEN** a 31st device authorization request arrives from one client address within a minute of the first
- **THEN** it is refused with 429, `slow_down` and a `Retry-After` header, and nothing is stored

### Requirement: Device confirmation
`GET /device/confirm?id=…`, the target of a right user code, SHALL be answered only for the browser that
last entered that authorization's user code, as the device code page binds it; any other browser SHALL be
redirected to `/device` without anything else being looked at.

For that browser the confirmation SHALL be judged as an authorization request without `prompt`, `max_age`
or account choice, on the browser's session for the device authorization's client and under that client's
effective requirement and gate:

- an authorization that is unknown, expired or no longer pending, or whose client no longer allows the
  device grant, SHALL be answered with the expired page, saying that the code has expired or was already
  used;
- an unmeetable requirement SHALL be answered with a page saying that no second factor is enabled for the
  application;
- the outcomes that send the browser to `/login`, to the step-up or to an enrolment page, and the client
  gate's 403 page, SHALL be those of an authorization request, with the confirmation as return target;
- otherwise the response SHALL be the device confirmation page, whatever the client's consent setting and
  the user's stored consent.

None of these SHALL change the authorization. The page and the approval SHALL use the authorization's
scope filtered again against the client as it stands, as at the device authorization request.

Allow SHALL judge the confirmation again and answer with any outcome other than the page; otherwise it
SHALL, in one transaction: mark the authorization approved while it is pending and unexpired, else change
nothing and answer with the expired page; for a client that asks for consent, store the union of the
stored scopes and the scopes the page showed when that union covers the effective scopes, else change
nothing and show the page again; create a sign-in of the session for the client with the authorization's
scope, the session's authentication time, methods and factor kinds, valid until the authorization
expires; and record a `device.approve` event with the user as actor and target, the client as related
object and the scope as detail. Deny SHALL mark a pending, unexpired authorization denied and change
nothing else; for an authorization no longer pending or expired it SHALL change nothing and answer with
the expired page.

#### Scenario: Not signed in
- **WHEN** alice's browser holds no session for `kubectl` and opens the confirmation of a pending authorization of `kubectl`
- **THEN** the response redirects to `/login` with `/device/confirm?id=…` as return target, and the authorization stays pending

#### Scenario: Client requirement
- **WHEN** `kubectl` has `require_second_factor` on and alice, who has a TOTP secret, holds a session for `kubectl` of `password`
- **THEN** the confirmation redirects to the step-up with the confirmation as return target

#### Scenario: Not admitted
- **WHEN** `kubectl` lists the group `ops` and bob, who is not a member, opens the confirmation holding a session for `kubectl`
- **THEN** the response is the 403 page offering to sign out, and the authorization stays pending

#### Scenario: Implicit client still asks
- **WHEN** `kubectl` has `implicit_consent` on and alice opens the confirmation holding a valid session for `kubectl`
- **THEN** the response is the device confirmation page, and no code or token is issued until she chooses Allow

#### Scenario: Allowed
- **WHEN** alice chooses Allow on the confirmation page for `kubectl`'s authorization for `openid offline_access`
- **THEN** the authorization is approved, a sign-in of her session for `kubectl` exists with scope `openid offline_access`, and a `device.approve` event names her as actor and target and `kubectl` as related object

#### Scenario: Consent stored
- **WHEN** `notes-cli` asks for consent, alice has never allowed it, and she chooses Allow on its confirmation page showing Email
- **THEN** her stored consent for `notes-cli` is `email openid`

#### Scenario: Denied
- **WHEN** alice chooses Deny on the confirmation page
- **THEN** the authorization is denied, and no sign-in, consent or audit event is stored

#### Scenario: Forwarded confirmation link
- **WHEN** mallory enters her own pending authorization's user code at `/device` and sends the `/device/confirm?id=…` she is redirected to to alice, who opens it in her browser
- **THEN** alice's browser is redirected to `/device`, and the authorization stays pending and bound to mallory's browser

#### Scenario: refresh_token taken away meanwhile
- **WHEN** `kubectl`'s authorization for `openid offline_access` is pending, `refresh_token` is removed from `kubectl`, and alice chooses Allow
- **THEN** the page showed no Stay signed in row, and the sign-in made has scope `openid`

#### Scenario: Deny after another browser allowed
- **WHEN** alice's confirmation page is open in two tabs, she chooses Allow in one and then Deny in the other
- **THEN** the authorization stays approved and the second answer is the expired page

#### Scenario: Allowed twice
- **WHEN** two browsers choose Allow on the confirmation of one authorization at the same time
- **THEN** one approves it, the other is answered with the expired page, and one sign-in exists

#### Scenario: Expired while the page was open
- **WHEN** alice chooses Allow eleven minutes after the authorization was started
- **THEN** the response is the expired page and nothing is stored

### Requirement: Device access token request
The token endpoint SHALL accept the device grant with a `device_code`, answering in this order:

- a device code naming no stored authorization of the calling client: `invalid_grant`;
- an expired authorization: `expired_token`;
- a poll less than 5 seconds after the authorization's last admitted poll: `slow_down`, concurrent polls
  admitting at most one;
- a pending authorization: `authorization_pending`;
- a denied one: `access_denied`;
- an approved one: the exchange of the sign-in made at its approval, under the rules of an authorization
  code exchange without redirect URI and code verifier.

The first exchange SHALL answer as a code exchange does, the ID token without `nonce`; every later one
SHALL be refused with `invalid_grant` and SHALL revoke the sign-in; a sign-in that has ended SHALL be
refused with `invalid_grant`. The sign-in SHALL then be one of the confirming browser's session for the
client under every rule for sign-ins, its first exchange standing for the code exchange. Device
authorizations SHALL be deleted by a periodic purge once their expiry is more than one hour past.

#### Scenario: Waiting
- **WHEN** `kubectl` polls with the device code of a pending authorization, 5 seconds after its previous poll
- **THEN** the response is 400 with `authorization_pending`

#### Scenario: Polling too fast
- **WHEN** `kubectl` polls 2 seconds after its previous poll
- **THEN** the response is 400 with `slow_down`

#### Scenario: Two pollers
- **WHEN** two polls with one device code arrive at once at two replicas
- **THEN** at most one is answered other than `slow_down`

#### Scenario: Tokens after Allow
- **WHEN** alice allowed `kubectl`'s authorization from her session for `kubectl` made with her password and authenticator code, and `kubectl` polls
- **THEN** the response carries an access token, an ID token whose `sid` is that session's id, `amr` `["pwd","otp","mfa"]` and no `nonce`, and a refresh token

#### Scenario: Polled again after the tokens
- **WHEN** `kubectl` polls again with the device code that gave it tokens
- **THEN** it is refused with `invalid_grant`, and the refresh token it was given no longer works

#### Scenario: Denied
- **WHEN** alice chose Deny and `kubectl` polls
- **THEN** the response is 400 with `access_denied`

#### Scenario: Expired
- **WHEN** `kubectl` polls 30 seconds after its authorization expired
- **THEN** the response is 400 with `expired_token`

#### Scenario: Another client's device code
- **WHEN** the client `tv` polls with a device code issued to `kubectl`
- **THEN** it is refused with `invalid_grant`

#### Scenario: Session ended before the poll
- **WHEN** alice allowed `kubectl` for `openid`, and ends her session for `kubectl` in My profile before `kubectl` polls
- **THEN** the poll is refused with `invalid_grant`

#### Scenario: Ended from My profile
- **WHEN** `kubectl` holds a refresh token of alice's device sign-in for `openid offline_access`, and she ends her session for `kubectl` in My profile
- **THEN** `kubectl`'s next refresh is refused with `invalid_grant`

#### Scenario: Replayed after expiry
- **WHEN** `kubectl` polls again with the device code that gave it tokens, 30 seconds after the authorization expired
- **THEN** the response is 400 with `expired_token`

#### Scenario: Purged
- **WHEN** the purge runs two hours after an authorization expired
- **THEN** that authorization is deleted

### Requirement: Device result page
The page answering a device confirmation with Allow or Deny SHALL be a notice page without a way-on button. An allowed device SHALL be answered with a check mark and its message; a denied one
with the information mark and its message. The expired and unmeetable pages keep their way on.

#### Scenario: Allowed
- **WHEN** alice chooses Allow on the confirmation page for `kubectl`
- **THEN** the page shows a check mark and the message that the device is signed in, and has no way-on button

#### Scenario: Denied
- **WHEN** alice chooses Deny on the confirmation page for `kubectl`
- **THEN** the page shows the message that the device was not signed in, and has no way-on button

