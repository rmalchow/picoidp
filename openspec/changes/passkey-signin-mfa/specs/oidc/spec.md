## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL demand a second factor when `acr_values` contains `mfa` or the client's
effective sign-in policy requires a second factor, and SHALL demand a passkey when that policy requires a
passkey. It SHALL send the browser to `/login`, with the request as return target, when the
request carries no valid session; when `prompt=login` is given; when `max_age` is given and more whole
seconds have passed since the session authenticated than it allows, `max_age=0` always; and when the
session does not meet what the request demands and does not hold the password. When the session holds
the password, does not meet what the request demands, and the user has a factor that would meet it, it
SHALL send the browser to the step-up, `/login/mfa` with the request as return target, `max_age`
included, since the step-up keeps the session's authentication time. The return target of `/login` SHALL
carry neither `prompt=login` nor `max_age`, which the sign-in satisfies. When the session
holds the password, does not meet what the request demands and the user has no such factor, the
response SHALL be a page saying that the application needs a second factor, or a passkey where a
passkey is demanded, linking to `/profile/security`, without redirecting. With `prompt=none`, every case
that would need the browser SHALL instead redirect with `error=login_required`; `prompt=none` combined
with another value SHALL be refused as `invalid_request`; other `prompt` values SHALL be ignored. An
admitted request SHALL redirect with `code`, `state` and `iss`.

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

#### Scenario: Second factor demanded
- **WHEN** alice has a TOTP secret, her session's methods are `pwd`, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login/mfa?return=/oauth2/authorize?…`, and after her code the code is issued with `acr` `mfa`

#### Scenario: Second factor demanded after a touch-only passkey sign-in
- **WHEN** alice's session comes from her security key alone without user verification, which the default lets sign in, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login`

#### Scenario: Passkey sign-in for a client requiring a second factor
- **WHEN** wiki's effective policy requires a second factor and lets `key` sign in, a browser without a session requests an authorization for wiki, and alice signs in on `/login` with her security key and its PIN
- **THEN** the authorization request that follows issues a code with `acr` `mfa` without sending the browser to `/login` again

#### Scenario: No loop without user verification
- **WHEN** in the same setting alice's security key answers on `/login` without user verification
- **THEN** no session is created, the browser is not sent on to the authorization request, and the page says that two-step sign-in is required

#### Scenario: Second factor demanded from a user without one
- **WHEN** bob has no second factor and the request carries `acr_values=mfa`
- **THEN** the response is a page linking to `/profile/security` and no code is issued

#### Scenario: Second factor demanded by the policy
- **WHEN** crm's effective policy requires a second factor, alice has a TOTP secret and her session's methods are `pwd`, and the request carries no `acr_values`
- **THEN** the response redirects to the step-up, and after her code the code is issued with `acr` `mfa`

#### Scenario: Step-up within max_age
- **WHEN** crm's effective policy requires a second factor, alice's session's methods are `pwd` and it authenticated 50 minutes ago, the request carries `max_age=3600`, and she completes the step-up 15 minutes later
- **THEN** the step-up returns to the request with `max_age=3600`, and the response then redirects to `/login`

#### Scenario: Passkey demanded after a TOTP sign-in
- **WHEN** crm's effective policy requires a passkey, alice has a passkey and a TOTP secret, and her session's methods are `pwd otp mfa`
- **THEN** the response redirects to the step-up, which offers only her passkey

#### Scenario: Passkey demanded from a user without one
- **WHEN** crm's effective policy requires a passkey, and bob, who has only a TOTP secret, holds a session with the methods `pwd otp mfa`
- **THEN** the response is a page saying that crm needs a passkey, linking to `/profile/security`, and no code is issued

#### Scenario: Passkey session meets both
- **WHEN** crm's effective policy requires a passkey and alice's session's methods are `hwk mfa` from a passkey whose use under crm's policy is sign-in
- **THEN** a code is issued without a form

#### Scenario: Passkey sign-in not counted by the client
- **WHEN** alice's session's methods are `hwk mfa` from her synced passkey, and hr's effective `passkey_synced_uv` is `second-factor`
- **THEN** the response redirects to `/login` with hr's request as return target

#### Scenario: Silent check against the policy
- **WHEN** crm's effective policy requires a second factor, alice's session's methods are `pwd`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`
