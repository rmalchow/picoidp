## ADDED Requirements

### Requirement: Account choice
An authorization whose client is set to ask every time, or that carries `prompt=select_account`, SHALL,
when it arrives with a valid session that neither `prompt=login` nor `max_age` sends to the sign-in,
first show "Continue as" naming the session's user by display name and username, with "Continue" and
"Use a different account", before the second-factor need, the client gate or consent are judged. The
choice SHALL be one form posted to `POST /oauth2/choose`, carrying the request sealed by the idp and bound
to the session, protected like the sign-out form. A sign-in completed for an authorization request, a
step-up completed for one, and an answered choice SHALL mark that request as chosen for that user in
that browser, and a request so marked SHALL NOT show the choice again. "Continue" SHALL be answered as
the authorization request would be answered with the choice taken as answered; "Use a different account"
SHALL keep the session aside as the session kept aside requirement says. With `prompt=none`, a request
that would show the choice SHALL redirect with `error=account_selection_required`. The built-in client
`idp-admin` SHALL never show it.

#### Scenario: Asked although signed in
- **WHEN** `harbor` asks every time and alice, holding a valid session, is sent to it
- **THEN** the page says "Continue as Alice Smith (alice)" with "Continue" and "Use a different account", and no code is issued yet

#### Scenario: Continue
- **WHEN** alice chooses "Continue" on that page
- **THEN** a code is issued for alice without a sign-in

#### Scenario: Not asked again after a step-up
- **WHEN** a second factor is required, alice holds a session of `password`, chooses "Continue" for `harbor`, and completes the step-up
- **THEN** a code is issued without the choice being shown again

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
- **WHEN** `harbor` asks every time, does not admit alice, and admits `deploy-bot`
- **THEN** alice sees the choice and not the 403 page

### Requirement: Session kept aside
"Use a different account" SHALL keep the browser's session aside, sealed and bound to the authorization
request, and SHALL send the browser to the sign-in with that request as return target; a valid session
already kept aside SHALL NOT be replaced. A sign-in whose return target is that request SHALL NOT end the
session kept aside and SHALL NOT be locked to its user; any other sign-in SHALL drop it and replace the
browser's session as always. The sign-in pages for that request, sign-up included, SHALL offer "Remember
me in this browser", off by default; posting a form with it ticked SHALL drop the session kept aside, so
that the sign-in replaces it. While it is kept aside, the pages of that authorization SHALL act on the
browser's new session, and a step-up SHALL never consult the session kept aside. The session kept aside
SHALL be restored as the browser's session when that authorization ends in a redirect to the client;
before an authorization, consent or choice request for another authorization is answered; and on any
page navigation outside the sign-in pages, the sign-out page and those endpoints. Requests for files,
images and the API SHALL leave it aside. Sign-out during the swap SHALL end the browser's new session
and then restore the session kept aside. A restored session that is no longer valid SHALL be dropped
instead. The new session SHALL stay valid but no longer held by the browser.

#### Scenario: Different account
- **WHEN** alice chooses "Use a different account" and signs in as `deploy-bot`
- **THEN** a code is issued for `deploy-bot`, the browser holds alice's session again with its cookie value unchanged, and `/profile/` shows alice

#### Scenario: Offered again next time
- **WHEN** alice signed in as `deploy-bot` that way without ticking "Remember me in this browser", and later `harbor` is opened again
- **THEN** the choice offers "Continue as Alice Smith (alice)"

#### Scenario: Different account remembered
- **WHEN** alice chooses "Use a different account", ticks "Remember me in this browser" and signs in as `deploy-bot`
- **THEN** a code is issued for `deploy-bot`, alice's session has ended, and the next authorization for `harbor` offers "Continue as" `deploy-bot`

#### Scenario: Files of the sign-in leave it aside
- **WHEN** after "Use a different account" the sign-in page, its style sheet, its fonts and the client logo are loaded
- **THEN** alice's session stays aside and the browser's session is unchanged

#### Scenario: Second factor and consent for the other account
- **WHEN** a second factor is required, `harbor` is not implicit, and `deploy-bot` signs in with his password and authenticator code and chooses Allow
- **THEN** the consent is stored for `deploy-bot`, the code is issued for `deploy-bot`, and alice's session is restored

#### Scenario: Not admitted, then elsewhere
- **WHEN** `harbor` does not admit `carol`, alice chooses "Use a different account" and signs in as `carol`, and then opens `/profile/`
- **THEN** the 403 page was shown for `carol`, and `/profile/` shows alice

#### Scenario: Sign-out during the swap
- **WHEN** `carol`'s 403 page is shown after "Use a different account" and the user signs out from it
- **THEN** `carol`'s session ends and the browser holds alice's session again

