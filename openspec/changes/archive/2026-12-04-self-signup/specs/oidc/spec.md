## MODIFIED Requirements

### Requirement: Sign-in policy
The idp SHALL keep one default sign-in policy and at most one per client, each with the fields
`require_mfa` and `require_passkey`, each true, false or unset, and the sign-up fields of the `signup`
capability. The default SHALL also name the fields that clients may override. A client's effective value
of a field SHALL be the default's value when the default does not let clients override that field, else
the client's own value when set, else the default's value; an unset value of the default SHALL count as
false, and an unset sign-up folder of the default as no folder. A client's own value of a field it may
not override SHALL be kept and SHALL have no effect. Requiring a passkey SHALL imply requiring a second
factor. The built-in client `idp-admin` SHALL have the default's values and SHALL have none of its own. A
session SHALL meet a policy when its level is `mfa` where a second factor is required, and when, in
addition, its methods contain `hwk` where a passkey is required. The policy SHALL govern authorizations
and the admin app; the profile app and its API SHALL accept any valid session. A code exchange or a
refresh of a sign-in whose methods do not meet its client's effective policy at that time SHALL be refused
with `invalid_grant` without revoking the sign-in, and introspecting the refresh token of such a sign-in
SHALL answer `{"active": false}`.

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

#### Scenario: Sign-up field locked
- **WHEN** the default sets `allow_signup` off without letting clients override it, and crm keeps its own `allow_signup` on
- **THEN** crm's effective `allow_signup` is off
