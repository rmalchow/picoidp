## MODIFIED Requirements

### Requirement: Client settings
A client SHALL be confidential or public, and SHALL carry redirect URIs, post-logout redirect URIs, its
allowed grant types, an optional launch URL, an optional logo, a groups-claim mode, whether it asks for the
account at every authorization, whether its users' consent is implicit, and optional token lifetimes. Every
redirect, post-logout and launch URL SHALL be an absolute URL without fragment, with scheme `https`, or
`http` when the host is `localhost` or a loopback address. The allowed grant types SHALL be a non-empty
subset of `authorization_code`, `refresh_token`, `client_credentials` and the device grant
`urn:ietf:params:oauth:grant-type:device_code`; `refresh_token` SHALL require `authorization_code` or the
device grant, and `client_credentials` SHALL require a confidential client. A client SHALL be accepted
without redirect URIs whatever its grant types. A lifetime outside its bounds SHALL be refused. Invalid
settings SHALL be refused naming the field.

#### Scenario: Plain http redirect
- **WHEN** a client is saved with the redirect URI `http://wiki.example.org/callback`
- **THEN** it is refused naming the redirect URIs

#### Scenario: Public client with client credentials
- **WHEN** a public client is saved with the grant type `client_credentials`
- **THEN** it is refused naming the grant types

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
other than `code`, a scope without `openid`, a missing code challenge or a method other than `S256`, a
client not allowed `authorization_code`, a request object, a parameter given more than once, a
`response_mode` other than `query`, and a request too long to survive the sign-in. Unknown scopes SHALL be
ignored; `offline_access` SHALL be dropped unless the client is allowed `refresh_token`.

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
included; no other `acr_values` value SHALL be honoured. A request whose requirement is unmeetable SHALL
be answered, before any other check, by a redirect with `error=access_denied` saying that no second factor
is enabled for this application.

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
return target. When the user holds no such factor, the response SHALL be a page, without redirect, saying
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

### Requirement: Revocation
`POST /oauth2/revoke` SHALL revoke the sign-in of a refresh token presented by the client it was issued to,
when it is the sign-in's current refresh token. It SHALL answer 200, changing nothing, also for an unknown
or replaced token, another client's token and an access token.

#### Scenario: Revoked refresh token
- **WHEN** `wiki` revokes its refresh token
- **THEN** a later refresh with it is refused with `invalid_grant`

### Requirement: RP-initiated logout
`GET /oauth2/logout` SHALL take an optional `id_token_hint`, `client_id`, `post_logout_redirect_uri` and
`state`. A `client_id` over 64 characters, or a `post_logout_redirect_uri` or `state` over 512, SHALL be
answered with an error page in the default theme before the hint is checked or a client is looked up; an
`id_token_hint` SHALL be bounded by the request's own limits alone. An ID token hint SHALL be accepted only
when signed by a published key of the idp, expired or not. A post-logout redirect URI SHALL be honoured
only when it is registered for the client named by the hint or by `client_id`, which SHALL agree when both
are given. A request failing any of these checks SHALL be answered with an error page, and nothing SHALL
end.

The request SHALL name a session: with a hint, the browser's session for the hint's audience whose id is
the hint's `sid`; without one, the browser's session for `client_id`. The sign-out target SHALL be the
post-logout redirect URI with `state`, or `/login` with `noresume=1` without one. A request that names no
session the browser holds SHALL end nothing and redirect to the sign-out target. Otherwise the user SHALL always
be asked, with a form protected like every sign-out form and headed by the question naming the client
("Sign out of Harbor?"), to sign out or to cancel. Signing out SHALL delete that session, revoke every
sign-in made in it and redirect to the sign-out target. Cancelling SHALL end nothing and redirect to the
post-logout redirect URI with `state`, or to My profile (`/profile/`) without one. Neither SHALL touch the
browser's sessions for other applications or its remembered sign-in; the session cookie SHALL be cleared
only when the browser then holds no valid session.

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

#### Scenario: Forged hint
- **WHEN** a logout request carries an `id_token_hint` not signed by a published key of the idp
- **THEN** the response is an error page and the session remains

#### Scenario: No hint
- **WHEN** alice, whose browser holds a session for `wiki`, opens `/oauth2/logout?client_id=wiki` without `id_token_hint`
- **THEN** the response is a page asking to confirm the sign-out of `wiki`, and the session remains until confirmed

#### Scenario: Nothing named
- **WHEN** a signed-in browser opens `/oauth2/logout` without `id_token_hint` and without `client_id`
- **THEN** nothing ends and the response redirects to `/login` with `noresume=1`

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

#### Scenario: Sign-out without a post-logout URI while remembered
- **WHEN** alice, remembered, is sent by `wiki` to `/oauth2/logout` with an ID token of her session for `wiki` and no post-logout URI, and chooses "Sign out"
- **THEN** her session for `wiki` ends, her remembered sign-in is still valid, and the response redirects to `/login` with `noresume=1`, which shows her card and does not resume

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
setting itself as requirement. An authorization request with `mfa` in `acr_values` SHALL additionally
require a second factor.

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
