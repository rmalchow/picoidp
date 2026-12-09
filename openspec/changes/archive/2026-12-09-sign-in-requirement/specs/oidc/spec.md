## ADDED Requirements

### Requirement: Effective sign-in requirement
Every target of a sign-in SHALL have an effective requirement: the server's sign-in setting tightened
by the application, never loosened. For a directory client it SHALL be: a second factor required
while `second_factor_required` or the client's `require_second_factor` is on; as methods, the server's
`second_factor_methods`, narrowed to the client's `second_factor_methods` when that is not empty;
user verification asked of a passkey while `second_factor_user_verification` or the client's
`require_user_verification` is on; a passkey alone accepted while `passkey_first_factor` is on and the
client's `refuse_passkey_alone` is off; and the mail fallback accepted while `mail_fallback` is on and
the client's `refuse_mail_fallback` is off. The built-in admin client `idp-admin`, and with it the
admin app, SHALL require a second factor unless `admin_require_second_factor`, which only configuration
sets, is false, and SHALL be tightened in the same way by the setting's fields
`admin_second_factor_methods`, `admin_require_user_verification`, `admin_refuse_passkey_alone` and
`admin_refuse_mail_fallback`. My profile, its API and every return target of the sign-in flow that is
not an authorization request SHALL have the server's setting itself as requirement. An authorization
request with `mfa` in `acr_values` SHALL additionally require a second factor. A requirement SHALL be
unmeetable when it requires a second factor while it has no method, accepts no passkey alone and
accepts no mail fallback, and, whatever else it accepts, when the application's own non-empty method
list shares no method with the server's. A client that narrows the methods without requiring a second
factor SHALL have only its methods offered and counted.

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

#### Scenario: Unmeetable after the server narrowed
- **WHEN** Harbor's `second_factor_methods` is `[passkey]`, `mail_fallback` is on, and the server's `second_factor_methods` is set to `[totp]`
- **THEN** Harbor's effective requirement is unmeetable

#### Scenario: Server asks user verification
- **WHEN** `second_factor_user_verification` is on, a second factor is required, and alice holds a session of `password passkey`
- **THEN** her session meets neither My profile's nor wiki's requirement, and a session of `password passkey passkey_uv` meets both

#### Scenario: Break-glass for the admin app
- **WHEN** `IDP_SETTING_ADMIN_REQUIRE_SECOND_FACTOR=false` is set, `second_factor_required` is off, and alice holds a session of `password`
- **THEN** her session meets the admin app's requirement

## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL need the effective requirement of its client, `mfa` in `acr_values`
included; no other `acr_values` value SHALL be honoured. A request whose requirement is unmeetable
SHALL be answered by a redirect with `error=access_denied`, saying that no second factor is enabled
for this application, before any other check. It SHALL send the browser to `/login`, with the request
as return target, when the request carries no valid session; when `prompt=login` is given; when
`max_age` is given and more whole seconds have passed since the session authenticated than it allows,
`max_age=0` always; and when the session was made with a passkey alone and the requirement accepts
none. When the session's stored factor kinds do not meet the requirement and the user holds a factor
of one of its methods, it SHALL send the browser to the step-up, `/login/mfa` with the request as
return target, `max_age` included, since the step-up keeps the session's authentication time. The
return target of `/login` SHALL carry neither `prompt=login` nor `max_age`, which the sign-in
satisfies. When the session does not meet the requirement and the user holds no such factor, the
response SHALL be a page saying that the application needs a second factor, or a passkey where the
passkey is the requirement's only method, linking to the enrolment link adding it with the request
as return target, without redirecting; where the requirement allows the mail fallback, the link SHALL
lead to the enrolment choice, which offers "Email me a code instead" beside the passkey to a user
holding no factor that counts, as a fresh sign-in would. With `prompt=none`, every case that would need the browser
SHALL instead redirect with `error=login_required`; `prompt=none` combined with another value SHALL be
refused as `invalid_request`; other `prompt` values SHALL be ignored. An admitted request SHALL
redirect with `code`, `state` and `iss`.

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
- **THEN** her authorization for Harbor redirects to `/login` with the request as return target, and with `prompt=none` it redirects with `error=login_required`

