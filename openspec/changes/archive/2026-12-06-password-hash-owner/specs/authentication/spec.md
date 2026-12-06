## MODIFIED Requirements

### Requirement: Password writes audited
Every write of a password hash (change, a password chosen after a sign-in code or by an enrolment link, rehash, sign-up) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password. An administrator's deletion of a password SHALL be recorded as `user.password.remove`, naming
the administrator as actor. A password write SHALL NOT change the user's `updated_at`.

#### Scenario: Code recorded
- **WHEN** alice chooses a new password after "Forgot your password?" and its code
- **THEN** a `user.password.set` event targets alice with detail `{"via":"code"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`

#### Scenario: User not touched
- **WHEN** alice's password is set, by alice after a sign-in code or by the dev seed
- **THEN** alice's `updated_at` is what it was before
