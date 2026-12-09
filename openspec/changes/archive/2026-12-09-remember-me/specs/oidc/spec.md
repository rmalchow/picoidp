## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL need the effective requirement of its client, `mfa` in `acr_values`
included; no other `acr_values` value SHALL be honoured. A request whose requirement is unmeetable
SHALL be answered by a redirect with `error=access_denied`, saying that no second factor is enabled
for this application, before any other check. The session it judges SHALL be the browser's session for
its client, the admin app's for `idp-admin`; the browser's sessions for other applications SHALL NOT
count. It SHALL send the browser to `/login`, with the request as return target, when the browser holds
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
`state`, or to `/login` with `noresume=1` without one. When the browser holds the named session, the user SHALL always be
asked, with a form protected like every sign-out form and headed by the question naming the client
("Sign out of Harbor?"), to sign out or to cancel.
Signing out SHALL delete that session and revoke every sign-in made in it, and SHALL then redirect to
the post-logout redirect URI with `state`, or to `/login` with `noresume=1` without one; cancelling SHALL end nothing and
redirect to the post-logout redirect URI with `state`, or to My profile (`/profile/`) without one. Neither SHALL touch the browser's
sessions for other applications or its remembered sign-in; the session cookie SHALL be cleared only when the browser then holds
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
- **THEN** nothing ends and the response redirects to `/login` with `noresume=1`

#### Scenario: Over-long client_id
- **WHEN** a signed-in user opens `/oauth2/logout?client_id=` followed by 10 000 characters
- **THEN** the response is an error page that does not contain the value, and the session remains

#### Scenario: Sign-out without a post-logout URI while remembered
- **WHEN** alice, remembered, is sent by `wiki` to `/oauth2/logout` with an ID token of her session for `wiki` and no post-logout URI, and chooses "Sign out"
- **THEN** her session for `wiki` ends, her remembered sign-in is still valid, and the response redirects to `/login` with `noresume=1`, which shows her card and does not resume
