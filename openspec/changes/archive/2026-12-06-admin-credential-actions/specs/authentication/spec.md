## MODIFIED Requirements

### Requirement: Password writes audited
Every write of a password hash (change, a password chosen after a sign-in code, rehash, sign-up) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password. An administrator's deletion of a password SHALL be recorded as `user.password.remove`, naming
the administrator as actor.

#### Scenario: Code recorded
- **WHEN** alice chooses a new password after "Forgot your password?" and its code
- **THEN** a `user.password.set` event targets alice with detail `{"via":"code"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`

### Requirement: Password set ends other sign-ins
A password change, a password chosen after a sign-in code, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, every
application sign-in of the user made with `offline_access`, and the user's mail codes, and SHALL mail the
user that the sign-in settings changed, naming no secret. The session making the change, or the session
the sign-in creates, SHALL stay; an administrator's change keeps no session of the user.

#### Scenario: Forgot ends other sessions
- **WHEN** alice, signed in on her laptop and with `offline_access` in `wiki`, chooses a new password after "Forgot your password?" on her phone
- **THEN** the laptop's session ends, `wiki`'s next refresh is refused with `invalid_grant`, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Administrator deletes the password
- **WHEN** carol deletes the password of alice, who is signed in on her laptop
- **THEN** the laptop's session ends and alice is mailed that her sign-in settings changed
