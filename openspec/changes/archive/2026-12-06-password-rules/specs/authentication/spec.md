## MODIFIED Requirements

### Requirement: Password storage
A user SHALL have at most one password, stored only as an Argon2id hash (m=19456 KiB, t=2, p=1) of
HMAC-SHA256 of the password keyed with the pepper, in PHC string format naming the pepper by an id
derived from it. A user without a stored hash SHALL NOT be able to sign in with a password. A new
password SHALL be at least 8 and at most 1024 characters long, and SHALL NOT equal the user's username,
email or the email's local part, compared after Unicode NFC normalisation and case folding; there SHALL
be no composition rules and no list of common passwords. These rules SHALL be enforced by the server on
every path that sets a password, and every form that takes a new password SHALL state them, as one line,
before the password is typed. A stored password SHALL NOT be checked against them: a shorter password set
earlier keeps working. When a
sign-in succeeds against a hash made with other parameters or another pepper than the current ones, the
hash SHALL be replaced by one made with the current ones, unless the stored hash changed in the meantime.

#### Scenario: Short password
- **WHEN** a user sets the password `horse12` (7 characters)
- **THEN** it is refused, naming the minimum length

#### Scenario: Password is the email's local part
- **WHEN** alice, whose email is `Alice.Smith@example.org`, sets the password `alice.smith`
- **THEN** it is refused, saying it must not be her name or email

#### Scenario: Rules before typing
- **WHEN** a user opens a form that sets a new password
- **THEN** it states "At least 8 characters. Not your name or email." before the password field is filled

#### Scenario: Older short password
- **WHEN** bob signs in with the 6-character password he set before these rules
- **THEN** the sign-in succeeds

#### Scenario: Stored form
- **WHEN** a user sets a password
- **THEN** the stored value starts with `$argon2id$v=19$m=19456,t=2,p=1,` and does not contain the password

#### Scenario: Rehash after pepper rotation
- **WHEN** a user signs in whose hash was made with the pepper now set as `IDP_PASSWORD_PEPPER_PREVIOUS`
- **THEN** the sign-in succeeds and the stored hash afterwards names the current pepper
