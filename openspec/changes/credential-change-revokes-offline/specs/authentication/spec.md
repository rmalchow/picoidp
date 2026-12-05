## MODIFIED Requirements

### Requirement: Password reset
`/password/forgot` SHALL take a username or email and SHALL answer identically whether or not it names an
active user, and whether or not that user's email is verified, in content and in timing. For an active
user whose email is verified it SHALL email a link to `/password/reset` carrying a 256-bit token stored
only as its SHA-256 hash, valid for 30 minutes, usable once and only while the user is active; for any
other it SHALL send nothing. A user SHALL have at most one valid token: a new one replaces the old. A
token SHALL be usable only while the user's email is the address it was sent to, and a change of the
user's email address SHALL invalidate the pending token. At most one reset email per user
SHALL be sent per minute, whoever requests it. Setting a password through the link SHALL end every
session of the user and every application sign-in of the user made with `offline_access`, and SHALL mark
the user's email verified. The same email SHALL be sendable on behalf of an administrator, whether or not the user's email is verified, who never sees the token or the
password.

#### Scenario: Unknown address
- **WHEN** `nobody@example.org` is submitted to `/password/forgot`
- **THEN** the page is the same as for a known address and no email is sent

#### Scenario: Unverified address
- **WHEN** `bob`, whose email is not verified, is submitted to `/password/forgot`
- **THEN** the page is the same as for a verified address and no email is sent

#### Scenario: Token used twice
- **WHEN** a reset link sets a password and is then submitted again
- **THEN** the second submission is refused as an invalid or expired link

#### Scenario: Disabled user's link
- **WHEN** alice is disabled after requesting a reset and the link is then submitted
- **THEN** it is refused as an invalid or expired link

#### Scenario: Replaced token
- **WHEN** alice requests two resets two minutes apart
- **THEN** only the link in the second email works

#### Scenario: Email changed
- **WHEN** alice's email is changed after she requested a reset and the link is then submitted
- **THEN** it is refused as an invalid or expired link

#### Scenario: Link sent to a former address
- **WHEN** a reset link of alice's was sent to `alice@example.org`, her email is now `dora@evil.example`, and the link is submitted
- **THEN** it is refused as an invalid or expired link, and her email stays unverified

#### Scenario: Reset verifies
- **WHEN** an administrator sends bob, whose email is not verified, a password reset and bob sets a password through its link
- **THEN** bob's email is verified

#### Scenario: Reset ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and then sets a password through a reset link
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`
