## ADDED Requirements

### Requirement: Recent mail code counts
A correct `sign-in` or `confirm` code accepted in the flow SHALL count as the second factor `mail` where
the enrolment step would offer "Email me a code instead" because the flow's factor kinds do not meet what
its return target needs, while `mail` is on, until 5 minutes after the code was accepted, and only while
the user has chosen no factor to add, the flow follows no enrolment link but "Confirm it's you", and no
recovery code was used in it: the
sign-in SHALL then add the kind `mail` and the method `mail` and complete without the enrolment step and
without mailing a `second-factor` code. A flow that has not accepted a code in it SHALL NOT count one.
After 5 minutes the flow SHALL continue as it would without the code.

#### Scenario: Password chosen after a sign-in code
- **WHEN** `second_factors` is `[totp, mail]`, a second factor is required, and carl, who has no password and no second factor, posts his `sign-in` code and chooses a password 2 minutes later
- **THEN** a session of `password mail` with the methods `pwd mail` is created, no enrolment is offered, and carl received one mail in the whole sign-in

#### Scenario: Too late
- **WHEN** the same carl chooses his password 6 minutes after his `sign-in` code
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", as without the earlier code

#### Scenario: Confirm code then second factor
- **WHEN** `second_factors` is `[totp, mail]`, a second factor is required, and bob, whose email is not verified and who has only a password, posts his password and then the `confirm` code
- **THEN** a session of `password mail` is created and no `second-factor` code is mailed

#### Scenario: Factor chosen before the code
- **WHEN** `second_factors` is `[totp, mail]`, a second factor is required, and carl, who has a password and a verified address, posts his password, chooses "Add an authenticator app" and posts the `confirm` code
- **THEN** the authenticator app is offered, and no session of `password mail` is created

#### Scenario: Enrolment link
- **WHEN** `second_factors` is `[totp, mail]` and carl, after a `sign-in` code and a new password, follows `/login?enrol=second-factor`
- **THEN** the sign-in offers an authenticator app and "Email me a code instead"

#### Scenario: Mail code switched off
- **WHEN** `second_factors` is `[totp]`, a second factor is required, and carl posts his `sign-in` code and chooses a password
- **THEN** the sign-in offers an authenticator app without a further code

#### Scenario: Held factor still asked
- **WHEN** `second_factors` is `[totp, mail]` and alice, who has a TOTP secret, posts the code after "Forgot your password?"
- **THEN** the second-factor step still asks her authenticator's code

#### Scenario: Nothing needed
- **WHEN** `second_factors` is empty and carl posts his `sign-in` code and chooses a password
- **THEN** a session of `password` is created, without the kind `mail`

#### Scenario: After a recovery code
- **WHEN** `second_factors` is `[passkey, mail]`, and bob, who has only a TOTP secret and recovery codes, posts his password, a recovery code and the `confirm` code
- **THEN** the sign-in offers adding a passkey and "Email me a code instead"

#### Scenario: Sign-up without a code
- **WHEN** `second_factors` is `[totp, mail]`, a second factor is required, and nina completes her sign-up through its link
- **THEN** the sign-in offers an authenticator app and "Email me a code instead"

## MODIFIED Requirements

### Requirement: Code step
`/login/code` SHALL say "Check your email" and that the code is valid for 10 minutes, without naming the
address, and SHALL say why the code is asked by what asked for it, never by anything about the account
beyond what the page sequence already showed: to reset the password after "Forgot your password?",
that the account has no password yet for another `sign-in` code, to make sure it is the user for a
`confirm` code, and as the second step for a `second-factor` code. It SHALL take
the code, offer sending a new code and offer a way back to `/login`. It SHALL
work without scripts. An empty code SHALL be answered with 401 and not counted. A wrong code SHALL be
answered with 401 and no session. A correct `sign-in` code SHALL continue with the second-factor step for
a user with a second factor and otherwise with the new-password step; a correct `confirm` code SHALL
continue with the enrolment step where it applies, else complete the sign-in with the methods and factor
kinds of the flow's earlier steps; a correct
`second-factor` code SHALL add the kind `mail` and the method `mail` and complete the sign-in. A
`second-factor` code SHALL be refused, and the flow ended, while `mail` is off, and a flow of a passkey
alone SHALL end at its `confirm` code while passkeys cannot sign in on their own. Sending a new code
SHALL answer with the same page and notice whether or not a mail went out; beyond 30 requests a minute
from one client address it SHALL start nothing.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Code by mail switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

#### Scenario: Why the code, after Forgot
- **WHEN** "Forgot your password?" is pressed for `alice` and for a name no account has
- **THEN** both code pages say "To reset your password, enter the code we sent. Valid for 10 minutes."

#### Scenario: New code notice
- **WHEN** carl asks for a new code, whether or not a mail goes out
- **THEN** the page says "If we can reach your address, a new code is on its way (at most one a minute, a few a day). Use the newest code you got, and check your spam folder."

