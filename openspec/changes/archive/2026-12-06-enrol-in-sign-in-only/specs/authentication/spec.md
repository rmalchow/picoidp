## MODIFIED Requirements

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the pages
offering a passkey and the recovery codes page SHALL allow scripts from the idp itself, and no inline
script. Without scripts, every
sign-in method except passkeys SHALL work, and the recovery codes page SHALL work except its copy
button, which SHALL then not be shown.

#### Scenario: Code page
- **WHEN** `/login/code` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy allows no script

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Recovery codes page
- **WHEN** the recovery codes are shown after a first second factor
- **THEN** the page's Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`, and its copy button is hidden until the script shows it

#### Scenario: Themed sign-in page
- **WHEN** `/login` is served with a theme that sets an accent, a logo and a background
- **THEN** its Content-Security-Policy is the same as without a theme, `style-src 'self'` and `img-src 'self'` and no `'unsafe-inline'`

### Requirement: TOTP
A user SHALL have at most one TOTP secret: 160 random bits, used with HMAC-SHA1, six digits and 30-second
steps (RFC 6238), stored only encrypted under the key encryption key and bound to its user. A secret SHALL
take effect only once a correct code for it has been entered. A secret being set up SHALL be carried
only in a set-up state sealed for 5 minutes and bound to its sign-in flow. A wrong code SHALL show the
same secret again without extending those 5 minutes; a posted state no longer valid SHALL be answered
with a new secret, saying that the QR code is new. The page SHALL name what an authenticator app is
and show the key as text in groups of four characters. A code SHALL be accepted for the current
step and the one before and after, and only for a step later than the last one accepted for the user, so
that no code is accepted twice, also not by concurrent requests.

#### Scenario: Replay
- **WHEN** a code that was accepted at `/login/mfa` is entered again in the same 30 seconds
- **THEN** it is refused

#### Scenario: Clock drift
- **WHEN** alice enters the code of the previous 30-second step
- **THEN** it is accepted

#### Scenario: Stored form
- **WHEN** the `totp_secrets` table is read
- **THEN** no column holds the seed in plain text

#### Scenario: Wrong code keeps the QR code
- **WHEN** bob, adding an authenticator app, posts a wrong code and then the current code of the secret first shown
- **THEN** the first answer is 401 showing the same key and set-up state and storing no secret, and the second adds that secret

#### Scenario: Expired set-up
- **WHEN** bob posts a code 6 minutes after the authenticator page was shown
- **THEN** the answer shows a new key and says the set-up expired and the QR code is new

#### Scenario: State dead after success
- **WHEN** bob's set-up state and flow cookie are posted again after his authenticator was added
- **THEN** nothing is stored and the browser is sent to `/login`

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
complete the sign-in with the methods and factor kinds of the flow's earlier steps; a correct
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

### Requirement: Recovery codes
Recovery codes SHALL be issued in sets of ten, each of 50 random bits, stored only as an HMAC-SHA256 under
a key derived from the key encryption key, and shown only in the response that issued them, in the sign-in flow on a page of their own after the factor
was added. That page SHALL offer copying all ten codes, one per line, with a button where the browser
allows it, and SHALL let the user go on only once the box "Yes, I stored these safely" is ticked, also
without scripts. A set SHALL be
issued when a user without a second factor adds one, and SHALL replace any previous set when issued on
request. A code SHALL be usable once, in place of another factor at the second-factor step; case, spaces
and hyphens SHALL be ignored on entry. Removing a user's last second factor SHALL delete their recovery
codes. A user's TOTP secret, passkeys and recovery codes SHALL be deleted with the user.

#### Scenario: Used once
- **WHEN** alice signs in with a recovery code and later enters the same code again
- **THEN** the second use is refused and she has nine codes left

#### Scenario: Last factor removed
- **WHEN** alice removes her TOTP secret while she has no passkey
- **THEN** her recovery codes are deleted and `/login` no longer asks her for a second factor

#### Scenario: Stored before going on
- **WHEN** bob's recovery codes are shown after his first authenticator app
- **THEN** the page offers "Copy" and a box "Yes, I stored these safely", and its way on is disabled until the box is ticked

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code, or the password of an
enrolment link naming `password`, and the second-factor step when the user has a second factor. It SHALL
say "Choose a password", show the user's username, state the password rules, and hold the username in a hidden field with
`autocomplete="username"` and two password fields with `autocomplete="new-password"`. A password the
rules accept and repeated alike SHALL be written, add the kind `password` and the method `pwd`, and
the sign-in SHALL continue with the enrolment step where it applies, else complete with the methods
and factor kinds of the factors checked. A mismatch or a password the rules refuse SHALL be answered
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

### Requirement: Enrolment step
After the first factor, every factor the user holds and a password the flow asks for, a sign-in SHALL
add, before its session, a second factor where the flow's factor kinds do not meet what its return
target needs: a choice among the second-factor methods switched on of an authenticator app and a
passkey, and, while `mail` is on and the user holds no TOTP secret and no passkey of a method switched
on, "Email me a code instead", which mails a `second-factor` code and completes the sign-in with it. It SHALL also add what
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

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing; with a session it SHALL show the session's user's name with "Cancel" in place of
the name field. In place of the sign-in page's heading, message and sign-up link it SHALL say what the
link is for ("Change your password", "Confirm it's you", …) and, unless it only proves, that the user
confirms it is them first. Its form SHALL start a sign-in that asks the first factor and every held factor as
always, then adds what the link names where its method is on, then replaces the session as a sign-in
does. `proof` ("Confirm it's you") SHALL add nothing beyond what the sign-in itself requires: the new
session records the held factor proved; after a recovery code, the time of the `confirm` code that
followed it. With a session, the flow SHALL be completed only by that user: another user's correct
password or passkey SHALL be refused as a wrong one.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` with a new session

#### Scenario: Locked to the signed-in user
- **WHEN** alice's enrolment flow receives bob's correct password
- **THEN** the answer is that of a wrong password

#### Scenario: GET changes nothing
- **WHEN** a signed-in browser opens `/login?enrol=totp`
- **THEN** no flow cookie is set and nothing is written

#### Scenario: Method switched off
- **WHEN** `second_factors` is `[passkey]` and alice, signed in, follows `/login?enrol=totp` and posts her password and her passkey
- **THEN** no authenticator app is enrolled

#### Scenario: Confirm it's you
- **WHEN** alice, signed in with her password alone, follows `/login?enrol=proof&return=/profile/security` and posts her password and her authenticator's code
- **THEN** nothing is enrolled, and the response redirects to `/profile/security` with a new session recording the code as proved

#### Scenario: Says what it is for
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` while sign-up is open and a theme sets a heading and a message
- **THEN** the page says "Change your password" and "First confirm it's you.", without the theme's heading and message and without "No account? Create one"
