## MODIFIED Requirements

### Requirement: Password change
`POST /api/me/password` SHALL change the caller's password. It SHALL require the current password, which
SHALL be checked through the sign-in throttle; a wrong current password SHALL be refused with a distinct
error code and change nothing. A current password over 1024 characters SHALL be such a wrong one,
refused without the stored password being read. A new password SHALL obey the password rules, which the form SHALL state beside the new password before it is typed. A change SHALL end every other
session of the caller and every application sign-in of the caller made with `offline_access`, including
those made in the current session, end the caller's mail codes, keep the current session, and mail the
caller that the sign-in settings changed.

#### Scenario: Wrong current password
- **WHEN** alice posts a password change with a wrong current password
- **THEN** the change is refused and her password and sessions are unchanged

#### Scenario: Password changed
- **WHEN** alice changes her password while she has two other sessions
- **THEN** the other two sessions end, the current one stays, and alice is mailed that her sign-in settings changed

#### Scenario: Throttled
- **WHEN** alice posts a sixth password change within one second of her fifth wrong current password
- **THEN** it is refused with 429 and a `Retry-After` header

#### Scenario: Over-long current password
- **WHEN** alice posts a password change with a current password of 2000 characters
- **THEN** it is refused as a wrong current password, counted by the throttle, and her password is unchanged

#### Scenario: Rules shown
- **WHEN** alice opens "Change password" in My profile
- **THEN** "At least 8 characters. Not your name or email." is shown with the new password field
