## MODIFIED Requirements

### Requirement: Admin entry
`GET /admin/login` SHALL start, on the origin that serves the admin app (`IDP_ADMIN_URL`, else
`IDP_BASE_URL`), an authorization-code flow with PKCE (`S256`) and a random `state` for the built-in
admin client against the base host's `/oauth2/authorize`. It SHALL keep the state, the code verifier and
the return target only in a host-only cookie valid for at most 10 minutes, one cookie per flow. Each
start SHALL expire the browser's earlier flow cookies but the newest, so that a browser holds at most two;
two flows started at once SHALL NOT disturb each other. The return target SHALL obey the rule for sign-in
return targets and its bound on length, with `/admin/` as the default.

`GET /admin/login/callback` SHALL accept a response only when the cookie of its flow is present and
valid, its `state` equals the response's and `iss` equals the issuer; it SHALL then redeem the code
within the binary, set the admin session cookie, clear that flow's cookie and redirect to the return
target. A callback whose response carries no `error` and whose `iss` equals the issuer, but which has no
valid flow cookie with its `state`, SHALL redeem nothing, set no cookie and start a new entry with the
default return target, unless its flow was itself started this way; a flow started this way SHALL be
recognisable from its response alone, without cookies. Every other failed callback, including one of a
restarted flow, SHALL set no session and SHALL answer with a page offering to start again.

A request for the admin app without a valid admin session SHALL be sent to `/admin/login` with its path
as the return target, except that a navigation the browser marks as cross-site and that carries no admin
cookie SHALL be answered with a page that loads the same address again from the admin origin.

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

#### Scenario: Entry opened over and over
- **WHEN** a page opens `/admin/login` in alice's browser a hundred times within a minute
- **THEN** her browser holds two admin flow cookies afterwards

#### Scenario: Return target too long
- **WHEN** `/admin/login` is opened with a return target longer than a sign-in flow's bound
- **THEN** the flow's return target is `/admin/`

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
