## MODIFIED Requirements

### Requirement: Refresh tokens
A refresh token SHALL be opaque, carry 256 random bits and be stored only as a hash. Every use SHALL return
a new refresh token and end the one used. Presenting a refresh token that has been replaced SHALL be
refused with `invalid_grant` and SHALL revoke the sign-in's current refresh token. A sign-in without
`offline_access` SHALL keep its refresh token only while the idp session it was issued in is valid, and at
most 8 hours after the sign-in; one with `offline_access` SHALL keep it for 30 days after its last use and at
most 90 days after the code exchange. A refresh SHALL issue an access token and an ID token carrying the
sign-in's original `auth_time`, `amr`, `acr` and `sid`. A `scope` parameter on a refresh SHALL narrow the new
tokens' scope and SHALL be refused with `invalid_scope` if it names a scope not granted. When the browser
signs in again as the same user, the sign-ins made in its previous session SHALL belong to the new session.
When a user becomes inactive, every sign-in of that user SHALL be revoked and SHALL NOT become valid again
when the user is re-enabled. Every new password, every deletion of a password and every factor added, replaced or removed SHALL revoke every sign-in of that user made with `offline_access`, including those made in a session
that stays; the user's other sign-ins SHALL keep depending only on their session. Ended sign-ins SHALL be deleted by a periodic purge.

#### Scenario: Rotation
- **WHEN** the client `wiki` refreshes with its refresh token
- **THEN** the response carries a new refresh token, and the one used is refused afterwards

#### Scenario: Replayed refresh token
- **WHEN** an old refresh token of a sign-in is presented after it was rotated
- **THEN** it is refused, and the sign-in's current refresh token is refused as well

#### Scenario: Online sign-in ends with the session
- **WHEN** alice signed in to `wiki` without `offline_access` and then signs out of the idp
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Offline sign-in outlives the session
- **WHEN** alice signed in to `wiki` with `offline_access` and then signs out of the idp
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Step-up for one app keeps another app's online sign-in
- **WHEN** alice is signed in to `wiki` without `offline_access`, and `grafana` sends her through `/login` again with `acr_values=mfa`
- **THEN** `wiki`'s next refresh succeeds

#### Scenario: Re-enabled user's offline sign-in stays revoked
- **WHEN** alice signed in to `wiki` with `offline_access`, and her account is disabled and then re-enabled
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Factor removal ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and to `grafana` without it, both in her current session, and then removes her authenticator app in My profile in that session
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`, and `grafana`'s next refresh succeeds

### Requirement: Sign-in policy
The idp SHALL keep one server-wide sign-in setting, with no per-client values: the bar `sign_in`, one of
`password`, `second-factor` and `passkey`, built-in `second-factor`; `passkey_sign_in`, whether passkeys
can sign in on their own, built-in false; and the sign-up fields of the `signup` capability. A sign-in's
level SHALL be the highest bar the factors it checked complete: `password` for a password;
`second-factor` for a password and a TOTP or recovery code; `passkey` for a password and any passkey, or
for a passkey alone whose answer carried user verification while `passkey_sign_in` is on; a passkey
alone without user verification SHALL complete no bar and SHALL create no session. The level SHALL be
computed when the sign-in completes and stored with the session and every grant made from it. Every
judgement of a sign-in SHALL compare its stored level with the level needed, in the order `password` <
`second-factor` < `passkey`, and SHALL NOT read its methods. The level needed SHALL be the bar, raised to
`second-factor` for an authorization request whose `acr_values` contains `mfa`. The setting SHALL govern
authorizations, the built-in client `idp-admin` and the admin app; the profile app and its API SHALL
accept any valid session. A code exchange or a refresh of a sign-in whose stored level is below the bar
at that time SHALL be refused with `invalid_grant` without revoking the sign-in, and introspecting the
refresh token of such a sign-in SHALL answer `{"active": false}`. Switching `passkey_sign_in` off SHALL
end, in the same transaction, every session and grant made without a password; while it is off, the
binary SHALL end them at start as well.

#### Scenario: Nothing set
- **WHEN** no sign-in setting is stored or configured
- **THEN** the bar is `second-factor` and passkeys cannot sign in on their own

#### Scenario: Levels
- **WHEN** alice signs in with her password alone, then with her password and an authenticator code, then with her password and her security key touched without user verification
- **THEN** the sessions' levels are `password`, `second-factor` and `passkey`

#### Scenario: Passkey alone with user verification
- **WHEN** `passkey_sign_in` is on and alice signs in with her synced passkey alone and its biometric
- **THEN** the session's level is `passkey`

#### Scenario: Passkey bar without passkey sign-in
- **WHEN** the bar is `passkey`, `passkey_sign_in` is off, and alice holds a session of her password and her passkey
- **THEN** her authorization for crm is answered with a code

#### Scenario: Profile below the bar
- **WHEN** the bar is `second-factor` and bob, who has no second factor, signs in with his password at `/login?return=/profile/security`
- **THEN** bob reaches `/profile/security`, whose "Add an authenticator app" links to `/login?enrol=totp`

#### Scenario: Refresh after the bar was raised
- **WHEN** alice signed in to crm with `offline_access` at the level `second-factor`, and the bar is then set to `passkey`
- **THEN** crm's next refresh is refused with `invalid_grant`, and introspecting its refresh token answers `{"active": false}`

#### Scenario: Bar lowered again
- **WHEN** the bar of the case above is set back to `second-factor` before the refresh token expires
- **THEN** crm's next refresh with that token succeeds

#### Scenario: Code in flight
- **WHEN** a code is issued to crm for a session at the level `password` while the bar is `password`, and the bar is set to `second-factor` before the code is exchanged
- **THEN** the exchange is refused with `invalid_grant`

#### Scenario: Passkey sign-in switched off
- **WHEN** alice holds a session made with her passkey alone and a refresh token of crm made in it, bob a session of his password and his passkey, and an administrator switches `passkey_sign_in` off
- **THEN** alice's session and crm's refresh token have ended, and bob's session is still valid

#### Scenario: Switched off by configuration
- **WHEN** the stored `passkey_sign_in` is on, alice holds a session made with her passkey alone, and the binary restarts with `IDP_SETTING_PASSKEY_SIGN_IN=false`
- **THEN** alice's session has ended

#### Scenario: Methods not judged
- **WHEN** alice's session's methods are `pwd hwk mfa` from her security key touched without user verification, and the bar is `passkey`
- **THEN** her session meets the bar
