## ADDED Requirements

### Requirement: Sign-in policy
The idp SHALL keep one default sign-in policy and at most one per client, each with the fields
`require_mfa` and `require_passkey`, each true, false or unset. The default SHALL also name the fields that
clients may override. A client's effective value of a field SHALL be the default's value when the default
does not let clients override that field, else the client's own value when set, else the default's value;
an unset value of the default SHALL count as false. A client's own value of a field it may not override
SHALL be kept and SHALL have no effect. Requiring a passkey SHALL imply requiring a second factor. The
built-in client `idp-admin` SHALL have the default's values and SHALL have none of its own. A session SHALL
meet a policy when its level is `mfa` where a second factor is required, and when, in addition, its methods
contain `hwk` where a passkey is required. The policy SHALL govern authorizations and the admin app; the
profile app and its API SHALL accept any valid session. A code exchange or a refresh of a sign-in whose
methods do not meet its client's effective policy at that time SHALL be refused with `invalid_grant`
without revoking the sign-in, and introspecting the refresh token of such a sign-in SHALL answer
`{"active": false}`.

#### Scenario: Overridable, client on
- **WHEN** the default sets `require_mfa` off and lets clients override it, and crm sets it on
- **THEN** crm's effective `require_mfa` is on

#### Scenario: Overridable, client off
- **WHEN** the default sets `require_mfa` on and lets clients override it, and crm sets it off
- **THEN** crm's effective `require_mfa` is off

#### Scenario: Locked
- **WHEN** crm set `require_mfa` off while the default let it, and the default, set to on, then stops letting clients override it
- **THEN** crm's effective `require_mfa` is on, and crm's own value off is still stored

#### Scenario: Lock lifted again
- **WHEN** the default lets clients override `require_mfa` again after the locked case above
- **THEN** crm's effective `require_mfa` is off

#### Scenario: Nothing set
- **WHEN** neither the default nor crm sets anything
- **THEN** crm's effective `require_mfa` and `require_passkey` are off

#### Scenario: The admin client ignores overrides
- **WHEN** the default sets `require_mfa` on and lets clients override it, and crm sets it off
- **THEN** crm's effective `require_mfa` is off and `idp-admin`'s is on

#### Scenario: Passkey alone demands a second factor
- **WHEN** crm's effective `require_passkey` is on and its effective `require_mfa` is off, and alice's session's methods are `pwd`
- **THEN** her authorization for crm is not answered with a code until she has signed in with a passkey as second factor

#### Scenario: Profile exempt
- **WHEN** the default requires a second factor and bob, who has none, signs in with his password at `/login?return=/profile/security`
- **THEN** bob reaches `/profile/security` and can enrol a second factor

#### Scenario: Refresh after the policy tightened
- **WHEN** alice signed in to crm with `offline_access` and the methods `pwd otp mfa`, and crm's effective policy then requires a passkey
- **THEN** crm's next refresh is refused with `invalid_grant`, and introspecting its refresh token answers `{"active": false}`

#### Scenario: Policy relaxed again
- **WHEN** the policy of the case above is relaxed again before the refresh token expires
- **THEN** crm's next refresh with that token succeeds

#### Scenario: Code in flight
- **WHEN** a code is issued to crm for a session with the methods `pwd`, and crm's effective policy requires a second factor before the code is exchanged
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Refresh that still meets the policy
- **WHEN** alice signed in to crm with the methods `pwd hwk mfa`, and crm's effective policy then requires a passkey
- **THEN** crm's next refresh succeeds

## MODIFIED Requirements

### Requirement: Sign-in for authorization
An authorization request SHALL demand a second factor when `acr_values` contains `mfa` or the client's
effective sign-in policy requires a second factor, and SHALL demand a passkey when that policy requires a
passkey. It SHALL send the browser to `/login`, with the request as return target, when the
request carries no valid session; when `prompt=login` is given; when `max_age` is given and more whole
seconds have passed since the session authenticated than it allows, `max_age=0` always; and when the
session does not meet what the request demands and the user has a factor that would meet it: a second
factor where a second factor is demanded, a passkey where a passkey is. The return
target SHALL carry neither `prompt=login` nor `max_age`, which the sign-in satisfies. When the session does
not meet what the request demands and the user has no such factor, the response SHALL be a page saying
that the application needs a second factor, or a passkey where a passkey is demanded, linking
to `/profile/security`, without redirecting. With `prompt=none`, every case that would need the browser
SHALL instead redirect with `error=login_required`; `prompt=none` combined with another value SHALL be
refused as `invalid_request`; other `prompt` values SHALL be ignored. An admitted request SHALL redirect
with `code`, `state` and `iss`.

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
- **WHEN** alice has a TOTP secret, her session's level is `pwd`, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login`, and after her sign-in with password and code the code is issued with `acr` `mfa`

#### Scenario: Second factor demanded after a touch-only passkey sign-in
- **WHEN** `IDP_PASSKEY_LEVEL` is `sign-in`, alice's session comes from her security key alone without user verification, and the request carries `acr_values=mfa`
- **THEN** the response redirects to `/login`

#### Scenario: Second factor demanded from a user without one
- **WHEN** bob has no second factor and the request carries `acr_values=mfa`
- **THEN** the response is a page linking to `/profile/security` and no code is issued

#### Scenario: Second factor demanded by the policy
- **WHEN** crm's effective policy requires a second factor, alice has a TOTP secret and her session's level is `pwd`, and the request carries no `acr_values`
- **THEN** the response redirects to `/login`, and after her sign-in with password and code the code is issued with `acr` `mfa`

#### Scenario: Passkey demanded after a TOTP sign-in
- **WHEN** crm's effective policy requires a passkey, alice has a passkey and a TOTP secret, and her session's methods are `pwd otp mfa`
- **THEN** the response redirects to `/login`, and the second-factor step that follows her password offers only her passkey

#### Scenario: Passkey demanded from a user without one
- **WHEN** crm's effective policy requires a passkey, and bob, who has only a TOTP secret, holds a session with the methods `pwd otp mfa`
- **THEN** the response is a page saying that crm needs a passkey, linking to `/profile/security`, and no code is issued

#### Scenario: Passkey session meets both
- **WHEN** crm's effective policy requires a passkey and alice's session's methods are `hwk mfa`
- **THEN** a code is issued without a form

#### Scenario: Silent check against the policy
- **WHEN** crm's effective policy requires a second factor, alice's session's level is `pwd`, and the request carries `prompt=none`
- **THEN** the response redirects to the redirect URI with `error=login_required`

