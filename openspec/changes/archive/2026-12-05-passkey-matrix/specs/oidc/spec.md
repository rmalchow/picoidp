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

### Requirement: Token format
Access tokens and ID tokens SHALL be JWTs signed with RS256 by the current signing key and naming its key
id. They SHALL be valid for 5 minutes unless the client sets another lifetime. Every token issued for a
user SHALL carry `iss`, `sub` (the user's id), `aud` (the client id), `iat`, `exp`, and the sign-in's
`auth_time`, `amr`, `acr` and `sid`, `amr` being the session's methods and `acr` its level. An ID token
SHALL carry the authorization request's `nonce`, when it had one, and the claims of the granted scopes.
An access token SHALL carry `client_id`, `scope` and a unique `jti`, with the header type `at+jwt`. No
token SHALL carry the session's passkey kinds.

#### Scenario: Sign-in with a passkey
- **WHEN** alice signed in to the idp with a passkey whose answer carried user verification and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk","mfa"]` and `acr` `mfa`

#### Scenario: Sign-in with a passkey without user verification
- **WHEN** crm's effective `passkey_key` is `sign-in`, alice signed in to crm with her security key alone without user verification, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["hwk"]` and `acr` `pwd`

#### Scenario: After a step-up
- **WHEN** alice signed in with her password, completed a step-up with her TOTP code, and a code is exchanged for her
- **THEN** the ID token carries `amr` `["pwd","otp","mfa"]`, `acr` `mfa` and the `auth_time` of her password sign-in

#### Scenario: Nonce
- **WHEN** the authorization request carried `nonce=n-0S6_WzA2Mj`
- **THEN** the ID token from the code exchange carries `nonce` `n-0S6_WzA2Mj`

### Requirement: Sign-in policy
The idp SHALL keep one default sign-in policy and at most one per client, each with the fields
`require_mfa` and `require_passkey`, each true, false or unset; the passkey uses `passkey_key_uv`,
`passkey_key`, `passkey_synced_uv` and `passkey_synced`, for an answer of a security key or a synced
passkey with or without user verification, each `sign-in`, `second-factor`, `none` or unset; and the
sign-up fields of the `signup` capability. The default SHALL also name the fields that clients may
override. A client's effective value of a field SHALL be the default's value when the default does not
let clients override that field, else the client's own value when set, else the default's value; an
unset value of the default SHALL count as its built-in value: false for a boolean, no folder for the
sign-up folder, `sign-in` for `passkey_key_uv` and `passkey_synced_uv`, and `second-factor` for
`passkey_key` and `passkey_synced`. A client's own value of a field it may not override SHALL be kept
and SHALL have no effect. Requiring a passkey SHALL imply requiring a second factor. The built-in client
`idp-admin` SHALL have the default's values and SHALL have none of its own. Under a policy, a sign-in's
password, TOTP and recovery code SHALL count; a passkey used after the password SHALL count where the use
of its recorded kind is `second-factor` or `sign-in`; and a passkey used alone SHALL count where its use
is `sign-in`, as two factors with user verification and as one without. A sign-in SHALL meet a policy
when what counts includes a first factor, two factors where a second factor is required, and a passkey
where a passkey is required; a sign-in whose methods name a passkey and that records no passkey kind
SHALL instead meet it when its level is `mfa` where a second factor is required and its methods contain
`hwk` where a passkey is required. The policy SHALL govern authorizations and the admin app; the profile
app and its API SHALL accept any valid session whose first factor counts under the default's passkey
uses, and SHALL treat any other as no session. A code exchange or a refresh of a sign-in that does not
meet its client's effective policy at that time SHALL be refused with `invalid_grant` without revoking
the sign-in, and introspecting the refresh token of such a sign-in SHALL answer `{"active": false}`.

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
- **THEN** crm's effective `require_mfa` and `require_passkey` are off, its `passkey_key_uv` and `passkey_synced_uv` are `sign-in`, and its `passkey_key` and `passkey_synced` are `second-factor`

#### Scenario: Passkey use overridden
- **WHEN** the default lets clients override `passkey_synced_uv`, and hr sets it to `second-factor`
- **THEN** hr's effective `passkey_synced_uv` is `second-factor` and wiki's is `sign-in`

#### Scenario: The admin client ignores overrides
- **WHEN** the default sets `require_mfa` on and lets clients override it, and crm sets it off
- **THEN** crm's effective `require_mfa` is off and `idp-admin`'s is on

#### Scenario: Passkey alone demands a second factor
- **WHEN** crm's effective `require_passkey` is on and its effective `require_mfa` is off, and alice's session's methods are `pwd`
- **THEN** her authorization for crm is not answered with a code until she has added a passkey as second factor

#### Scenario: Passkey not counted
- **WHEN** crm requires a passkey, its effective `passkey_synced` is `none`, and alice's session's methods are `pwd hwk mfa` with the passkey kinds `synced`
- **THEN** her session does not meet crm's policy

#### Scenario: Profile exempt
- **WHEN** the default requires a second factor and bob, who has none, signs in with his password at `/login?return=/profile/security`
- **THEN** bob reaches `/profile/security` and can enrol a second factor

#### Scenario: Profile under the default's passkey uses
- **WHEN** crm's effective `passkey_key` is `sign-in`, the default's is `second-factor`, and alice, signed in to crm with her security key alone without user verification, opens `/profile/security`
- **THEN** the response redirects to `/login?return=/profile/security`, and her session remains valid for crm

#### Scenario: Refresh after the policy tightened
- **WHEN** alice signed in to crm with `offline_access` and the methods `pwd otp mfa`, and crm's effective policy then requires a passkey
- **THEN** crm's next refresh is refused with `invalid_grant`, and introspecting its refresh token answers `{"active": false}`

#### Scenario: Policy relaxed again
- **WHEN** the policy of the case above is relaxed again before the refresh token expires
- **THEN** crm's next refresh with that token succeeds

#### Scenario: Refresh after a passkey use lowered
- **WHEN** alice signed in to hr with `offline_access`, the methods `hwk mfa` and the passkey kinds `synced-uv`, and hr's effective `passkey_synced_uv` is then set to `second-factor`
- **THEN** hr's next refresh is refused with `invalid_grant`

#### Scenario: Code in flight
- **WHEN** a code is issued to crm for a session with the methods `pwd`, and crm's effective policy requires a second factor before the code is exchanged
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Refresh that still meets the policy
- **WHEN** alice signed in to crm with the methods `pwd hwk mfa` and the passkey kinds `key`, and crm's effective policy then requires a passkey
- **THEN** crm's next refresh succeeds

#### Scenario: Sign-in without recorded kinds
- **WHEN** alice holds a sign-in of crm with the methods `pwd hwk mfa` and no passkey kinds, and crm's effective `passkey_key` and `passkey_synced` are `none`
- **THEN** crm's next refresh succeeds

#### Scenario: Sign-up field locked
- **WHEN** the default sets `allow_signup` off without letting clients override it, and crm keeps its own `allow_signup` on
- **THEN** crm's effective `allow_signup` is off
