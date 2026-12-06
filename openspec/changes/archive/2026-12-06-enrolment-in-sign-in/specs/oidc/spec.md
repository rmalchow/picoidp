## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL need the level of the sign-in setting: the bar, raised to
`second-factor` when `acr_values` contains `mfa`; no other `acr_values` value SHALL be honoured. It SHALL
send the browser to `/login`, with the request as return target, when the request carries no valid
session; when `prompt=login` is given; and when `max_age` is given and more whole seconds have passed
since the session authenticated than it allows, `max_age=0` always. When the session's stored level is
below the level needed and the user has a factor that would raise it there — a passkey where `passkey`
is needed, a TOTP secret or a passkey otherwise — it SHALL send the browser to the step-up, `/login/mfa`
with the request as return target, `max_age` included, since the step-up keeps the session's
authentication time. The return target of `/login` SHALL carry neither `prompt=login` nor `max_age`,
which the sign-in satisfies. When the session's level is below the level needed and the user has no such
factor, the response SHALL be a page saying that the application needs a second factor, or a passkey
where `passkey` is needed, linking to the enrolment link adding it with the request as return target,
without redirecting. With `prompt=none`,
every case that would need the browser SHALL instead redirect with `error=login_required`;
`prompt=none` combined with another value SHALL be refused as `invalid_request`; other `prompt` values
SHALL be ignored. An admitted request SHALL redirect with `code`, `state` and `iss`.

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
- **WHEN** the bar is `password`, alice has a TOTP secret, her session's level is `password`, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login/mfa?return=/oauth2/authorize?…`, and after her code the code is issued with `acr` `mfa`

#### Scenario: Other acr_values ignored
- **WHEN** the bar is `password`, alice's session's level is `password`, and the request carries `acr_values=urn:example:loa:3`
- **THEN** a code is issued with `acr` `pwd`

#### Scenario: Second factor asked from a user without one
- **WHEN** bob has no second factor, his session's level is `password`, and the request carries `acr_values=mfa`
- **THEN** the response is a page linking to `/login?enrol=second-factor` with the request as return target, and no code is issued

#### Scenario: Second factor needed by the bar
- **WHEN** the bar is `second-factor`, alice has a TOTP secret and her session's level is `password`, and the request carries no `acr_values`
- **THEN** the response redirects to the step-up, and after her code the code is issued with `acr` `mfa`

#### Scenario: Step-up within max_age
- **WHEN** the bar is `second-factor`, alice's session's level is `password` and it authenticated 50 minutes ago, the request carries `max_age=3600`, and she completes the step-up 15 minutes later
- **THEN** the step-up returns to the request with `max_age=3600`, and the response then redirects to `/login`

#### Scenario: Passkey needed after a TOTP sign-in
- **WHEN** the bar is `passkey`, alice has a passkey and a TOTP secret, and her session's level is `second-factor`
- **THEN** the response redirects to the step-up, which offers only her passkey

#### Scenario: Passkey needed from a user without one
- **WHEN** the bar is `passkey`, and bob, who has only a TOTP secret and holds a session at the level `second-factor`, requests an authorization for crm
- **THEN** the response is a page saying that crm needs a passkey, linking to `/login?enrol=passkey` with the request as return target, and no code is issued

#### Scenario: Passkey session meets every need
- **WHEN** the bar is `passkey`, `passkey_sign_in` is on, alice's session comes from her passkey alone with user verification, and the request carries `acr_values=mfa`
- **THEN** a code is issued without a form

#### Scenario: Silent check against the bar
- **WHEN** the bar is `second-factor`, alice's session's level is `password`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`
