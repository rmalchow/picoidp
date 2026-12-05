## MODIFIED Requirements

### Requirement: Password change
`POST /api/me/password` SHALL change the caller's password. It SHALL require the current password, which
SHALL be checked through the sign-in throttle; a wrong current password SHALL be refused with a distinct
error code and change nothing. A current password over 1024 characters SHALL be such a wrong one,
refused without the stored password being read. A new password SHALL obey the password rules. A change SHALL end every other
session of the caller and every application sign-in of the caller made with `offline_access`, including
those made in the current session, invalidate any pending reset link, and keep the current session.

#### Scenario: Wrong current password
- **WHEN** alice posts a password change with a wrong current password
- **THEN** the change is refused and her password and sessions are unchanged

#### Scenario: Password changed
- **WHEN** alice changes her password while she has two other sessions
- **THEN** the other two sessions end and the current one stays

#### Scenario: Throttled
- **WHEN** alice posts a sixth password change within one second of her fifth wrong current password
- **THEN** it is refused with 429 and a `Retry-After` header

#### Scenario: Over-long current password
- **WHEN** alice posts a password change with a current password of 2000 characters
- **THEN** it is refused as a wrong current password, counted by the throttle, and her password is unchanged

### Requirement: Recent authentication
Setting up or removing a TOTP secret, registering or removing a passkey and issuing recovery codes SHALL be
refused with 403 and the code `reauth_required` unless the caller's session authenticated within the last
15 minutes. The app SHALL then offer to sign in again, returning to `/profile/security`. Adding a second
factor while the caller has none SHALL end every other session of the caller and every application
sign-in of the caller made with `offline_access`, including those made in the current session.

#### Scenario: Old session
- **WHEN** alice, whose session authenticated two hours ago, deletes her TOTP secret
- **THEN** the request is refused with 403 `reauth_required` and the secret remains

#### Scenario: First factor ends other sessions
- **WHEN** alice, signed in on two devices with her password, sets up TOTP on one of them
- **THEN** her session on the other device no longer exists and the session she used remains

#### Scenario: First factor ends offline sign-ins
- **WHEN** alice, signed in to `wiki` with `offline_access` from her current session, sets up TOTP in that session
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Renaming allowed
- **WHEN** alice, whose session authenticated two hours ago, renames a passkey
- **THEN** the name changes
