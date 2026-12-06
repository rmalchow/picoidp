## ADDED Requirements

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

#### Scenario: Signed in on the base host
- **WHEN** alice, who signed in on the base host a minute ago, opens `/admin/` on the admin host
- **THEN** after redirects through the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is back at `/admin/`

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset and alice, holding only an idp session, opens `/admin/users`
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
`POST /admin/logout`, refused when cross-origin as admin API writes are, SHALL end the request's admin
session, clear the proof of a held factor recorded on the idp session it was made from, clear the admin
session cookie and answer with a page saying so and linking back to `/admin/`. It SHALL NOT end the idp
session. Ending the idp session SHALL end every admin session made from it.

#### Scenario: Sign-out
- **WHEN** alice chooses "Sign out" in the admin app
- **THEN** her admin session has ended, her idp session and My profile still work, and entering the admin app again asks her to confirm it's you

#### Scenario: Sign-out by link
- **WHEN** a page on another site embeds `<img src="https://admin…/admin/logout">` while alice has an admin session
- **THEN** her admin session remains

#### Scenario: Signed out of the idp
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

## MODIFIED Requirements

### Requirement: Caller
In both layouts, the caller SHALL be the user of the request's admin session, provided its stored
factor kinds meet the sign-in setting at the time of the request; the idp session cookie SHALL NOT make
anyone the caller, and on the admin host it SHALL be neither read nor set. An admin session that does
not meet the setting SHALL be answered as no caller and SHALL NOT be ended by that. A cookie that names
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

#### Scenario: Setting not met
- **WHEN** a second factor is required and alice's admin session's factors are `password`
- **THEN** `GET /api/session` is answered with 401, and her idp session remains valid for the profile app

### Requirement: Built-in admin client
The idp SHALL have a built-in public client `idp-admin` that admits every active user, is allowed only
`authorization_code`, and has `<admin origin>/admin/login/callback` as its only redirect URI, where the
admin origin is `IDP_ADMIN_URL`, or `IDP_BASE_URL` while that is unset, and no post-logout redirect URI.
It SHALL be known to the authorization endpoint only; the token, revocation, introspection and logout
endpoints SHALL treat it as an unknown client. It SHALL NOT be a directory object: no listing, search,
read, write, move, delete or ACL entry SHALL reach it. The client id `idp-admin` SHALL NOT be available
to directory clients.

#### Scenario: Not at the token endpoint
- **WHEN** a request to `/oauth2/token` names `client_id=idp-admin`
- **THEN** it is answered with 401 `invalid_client`

#### Scenario: Not in the directory
- **WHEN** an administrator holding `admin` recursively on the root folder lists the root folder and searches for `idp-admin`
- **THEN** neither answer contains the built-in client

#### Scenario: Client id taken
- **WHEN** a client with the client id `idp-admin` is created
- **THEN** the creation is refused as a conflict on the client id

#### Scenario: One host
- **WHEN** `IDP_ADMIN_URL` is unset
- **THEN** the redirect URI of `idp-admin` is `<IDP_BASE_URL>/admin/login/callback`

### Requirement: Admin session
An admin session SHALL be identified by a cookie `__Host-idp_admin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Strict) holding 256 random bits, stored only as a hash, and SHALL be made only by
redeeming a code of the built-in admin client whose idp session proved a factor its user holds within
the last 5 minutes. It SHALL record the factor kinds of the sign-in it was made from. It SHALL end after
1 hour without a request, 8 hours after it was made, with the idp session it was made from, whichever
way that session ends, when its user is no longer active, and when a password of its user is set or
deleted or a factor added, replaced or removed, whoever does it and from whichever session; it SHALL
NOT become valid again. Each use of an admin session SHALL count as a use of that idp session. Its code
SHALL be usable once. An admin session whose factor kinds do not meet the setting SHALL NOT make its
user the caller, and SHALL NOT be ended or revoked by that.

#### Scenario: Signed out on the base host
- **WHEN** alice signs out on the base host while she has an admin session
- **THEN** her next admin API request is answered with 401

#### Scenario: Busy in the admin app
- **WHEN** alice uses only the admin app for longer than `IDP_SESSION_IDLE_TIMEOUT`, with requests less than a minute apart, within 8 hours of entering
- **THEN** her idp session and her admin session are both still valid

#### Scenario: An hour away
- **WHEN** alice's admin session made no request for an hour
- **THEN** a request carrying it is answered with 401

#### Scenario: Eight hours
- **WHEN** an admin session was made 8 hours ago
- **THEN** a request carrying it is answered with 401

#### Scenario: Method switched off
- **WHEN** alice's admin session was made from her password and TOTP code, and `second_factors` is then set to `[passkey]`
- **THEN** her next admin API request is answered with 401

#### Scenario: Factor removed in My profile
- **WHEN** alice removes her authenticator app in My profile, from the idp session her admin session was made from
- **THEN** her admin session has ended and her idp session remains

#### Scenario: Proof too old
- **WHEN** alice's idp session last proved a factor 6 minutes ago and a code of `idp-admin` issued earlier is redeemed
- **THEN** no admin session is made

## REMOVED Requirements

### Requirement: Admin sign-in on a separate host
**Reason**: The entry is the same in both layouts now, under `/admin/login`.
**Migration**: See "Admin entry"; the admin host's `/login` and `/login/callback` are gone.

### Requirement: Admin sign-out on a separate host
**Reason**: Sign-out from the admin app ends the admin session only, in both layouts.
**Migration**: See "Admin sign-out"; `POST /admin/logout` replaces the admin host's `/logout`.