#### Scenario: Unmeetable for the client
- **WHEN** Harbor's effective requirement is unmeetable and alice requests an authorization for Harbor
- **THEN** the response redirects to Harbor's redirect URI with `error=access_denied`, and no page is shown

#### Scenario: Silent check against the setting
- **WHEN** a second factor is required, alice's session's factors are `password`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes unless the client sets another lifetime. Every token issued for a
user SHALL carry `iss`, `sub` (the user's id), `aud` (the client id), `iat`, `exp`, and the sign-in's
`auth_time`, `amr`, `acr` and `sid`, `amr` being the session's methods and `acr` `mfa` when, under the
client's effective requirement at issue time, the sign-in used a second factor that counts or a passkey
alone the requirement accepts, and `pwd` otherwise. An ID token SHALL carry the authorization request's
`nonce`, when it had one, and the claims of the granted scopes. An access token SHALL carry
`client_id`, `scope` and a unique `jti`, with the header type `at+jwt`. No token SHALL carry the kind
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

### Requirement: Sign-in policy
The idp SHALL keep one server-wide sign-in setting: `passkey_first_factor`, whether a passkey whose
answer carries user verification signs in on its own, built-in false; `second_factor_required`, whether
every sign-in needs a second factor, built-in true; `second_factor_methods`, the second-factor methods
users may enrol and that count, a set of `totp` (authenticator app) and `passkey`, built-in both;
`second_factor_user_verification`, whether a passkey counts as second factor only with user
verification, built-in false; `mail_fallback`, whether a mailed code stands in as second factor for a
user holding no factor that counts for the target, built-in false; the admin app's fields of the
effective sign-in requirement, built-in a second factor required, the server's methods and nothing
else, `admin_require_second_factor` set only by configuration; and the sign-up fields of the `signup` capability. The
password SHALL always be on as a first factor. A sign-in SHALL store with its session and every grant
made from it the kinds of factor it checked: `password`; `totp`; `recovery` for a recovery code;
`passkey` for a passkey after the password, with `passkey_uv` besides when that answer carried user
verification; `passkey_alone` for a passkey alone whose answer carried user verification while
`passkey_first_factor` is on; and `mail` for a mailed second-factor code. A passkey alone without user
verification SHALL create no session, and no session or grant SHALL be stored without `password` or
`passkey_alone`. Every judgement of a sign-in SHALL compare its stored kinds with the effective
requirement of its target at that time and SHALL NOT read its methods. A kind SHALL count as a second
factor for a requirement: `totp` and `recovery` while `totp` is among its methods; `passkey` while
`passkey` is, and only together with `passkey_uv` where the requirement asks user verification; and
`mail` while it accepts the mail fallback. `passkey_alone` SHALL meet a requirement exactly when that
accepts a passkey alone; otherwise a sign-in without `password` SHALL meet nothing; one with a kind
that counts SHALL meet the requirement; one with none SHALL meet it only while it requires no second
factor. A code exchange or a refresh of a sign-in that does not meet its client's effective
requirement at that time SHALL be refused with `invalid_grant` without revoking the sign-in, and
introspecting the refresh token of such a sign-in SHALL answer `{"active": false}`. Switching
`passkey_first_factor` off SHALL end, in the same transaction, every session and grant made without a
password; while it is off, the binary SHALL end them at start as well. A setting stored before these
fields SHALL carry over: an empty `second_factors` as no second factor required, both methods and no
mail fallback; any other as a second factor required, its methods without `mail`, and the mail
fallback exactly when it named `mail`; `passkey_sign_in` as `passkey_first_factor`; an unset field as
unset.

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
- **WHEN** the stored setting held `second_factors` `mail` before the upgrade, and bob, an administrator who holds only a TOTP secret, signs in for wiki and enters the admin app 2 minutes later
- **THEN** the sign-in asks his TOTP code, offers "Email me a code instead" since no method counts, completes with a session of `password totp mail`, and the admin app is then served without another form

#### Scenario: No second factor carried over
- **WHEN** the stored setting held an empty `second_factors` before the upgrade
- **THEN** afterwards `second_factor_required` is off, `second_factor_methods` is `[totp, passkey]` and `mail_fallback` is off

### Requirement: Built-in admin client needs a recent proof
The authorization endpoint SHALL issue no code for the built-in client `idp-admin` to a session that
meets the admin app's effective requirement but proved no factor its user holds within the last 5
minutes: it SHALL send the browser to "Confirm it's you" (`/login?enrol=proof`) with the canonical
request as the return target, or, with `prompt=none`, answer `login_required` on the redirect URI.
Other clients SHALL NOT ask for it.

#### Scenario: Right after a sign-in
- **WHEN** alice signed in with her password and authenticator code 2 minutes ago and requests an authorization for `idp-admin`
- **THEN** a code is issued

#### Scenario: Later
- **WHEN** alice's session last proved a factor 20 minutes ago and she requests an authorization for `idp-admin`
- **THEN** no code is issued and the browser is sent to `/login?enrol=proof&return=%2Foauth2%2Fauthorize%3F…`

#### Scenario: Other clients
- **WHEN** the same session requests an authorization for `wiki`
- **THEN** a code is issued

### Requirement: Refresh tokens
A refresh token SHALL be opaque, carry 256 random bits and be stored only as a hash. Every use SHALL return
a new refresh token and end the one used. Presenting a refresh token that has been replaced SHALL be
refused with `invalid_grant` and SHALL revoke the sign-in's current refresh token. A sign-in without
`offline_access` SHALL keep its refresh token only while the idp session it was issued in is valid, and at
most 8 hours after the sign-in; one with `offline_access` SHALL keep it for 30 days after its last use and at
most 90 days after the code exchange. A refresh SHALL issue an access token and an ID token carrying the
sign-in's original `auth_time`, `amr` and `sid`, and the `acr` the token format computes under the
client's effective requirement at the time of the refresh. A `scope` parameter on a refresh SHALL narrow the new
tokens' scope and SHALL be refused with `invalid_scope` if it names a scope not granted. When the browser
signs in again as the same user, the sign-ins made in its previous session SHALL belong to the new session.
When a user becomes inactive, every sign-in of that user SHALL be revoked and SHALL NOT become valid again
when the user is re-enabled. Every new password, every deletion of a password and every factor added, replaced or removed SHALL revoke every sign-in of that user made with `offline_access`, including those made in a session
that stays; the user's other sign-ins SHALL keep depending only on their session. Ended sign-ins SHALL be deleted by a periodic purge.

#### Scenario: Rotation
- **WHEN** the client `wiki` refreshes with its refresh token
- **THEN** the response carries a new refresh token, and the one used is refused afterwards

#### Scenario: Replayed refresh token
- **WHEN** an old refresh token of a sign-in is presented after it was rotated
- **THEN** it is refused, and the sign-in's current refresh token is refused as well

#### Scenario: Online sign-in ends with the session
- **WHEN** alice signed in to `wiki` without `offline_access` and then signs out of the idp
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Offline sign-in outlives the session
- **WHEN** alice signed in to `wiki` with `offline_access` and then signs out of the idp
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Step-up for one app keeps another app's online sign-in
- **WHEN** alice is signed in to `wiki` without `offline_access`, and `grafana` sends her through `/login` again with `acr_values=mfa`
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Re-enabled user's offline sign-in stays revoked
- **WHEN** alice signed in to `wiki` with `offline_access`, and her account is disabled and then re-enabled
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Factor removal ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and to `grafana` without it, both in her current session, and then removes her authenticator app in My profile in that session
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`, and `grafana`'s next refresh succeeds
