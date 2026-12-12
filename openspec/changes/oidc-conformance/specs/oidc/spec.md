## MODIFIED Requirements

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether it asks for the
account at every authorization, whether its users' consent is implicit, whether it requires PKCE, and
optional token lifetimes. Every
redirect, post-logout and launch URL SHALL be an absolute URL without fragment, with scheme `https`, or
`http` when the host is `localhost` or a loopback address. The allowed grant types SHALL be a non-empty
subset of `authorization_code`, `refresh_token`, `client_credentials` and the device grant
`urn:ietf:params:oauth:grant-type:device_code`; `refresh_token` SHALL require `authorization_code` or the
device grant, and `client_credentials` SHALL require a confidential client. A public client SHALL require
PKCE. A client SHALL be accepted
without redirect URIs whatever its grant types. A lifetime outside its bounds SHALL be refused. Invalid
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

### Requirement: Authorization code
An authorization code SHALL be 256 random bits, stored only as a hash, valid for 60 seconds, usable once,
and bound to the client, the redirect URI and the code challenge of its request, if any. Its exchange
SHALL require the same client and the same `redirect_uri`; for a code with a challenge, a
`code_verifier` whose S256 hash equals it; for a code without, no `code_verifier` and a client that does
not require PKCE. It SHALL answer with an access token, an ID token, the token type `Bearer`, the
lifetime and the granted scope, and a refresh token when the client is allowed `refresh_token`. A failed
exchange of an issued code, and every exchange after the first, SHALL be refused with `invalid_grant` and
SHALL revoke the sign-in's refresh token.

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
- **THEN** it is refused with `invalid_grant`, and the refresh token of the first exchange no longer works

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
application in this browser is signed out. Signing out SHALL delete the sessions named, revoke every
sign-in made in them and redirect to the sign-out target. Cancelling SHALL end nothing and redirect to the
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
