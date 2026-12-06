## MODIFIED Requirements

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check or `sign-in` code of such a user, the pending sign-in flow SHALL continue at `/login/mfa`,
holding the return target. `/login/mfa` SHALL offer the user's factors of the second-factor methods
switched on, a TOTP code and every passkey; where the user holds none of those, every factor they hold;
and a recovery code while any remains. Where it offers passkeys but not the TOTP secret the user holds,
it SHALL say that the server accepts only a passkey there. The recovery-code form SHALL be shown in
place of the other forms, not beside them: when asked for (`?use=recovery`), after a wrong recovery
code, and when it is the only factor offered; the page SHALL link from one view to the other. A factor it does not offer SHALL be refused
as wrong. A correct factor SHALL, after a sign-in code, continue with the new-password step, and
otherwise continue with the confirm code, the enrolment step or the session as those require, adding
the kind `totp`, `recovery` or `passkey`. A wrong factor SHALL be answered with 401 and no session. A
pending sign-in flow not valid under the pending sign-in flow rules SHALL create no session;
`GET /login/mfa` without a valid pending sign-in SHALL serve the step-up where it applies, and SHALL
otherwise redirect to `/login`.

#### Scenario: TOTP accepted
- **WHEN** alice, whose email is verified, after her password posts the current code of her authenticator app to `/login/mfa`
- **THEN** a session is created, the flow cookie is cleared and the response redirects to the return target

#### Scenario: TOTP accepted, email not verified
- **WHEN** carl, whose email is not verified, after his password posts the current code of his authenticator app to `/login/mfa`
- **THEN** no session is created, a `confirm` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Expired
- **WHEN** alice posts a correct code sixteen minutes after her password
- **THEN** no session is created and she is sent to `/login`

#### Scenario: Password changed meanwhile
- **WHEN** alice's password is changed between her password step and her correct code
- **THEN** no session is created

#### Scenario: Passkey only
- **WHEN** `second_factors` is `[passkey]`, and alice, who has a passkey and a TOTP secret, posts her password
- **THEN** `/login/mfa` offers her passkey and her recovery codes, not her TOTP code, and says that the server accepts only a passkey there

#### Scenario: Code refused where it is off
- **WHEN** `second_factors` is `[passkey]` and alice, who has a passkey and a TOTP secret, posts the current code of her authenticator app to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Only a factor of a method switched off
- **WHEN** `second_factors` is `[passkey]`, and bob, who has only a TOTP secret, posts his password
- **THEN** `/login/mfa` offers his TOTP code, and after it the sign-in offers only adding a passkey

#### Scenario: Security key touched only
- **WHEN** `second_factors` is `[totp, passkey]`, and dave, whose only second factor is a security key without a PIN, answers `/login/mfa` by touching it
- **THEN** a session of `password passkey` is created

#### Scenario: Recovery code
- **WHEN** alice, whose email is verified, after her password posts a recovery code to `/login/mfa`
- **THEN** no session is created, a `confirm` code is mailed and the response redirects to `/login/code`

#### Scenario: Recovery code in place of the authenticator
- **WHEN** alice, who has a TOTP secret and recovery codes, follows "Use a recovery code" on `/login/mfa`
- **THEN** the page shows the recovery-code form alone, with one Verify button, and a link back to the authenticator app