### Requirement: Enrolment step
After the first factor, every factor the user holds and a password the flow asks for, a sign-in SHALL
add, before its session, a second factor where the flow's factor kinds do not meet what its return
target needs: a choice among the second-factor methods switched on of an authenticator app and a
passkey, and, while `mail` is on and the user holds no TOTP secret and no passkey of a method switched
on, "Email me a code instead", which mails a `second-factor` code and completes the sign-in with it, unless a
recent mail code counts in its place. It SHALL also add what
an enrolment link names while that method is on, `second-factor` offering the same choices, and after
a recovery code SHALL offer a replacement among the methods switched on, which the user MAY decline
when the setting is met. A password SHALL be added first where an enrolment link names it, or where
the user has none and `passkey_sign_in` is off or the user has no passkey. Nothing SHALL be enrolled
before every earlier step passed. The choices SHALL be posted, never followed by a link. A new
authenticator SHALL replace the user's TOTP secret; a passkey SHALL never be removed by the flow.
The step SHALL name what it adds in its page title and heading alike, in plain words ("Set up two-step
sign-in", "Add a passkey"); declining an optional replacement ("Skip, sign me in") and ending the
sign-in ("Stop signing in") SHALL be labelled apart. Adding a factor SHALL create the session with the factor's kind added, recording the factor as
proved; the user's first second factor SHALL issue a set of recovery codes, shown once after it. A
passkey added without user verification SHALL be followed by the advice to give the key a PIN to sign
in with it alone, only while `passkey_sign_in` is on.

#### Scenario: Second factor required
- **WHEN** `second_factors` is `[totp, passkey]` and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session of `password totp` and shows ten recovery codes

#### Scenario: Only a passkey on
- **WHEN** `second_factors` is `[passkey]` and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the sign-in says that the server requires a passkey and offers only adding one

#### Scenario: Code by mail offered
- **WHEN** `second_factors` is `[totp, mail]` and carl, who has only a password and a verified address, posts his password
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", mails nothing yet, and choosing the mail code mails a `second-factor` code and redirects to `/login/code`

#### Scenario: Code by mail not offered to a holder
- **WHEN** `second_factors` is `[totp, mail]` and bob, who has only a password and a TOTP secret, signs in with his password and code
- **THEN** a session is created without an enrolment, and the mail code is offered nowhere in the sign-in

#### Scenario: Code by mail offered to a holder of a factor switched off
- **WHEN** `second_factors` is `[passkey, mail]` and bob, who has only a TOTP secret, signs in for crm with his password and code
- **THEN** the sign-in offers adding a passkey and "Email me a code instead", and the mailed code completes a session of `password totp mail`

#### Scenario: Nothing to add
- **WHEN** a second factor is required and alice, who has a TOTP secret, signs in with her password and code while `totp` is on
- **THEN** a session is created without an enrolment

#### Scenario: Replacement after a recovery code
- **WHEN** `second_factors` is `[totp, passkey]` and alice signs in with her password, a recovery code and the confirm code
- **THEN** the sign-in offers a new authenticator app or a passkey, "Skip, sign me in" and "Stop signing in", and a new authenticator replaces her old TOTP secret

#### Scenario: PIN hint
- **WHEN** `passkey_sign_in` is on and alice adds a security key that answers without user verification
- **THEN** the sign-in says the key was added as a second factor and that it signs in alone only with a PIN

#### Scenario: No PIN hint while passkeys may not sign in alone
- **WHEN** `passkey_sign_in` is off and alice adds the same key
- **THEN** no PIN advice is shown

### Requirement: Confirm code before enrolment
A sign-in SHALL require a correct `confirm` code before its enrolment step when the address is not
verified and when a user who proved only a password is about to add a first second factor, and, after a
recovery code, before its session, its password write or its enrolment step, whatever the sign-in
adds; unless the flow already used a mail code. Where "Email me a code instead" is among the
choices, the `confirm` code a first second factor after a password alone requires SHALL be sent only
once the user chooses an authenticator app or a passkey.

#### Scenario: Password alone, first factor
- **WHEN** `second_factors` is `[totp, passkey]` and alice, who has only a password, posts her password
- **THEN** a `confirm` code is mailed and nothing is offered for enrolment until it is entered

#### Scenario: Deferred while a mail code is offered
- **WHEN** `second_factors` is `[totp, mail]`, carl, who has only a password and a verified address, posts his password and chooses "Add an authenticator app"
- **THEN** a `confirm` code is mailed then, and the authenticator app is offered after it

#### Scenario: After a sign-in code
- **WHEN** `second_factors` is `[totp, passkey]`, and carl, without a password, passes the `sign-in` code and chooses a password
- **THEN** the enrolment step follows without a further code

#### Scenario: Recovery code with nothing to add
- **WHEN** `second_factors` is empty, alice holds a TOTP secret, and she follows `/login?enrol=password` and posts her password and a recovery code
- **THEN** a `confirm` code is mailed and no password can be chosen before it is entered
