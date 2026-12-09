## MODIFIED Requirements

### Requirement: Caller
In both layouts, the caller SHALL be the user of the request's admin session, provided its stored
factor kinds meet the admin app's effective requirement at the time of the request; the idp session
cookie, whichever sessions it names, the admin app's included, SHALL NOT make anyone the caller, and on the admin host it SHALL be neither read nor set. An
admin session that does not meet that requirement SHALL be answered as no caller and SHALL NOT be ended by that. A cookie that names
no valid admin session SHALL be cleared.

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends her admin session cookie to `GET /api/session`
- **THEN** the response names alice

#### Scenario: Idp session alone
- **WHEN** `IDP_ADMIN_URL` is unset and alice's browser sends only her idp session cookie to `GET /api/session`
- **THEN** it is answered with 401

#### Scenario: Ended admin session
- **WHEN** a request carries an admin session cookie whose admin session has ended
- **THEN** it is answered with 401 and the cookie is cleared

#### Scenario: Requirement not met
- **WHEN** alice's admin session's factors are `password totp`, and tess sets `admin_second_factor_methods` to `[passkey]`
- **THEN** alice's next `GET /api/session` is answered with 401, and neither her admin session nor her session for the admin app is ended by that

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Strict) holding 256 random bits, stored only as a hash, and SHALL be made only by
redeeming a code of the built-in admin client issued to the browser's session for the admin app, when
that session proved a factor its user holds within the last 5 minutes. It SHALL record the factor kinds
of the sign-in it was made from. It SHALL end after 1 hour without a request, 8 hours after it was made,
with the admin app's session it was made from, whichever way that session ends, when its user is no
longer active, when the browser holding it enters the administration again, and when a password of its
user is set or deleted or a factor added, replaced or removed, or recovery codes issued, whoever does it
and from whichever session; it SHALL NOT become valid again. The browser's sessions for other
applications, My profile's included, SHALL neither keep it valid nor end it by ending. Each use of an
admin session SHALL count as a use of the admin app's session it was made from. Its code
SHALL be usable once. An admin session whose factor kinds do not meet the admin app's effective
requirement SHALL NOT make its user the caller, and SHALL NOT be ended or revoked by that.

#### Scenario: Admin app's session ended
- **WHEN** alice ends her session for the admin app in My profile while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Signed out of My profile
- **WHEN** alice signs out of My profile while she has an admin session
- **THEN** her next admin API request is answered as before

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin app for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart, within 8 hours of entering
- **THEN** her session for the admin app and her admin session are both still valid

#### Scenario: An hour away
- **WHEN** alice's admin session made no request for an hour
- **THEN** a request carrying it is answered with 401

#### Scenario: Eight hours
- **WHEN** an admin session was made 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Method switched off
- **WHEN** alice's admin session was made from her password and TOTP code, and `second_factor_methods` is then set to `[passkey]`
- **THEN** her next admin API request is answered with 401

#### Scenario: Factor removed in My profile
- **WHEN** alice, whose browser holds sessions for My profile and for the admin app, removes her authenticator app in My profile
- **THEN** her admin session and her session for the admin app have ended, and her session for My profile remains

#### Scenario: Factor removed by an administrator
- **WHEN** carol removes alice's second factors while alice has an admin session
- **THEN** alice's admin session has ended

#### Scenario: Entered again
- **WHEN** alice's browser holds an admin session and enters the administration again
- **THEN** the earlier admin session has ended

#### Scenario: Proof too old
- **WHEN** alice's session for the admin app last proved a factor 6 minutes ago and a code of `idp-admin` issued earlier is redeemed
- **THEN** no admin session is made

