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
when the user is re-enabled. A password chosen after a sign-in code, a password change and the adding of a user's first second
factor SHALL revoke every sign-in of that user made with `offline_access`, including those made in a session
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

#### Scenario: Password change ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and to `grafana` without it, both in her current session, and then changes her password in that session
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`, and `grafana`'s next refresh succeeds
