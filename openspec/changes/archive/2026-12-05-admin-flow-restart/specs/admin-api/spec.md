## MODIFIED Requirements

### Requirement: Admin sign-in on a separate host
On the admin host, `GET /login` SHALL start an authorization-code flow with PKCE (`S256`) and a random
`state` for the built-in admin client against the base host's `/oauth2/authorize`, keeping the state, the
code verifier and the return target only in a host-only cookie valid for at most 10 minutes, one cookie
per flow so that concurrent flows do not disturb each other. The return
target SHALL obey the rule for sign-in return targets, with `/admin/` as the default. `GET /login/callback`
SHALL accept a response only when the cookie of its flow is present and valid, its `state` equals the response's and
`iss` equals the issuer; it SHALL then redeem the code within the binary, set the admin session cookie,
clear that flow's cookie and redirect to the return target. A callback whose response carries no `error`
and whose `iss` equals the issuer, but which has no valid flow cookie with its `state`, SHALL redeem
nothing, set no cookie and start a new sign-in with the default return target, unless its flow was itself
started this way; a flow started this way SHALL be recognisable from its response alone, without
cookies. Every other failed callback, including one of a restarted flow, SHALL set no session and SHALL
answer with a page offering to start again.

#### Scenario: Signed in on the base host
- **WHEN** alice, signed in on the base host, opens `/admin/` on the admin host
- **THEN** after redirects through the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is back at `/admin/`

#### Scenario: State mismatch
- **WHEN** `/login/callback` arrives with a valid code and a `state` other than the flow cookie's
- **THEN** no admin session is set and the code is not redeemed

#### Scenario: Two tabs
- **WHEN** two admin tabs start the sign-in at the same time and both reach `/login/callback`
- **THEN** both callbacks succeed

#### Scenario: Foreign return target
- **WHEN** `/login?return=//evil.example/` is followed on the admin host through a successful sign-in
- **THEN** the browser ends at `/admin/`

#### Scenario: Flow cookie expired
- **WHEN** alice starts the admin sign-in at 09:07, completes the base host's sign-in at 10:44, and her browser reaches `/login/callback` without the flow cookie
- **THEN** after redirects through the admin host's `/login` and the base host's `/oauth2/authorize`, without a form, her browser holds an admin session and is at `/admin/`

#### Scenario: Cookies blocked
- **WHEN** alice, signed in on the base host, starts the admin sign-in in a browser that keeps no cookies for the admin host
- **THEN** after one restart the callback answers with the page offering to start again, and no further redirect follows

#### Scenario: Forged callback
- **WHEN** alice's browser is sent to `/login/callback` with mallory's code and a `state` of no flow of alice's
- **THEN** mallory's code is not redeemed, no admin session is set, and the browser is sent to start a new sign-in

#### Scenario: Refused at the base host
- **WHEN** `/login/callback` arrives with `error=access_denied` and no flow cookie
- **THEN** the response is the page offering to start again