### Requirement: Admin entry
`GET /admin/login` SHALL start, on the origin that serves the admin app (`IDP_ADMIN_URL`, else
`IDP_BASE_URL`), an authorization-code flow with PKCE (`S256`) and a random `state` for the built-in admin
client against the base host's `/oauth2/authorize`, keeping the state, the code verifier and the return
target only in a host-only cookie valid for at most 10 minutes, one cookie per flow so that concurrent
flows do not disturb each other. The return target SHALL obey the rule for sign-in return targets, with
`/admin/` as the default. `GET /admin/login/callback` SHALL accept a response only when the cookie of
its flow is present and valid, its `state` equals the response's and `iss` equals the issuer; it SHALL
then redeem the code within the binary, set the admin session cookie, clear that flow's cookie and
redirect to the return target. A callback whose response carries no `error` and whose `iss` equals the
issuer, but which has no valid flow cookie with its `state`, SHALL redeem nothing, set no cookie and
start a new entry with the default return target, unless its flow was itself started this way; a flow
started this way SHALL be recognisable from its response alone, without cookies. Every other failed
callback, including one of a restarted flow, SHALL set no session and SHALL answer with a page offering
to start again. A request for the admin app without a valid admin session SHALL be sent to
`/admin/login` with its path as the return target, except that a navigation the browser marks as
cross-site and that carries no admin cookie SHALL be answered with a page that loads the same address
again from the admin origin.

#### Scenario: Signed in for the administration on the base host
- **WHEN** alice, whose browser signed in for the admin app on the base host a minute ago and holds no admin session, opens `/admin/` on the admin host
- **THEN** after redirects through the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is back at `/admin/`

#### Scenario: Signed in to My profile only
- **WHEN** alice, whose browser holds a session for My profile and none for the admin app, opens `/admin/`
- **THEN** after redirects through `/admin/login` and the base host's `/oauth2/authorize`, the browser is at the sign-in page whose return target is the admin app's authorization request

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice, holding no admin session, opens `/admin/users`
- **THEN** she is sent to `/admin/login?return=/admin/users`, and from there through the same flow

#### Scenario: State mismatch
- **WHEN** `/admin/login/callback` arrives with a valid code and a `state` other than the flow cookie's
- **THEN** no admin session is set and the code is not redeemed

#### Scenario: Two tabs
- **WHEN** two admin tabs start the entry at the same time and both reach `/admin/login/callback`
- **THEN** both callbacks succeed

#### Scenario: Foreign return target
- **WHEN** `/admin/login?return=//evil.example/` is followed through a successful entry
- **THEN** the browser ends at `/admin/`

#### Scenario: Flow cookie expired
- **WHEN** alice starts the entry at 09:07, completes the base host's sign-in at 10:44, and her browser reaches `/admin/login/callback` without the flow cookie
- **THEN** after redirects through `/admin/login` and the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is at `/admin/`

#### Scenario: Cookies blocked
- **WHEN** alice starts the entry in a browser that keeps no cookies for the admin origin
- **THEN** after one restart the callback answers with the page offering to start again, and no further redirect follows

#### Scenario: Forged callback
- **WHEN** alice's browser is sent to `/admin/login/callback` with mallory's code and a `state` of no flow of alice's
- **THEN** mallory's code is not redeemed, no admin session is set, and the browser is sent to start a new entry

#### Scenario: Refused at the base host
- **WHEN** `/admin/login/callback` arrives with `error=access_denied` and no flow cookie
- **THEN** the response is the page offering to start again

#### Scenario: Link from a mail
- **WHEN** alice, holding an admin session, follows a link to `/admin/objects/{id}/attributes` from her mail client's web page
- **THEN** the response is a page that loads `/admin/objects/{id}/attributes` again, which then shows the app

### Requirement: Admin sign-out
`POST /admin/logout`, refused when cross-origin as admin API writes are, SHALL sign out of the admin
app: it SHALL end the request's admin session and the admin app's session it was made from, revoking
every sign-in made in that session, clear the admin session cookie, and redirect to the admin entry
(`/admin/login`), which leads to the sign-in page for the administration. The browser's sessions for
other applications, My profile's included, SHALL stay, and the idp session cookie SHALL NOT be cleared.
Ending the admin app's session SHALL end every admin session made from it.

#### Scenario: Sign-out
- **WHEN** alice, whose browser holds sessions for My profile and for the admin app, chooses "Sign out" in the admin app
- **THEN** her admin session and her session for the admin app have ended, the browser is at the sign-in page whose return target is the admin app's authorization request, and My profile opens without a sign-in

#### Scenario: Sign-out by link
- **WHEN** a page on another site embeds `<img src="https://admin…/admin/logout">` while alice has an admin session
- **THEN** her admin session remains

#### Scenario: Signed out of the admin app on the base host
- **WHEN** alice signs out at `/logout` with the admin app's authorization request as return target while she has an admin session
- **THEN** her next admin API request is answered with 401

