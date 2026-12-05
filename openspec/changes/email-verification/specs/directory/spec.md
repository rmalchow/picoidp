## MODIFIED Requirements

### Requirement: Users
A user SHALL have a username and an email address, each unique across the directory when compared
case-insensitively, a flag telling whether that email is verified, a display name, an optional given and family name, an enabled flag, an optional
expiry time and the time it was approved, which a user awaiting approval does not have. A user created by
an administrator or by the bootstrap SHALL be approved at its creation. A username SHALL NOT contain `@` or
white space. An email SHALL be a bare address, without a display name. A user's email SHALL be unverified
when created by an administrator or by the bootstrap, and SHALL become unverified whenever its value
changes; it SHALL become verified only by the verification rules of authentication and signup. A user SHALL be active only while
enabled, approved and not past its expiry time. A sign-in name containing `@` SHALL identify a user by
email, any other by username. Invalid attributes SHALL be refused with the offending field named.

#### Scenario: Case-insensitive uniqueness
- **WHEN** a user `Alice` is created while a user `alice` exists
- **THEN** the creation is refused as a conflict on the username

#### Scenario: Username with an at sign
- **WHEN** a user is created with the username `bob@example.org`
- **THEN** the creation is refused naming the username

#### Scenario: Expired user
- **WHEN** a user is enabled and its expiry time has passed
- **THEN** the user is not active

#### Scenario: Lookup by email
- **WHEN** a user is looked up by `Alice@Example.org` and a user has the email `alice@example.org`
- **THEN** that user is returned

#### Scenario: Awaiting approval
- **WHEN** a user is enabled, not expired and awaiting approval
- **THEN** the user is not active

#### Scenario: Created by an administrator
- **WHEN** an administrator creates the user `dave`
- **THEN** `dave` is approved at his creation time and his email is not verified

#### Scenario: Email changed
- **WHEN** an administrator changes the email of alice, whose email is verified, from `alice@example.org` to `alice.smith@example.org`
- **THEN** her email is not verified, and the `user.update` event records the email and the verification state each with old and new value

#### Scenario: Email unchanged
- **WHEN** an administrator changes the display name of alice, whose email is verified
- **THEN** her email stays verified

#### Scenario: Existing users after the upgrade
- **WHEN** an installation whose users predate approval is upgraded
- **THEN** every existing user is approved at its creation time

#### Scenario: Existing emails after the upgrade
- **WHEN** an installation whose users predate email verification is upgraded
- **THEN** every existing user's email is not verified
