## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL need the effective requirement of its client, `mfa` in `acr_values`
included; no other `acr_values` value SHALL be honoured. A request whose requirement is unmeetable
SHALL be answered by a redirect with `error=access_denied`, saying that no second factor is enabled
for this application, before any other check. The session it judges SHALL be the browser's session for
its client, the admin app's for `idp-admin`; the browser's sessions for other applications SHALL NOT
count. It SHALL send the browser to `/login`, with the request as return target, when the browser holds
no valid session for the client; when `prompt=login` is given; when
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

#### Scenario: Signed in to another application only
- **WHEN** bob's browser holds a valid session for My profile and none for wiki, and wiki requests an authorization
- **THEN** the response redirects to `/login` with wiki's request as return target, and with `prompt=none` it redirects with `error=login_required`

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

### Requirement: Refresh tokens
A refresh token SHALL be opaque, carry 256 random bits and be stored only as a hash. Every use SHALL return
a new refresh token and end the one used. Presenting a refresh token that has been replaced SHALL be
refused with `invalid_grant` and SHALL revoke the sign-in's current refresh token. A sign-in without
`offline_access` SHALL keep its refresh token only while the session it was issued in, the browser's
session for its client, is valid, and at most 8 hours after the sign-in; one with `offline_access` SHALL keep it for 30 days after its last use and at
most 90 days after the code exchange. A refresh SHALL issue an access token and an ID token carrying the
sign-in's original `auth_time`, `amr` and `sid`, and the `acr` the token format computes under the
client's effective requirement at the time of the refresh. A `scope` parameter on a refresh SHALL narrow the new
tokens' scope and SHALL be refused with `invalid_scope` if it names a scope not granted. A session signed
in again or stepped up by the same user keeps its id, so the sign-ins made in it SHALL stay with it and
their `sid` SHALL stay the same.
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

### Requirement: RP-initiated logout
`GET /oauth2/logout` SHALL take an optional `id_token_hint`, `client_id`, `post_logout_redirect_uri` and
`state`. A `client_id` over 64 characters, or a `post_logout_redirect_uri` or `state` over 512, SHALL be
answered with an error page in the default theme, before
the hint is checked or a client is looked up, and nothing SHALL end; an `id_token_hint` SHALL be bounded
by the request's own limits alone. A post-logout redirect URI SHALL be honoured only when it is registered for the client named by
the hint or by `client_id`, which SHALL agree when both are given; otherwise the response SHALL be an error
page and nothing SHALL end. An ID token hint SHALL be accepted only when signed by a published key of the
idp, expired or not; a hint that is not accepted SHALL be answered with an error page, and nothing SHALL
end. The request SHALL name a session: with a hint, the browser's session for the hint's audience
whose id is the hint's `sid`; without one, the browser's session for `client_id`. A request that names
no session the browser holds SHALL end nothing and SHALL redirect to the post-logout redirect URI with
`state`, or to `/login` without one. When the browser holds the named session, the user SHALL always be
asked, with a form protected like every sign-out form and headed by the question naming the client
("Sign out of Harbor?"), to sign out or to cancel.
Signing out SHALL delete that session and revoke every sign-in made in it, and SHALL then redirect to
the post-logout redirect URI with `state`, or to `/login` without one; cancelling SHALL end nothing and
redirect to the post-logout redirect URI with `state`, or to My profile (`/profile/`) without one. Neither SHALL touch the browser's
sessions for other applications; the session cookie SHALL be cleared only when the browser then holds
no valid session.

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
- **THEN** nothing ends and the response redirects to `/login`

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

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
- **WHEN** the stored setting held `second_factors` `mail` before the upgrade, and bob, an administrator who holds only a TOTP secret, signs in for the admin app
- **THEN** the sign-in asks his TOTP code, offers "Email me a code instead" since no method counts, completes with a session of `password totp mail`, and the admin app is then served without another form

#### Scenario: No second factor carried over
- **WHEN** the stored setting held an empty `second_factors` before the upgrade
- **THEN** afterwards `second_factor_required` is off, `second_factor_methods` is `[totp, passkey]` and `mail_fallback` is off