#### Scenario: Another application meanwhile
- **WHEN** `deploy-bot`'s consent page for `harbor` is open after "Use a different account", and `wiki` sends the browser to `/oauth2/authorize`
- **THEN** alice's session is restored first, and `wiki` gets a code for alice

#### Scenario: Asked again while swapped
- **WHEN** after "Use a different account" for `harbor`, `harbor` is opened in a second tab and "Use a different account" is chosen there
- **THEN** alice's session is restored first and kept aside again, and `deploy-bot`'s session is not kept aside in its place

#### Scenario: Other sign-in drops it
- **WHEN** after "Use a different account" the user opens `/login?return=/profile/` and signs in as bob
- **THEN** alice's session is ended as by any sign-in, and `/profile/` shows bob

#### Scenario: Alice kept valid
- **WHEN** the sign-in as `deploy-bot` completes without "Remember me in this browser"
- **THEN** alice's next authorization for `wiki`, which does not ask every time, issues a code for alice without a sign-in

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
`invalid_request`; `consent` and `select_account` SHALL be handled as the consent and account choice requirements say,
and other `prompt` values SHALL be ignored. An admitted request SHALL, once its account choice and its
consent are satisfied, redirect with `code`, `state`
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

### Requirement: Consent
An authorization for a client whose consent is not implicit SHALL, once the sign-in, the client gate and
the second-factor need are satisfied and before a code is issued, ask the user's consent unless the
user's stored consent for that client covers every effective scope of the request: the granted scopes
without `groups` while the client does not send groups. The page SHALL show the client band, the user's
name with "Not you?" leading to the sign-in with the request as return target, what each effective scope
gives the application in plain words, and "Allow" and "Deny" as one form posted to `POST
/oauth2/consent`, carrying the request sealed by the idp and bound to the session. The post SHALL be
answered as the authorization request would be answered at that time with the consent question and the
account choice taken as answered: where that answer is a code, Allow SHALL store for the user and the client the union of the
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

### Requirement: RP-initiated logout
`GET /oauth2/logout` SHALL take an optional `id_token_hint`, `client_id`, `post_logout_redirect_uri` and
`state`. A `client_id` over 64 characters, or a `post_logout_redirect_uri` or `state` over 512, SHALL be
answered with an error page in the default theme, before
the hint is checked or a client is looked up, and nothing SHALL end; an `id_token_hint` SHALL be bounded
by the request's own limits alone. A post-logout redirect URI SHALL be honoured only when it is registered for the client named by
the hint or by `client_id`, which SHALL agree when both are given; otherwise the response SHALL be an error
page and nothing SHALL end. An ID token hint SHALL be accepted only when signed by a published key of the
idp, expired or not; a hint that is not accepted SHALL be answered with an error page, and nothing SHALL
end. A signed-in user SHALL always be asked, with a form protected like every sign-out form, hint or no hint:
to sign out, and, when the request names a client, to stay signed in. Signing out SHALL delete the
session, revoke every sign-in made in it and clear the session cookie; staying signed in SHALL revoke
only the named client's sign-ins made in the session, keep the session and redirect to My profile
(`/profile/`). Signing out SHALL then redirect to the post-logout redirect URI with `state`, or to
`/login` without one. When the accepted hint's `sid` names a valid session this
browser left behind by restoring a session kept aside, the question and both answers SHALL concern that
session instead, and the request's session and its cookie SHALL stay unchanged; any other hint SHALL
leave the question on the request's session.

#### Scenario: Logout with a hint
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her current session, its registered post-logout URI and `state=abc`, and she chooses "Sign out"
- **THEN** her session ends, `wiki`'s refresh token from that session is refused, and the response redirects to that URI with `state=abc`

#### Scenario: Stay signed in
- **WHEN** `wiki` sends alice to `/oauth2/logout` with an ID token of her current session and its registered post-logout URI, and she chooses "Stay signed in"
- **THEN** her session remains and `crm` lets her in without a sign-in, `wiki`'s refresh token from that session is refused, and the response redirects to `/profile/`

#### Scenario: Unregistered post-logout URI
- **WHEN** a logout request names `post_logout_redirect_uri=https://evil.example/`
- **THEN** the response is an error page and the session remains

#### Scenario: Forged hint
- **WHEN** a logout request carries an `id_token_hint` not signed by a published key of the idp
- **THEN** the response is an error page and the session remains

#### Scenario: No hint
- **WHEN** a signed-in user opens `/oauth2/logout` without `id_token_hint`
- **THEN** the response is a page asking to confirm the sign-out, and the session remains until confirmed

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

#### Scenario: Logout of another account's session
- **WHEN** alice's browser session is current, `harbor` holds an ID token of `deploy-bot`'s session made through "Use a different account", sends the browser to `/oauth2/logout` with it, and "Sign out" is chosen
- **THEN** `deploy-bot`'s session ends and `harbor`'s refresh token from it is refused, and alice's session and cookie are unchanged
