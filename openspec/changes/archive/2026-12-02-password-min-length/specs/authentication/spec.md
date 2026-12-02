## MODIFIED Requirements

### Requirement: Password storage
A user SHALL have at most one password, stored only as an Argon2id hash (m=19456 KiB, t=2, p=1) of
HMAC-SHA256 of the password keyed with the pepper, in PHC string format naming the pepper by an id
derived from it. A user without a stored hash SHALL NOT be able to sign in with a password. A new
password SHALL be at least 6 and at most 1024 characters long, with no composition rules. When a
sign-in succeeds against a hash made with other parameters or another pepper than the current ones, the
hash SHALL be replaced by one made with the current ones, unless the stored hash changed in the meantime.

#### Scenario: Short password
- **WHEN** a user sets the password `horse` (5 characters)
- **THEN** it is refused, naming the minimum length

#### Scenario: Stored form
- **WHEN** a user sets a password
- **THEN** the stored value starts with `$argon2id$v=19$m=19456,t=2,p=1,` and does not contain the password

#### Scenario: Rehash after pepper rotation
- **WHEN** a user signs in whose hash was made with the pepper now set as `IDP_PASSWORD_PEPPER_PREVIOUS`
- **THEN** the sign-in succeeds and the stored hash afterwards names the current pepper
