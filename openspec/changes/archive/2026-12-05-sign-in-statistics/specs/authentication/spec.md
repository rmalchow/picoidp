## ADDED Requirements

### Requirement: Sign-in events audited
The binary SHALL record an audit event for every completed sign-in (`signin.success`), every failed
password, passkey, second-factor or email verification code check of an attempt the throttle admitted
(`signin.failure`), every self-service password-reset request the throttle admitted
(`user.password.reset.request`), and a refusal by the throttle (`signin.throttled`) when one of the keys
refusing it has not been refused since its last admitted attempt. Input refused before the throttle is
asked SHALL record nothing. An event SHALL target the user when the entered name, the pending sign-in,
the passkey or the session resolves to one, and SHALL have no target otherwise. Its actor SHALL be the user for a completed sign-in and for a
signed-in user's own request, and anonymous otherwise. Its detail SHALL name the step and MAY name the
reason or the factor; it SHALL NOT contain the entered name, a password, code, token, link or cookie.
A completed sign-in's event SHALL be recorded in the transaction that creates the session; any other
event that cannot be recorded SHALL be logged and SHALL NOT change the response. Recording SHALL NOT
make the responses or their timing differ where the sign-in and reset rules require them to be the
same.

#### Scenario: Wrong password
- **WHEN** a wrong password for `alice` is posted to `/login`
- **THEN** a `signin.failure` event targets alice with an anonymous actor and the step `password`

#### Scenario: Unknown name
- **WHEN** `hunter2` is posted as the name to `/login` and names no user
- **THEN** a `signin.failure` event without target is recorded, and no event contains `hunter2`

#### Scenario: Completed sign-in
- **WHEN** alice signs in with her password and TOTP code
- **THEN** one `signin.success` event targets alice, names her as actor and records the methods `pwd otp mfa`

#### Scenario: Wrong second factor
- **WHEN** alice posts a wrong TOTP code to `/login/mfa`
- **THEN** a `signin.failure` event targets alice with the step `second_factor` and does not contain the code

#### Scenario: Wrong email code
- **WHEN** bob posts a wrong code to `/login/email`
- **THEN** a `signin.failure` event targets bob with the step `email_code`

#### Scenario: Throttle refusals recorded once
- **WHEN** ten sign-ins for `alice` are refused with 429 within the delay after her fifth failure
- **THEN** one `signin.throttled` event targets alice

#### Scenario: Self-service reset request
- **WHEN** `alice` is submitted to `/password/forgot`
- **THEN** a `user.password.reset.request` event targets alice with an anonymous actor and `{"via":"forgot"}`, and the page is the same as for an unknown name

#### Scenario: Refused before the throttle
- **WHEN** bob posts an empty code to `/login/email` twenty times
- **THEN** no `signin.failure` event is recorded for these posts
