## ADDED Requirements

### Requirement: Recent mail code counts
A flow SHALL mail at most one code that proves the address: a correct `sign-in` or `confirm` code
accepted in the flow SHALL, while `mail` is on, until 5 minutes after it was accepted, and only where the
flow's factor kinds would otherwise not meet what its return target needs, count as the second factor
`mail`, adding the kind `mail` and the method `mail` in place of the enrolment step's choices, and the
sign-in SHALL complete without mailing a `second-factor` code. It SHALL count at most once, and SHALL
never stand in for a factor the user holds at the second-factor step, for a factor an enrolment link
names, or for a replacement after a recovery code. After 5 minutes the flow SHALL continue as it would
without it. A sign-in completed this way SHALL record the code's time as the proof.

#### Scenario: Password chosen after a sign-in code
- **WHEN** `second_factors` is `[totp, mail]`, a second factor is required, and carl, who has no password and no second factor, posts his `sign-in` code and chooses a password 2 minutes later
- **THEN** a session of `password mail` with the methods `pwd mail` is created, no enrolment is offered, and carl received one mail in the whole sign-in

#### Scenario: Too late
- **WHEN** the same carl chooses his password 6 minutes after his `sign-in` code
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", as without the earlier code

#### Scenario: Confirm code then second factor
- **WHEN** `second_factors` is `[totp, mail]`, a second factor is required, and bob, whose email is not verified and who has only a password, posts his password and then the `confirm` code
- **THEN** a session of `password mail` is created and no `second-factor` code is mailed

#### Scenario: Mail code switched off
- **WHEN** `second_factors` is `[totp]`, a second factor is required, and carl posts his `sign-in` code and chooses a password
- **THEN** the sign-in offers an authenticator app without a further code, as before

#### Scenario: Held factor still asked
- **WHEN** `second_factors` is `[totp, mail]` and alice, who has a TOTP secret, posts the code after "Forgot your password?"
- **THEN** the second-factor step still asks her authenticator's code

#### Scenario: Nothing needed
- **WHEN** `second_factors` is empty and carl posts his `sign-in` code and chooses a password
- **THEN** a session of `password` is created, without the kind `mail`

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
complete the sign-in with the methods and factor kinds of the flow's earlier steps, and `mail` where a
recent mail code counts; a correct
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

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code, or the password of an
enrolment link naming `password`, and the second-factor step when the user has a second factor. It SHALL
say "Choose a password", show the user's username, state the password rules, and hold the username in a hidden field with
`autocomplete="username"` and two password fields with `autocomplete="new-password"`. A password the
rules accept and repeated alike SHALL be written, add the kind `password` and the method `pwd`, and
the sign-in SHALL continue with the enrolment step where it applies, else complete with the methods
and factor kinds of the factors checked, and `mail` where a recent mail code counts. A mismatch or a password the rules refuse SHALL be answered
with 400 and write nothing.

#### Scenario: Password chosen
- **WHEN** no second factor is on and carl, after his code, posts `carl horse battery` twice
- **THEN** his password is set, a session with the methods `pwd` and the factors `password` is created and the response redirects to the return target

#### Scenario: Mismatch
- **WHEN** carl posts two different passwords
- **THEN** the response is 400 and no password is written

#### Scenario: Username shown
- **WHEN** bea, who signed in for the first time with her email address, reaches "Choose a password"
- **THEN** the page says "Your username is bea.tanaka133."

