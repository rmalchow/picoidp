## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show a form taking only a username or email,
and, while passkeys can sign in on their own, the passkey sign-in. `POST /login` with a name and no password SHALL be counted on the first page's own limit of the sign-in
throttle, SHALL look the name up alike for every name, and SHALL start a pending sign-in flow holding
the name. For an active account without a first factor, one with no password and no passkey that may
sign in on its own for the return target, whose address may receive sign-in codes, it SHALL continue with the code step for a
`sign-in` code. Every other name SHALL be answered alike, in content, flow cookie size and timing: a
redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name as
the chip of the sign-in page wording, leading back to the first page, a hidden field holding the name with
`autocomplete="username"`, a password field, the passkey sign-in on the same condition, and "Forgot your password?". Without a
valid pending sign-in flow at that step, `/login/password` SHALL redirect to `/login` with the return target. `POST
/login/password` SHALL check the password for the cookie's name, and `POST /login` with a name and a
password together SHALL check that password for that name. A password check SHALL succeed only for an
active user whose password matches. Every failure (unknown name, wrong password, inactive user, no
password set) SHALL produce the same response, the page the password was posted from with the same
message, and SHALL take comparable time, except that a user awaiting approval who is enabled and not
expired and whose password matches SHALL be answered with 403 and a page saying that the account
awaits approval, and SHALL get no session. A name posted with a password to an account without one
SHALL be such a failure and SHALL send nothing. A name or password over its maximum under the form
request limits SHALL be such a failure, decided without looking the name up; a name over its maximum
posted alone SHALL be held as an empty name. A successful password check of a user without a second
factor SHALL complete the sign-in. A successful password check of a user with a second factor SHALL
create no session and SHALL continue with the second-factor step. Every completed sign-in SHALL clear
the flow cookie. Completing a sign-in SHALL, for a user whose email is verified, make the browser's
session for the return target's application under the session rules, keep the browser's sessions of
the same user for other applications, end those of other users, and redirect to the return target; for a user whose email is not
verified it SHALL create no session and SHALL continue with the code step for a `confirm` code.

#### Scenario: Sign-in by email
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** alice's browser, holding her sessions for My profile and for wiki, signs in again at `/login?return=/profile/`
- **THEN** the response sets a different cookie value, the previous value is accepted for nothing, and her session for wiki is valid under the new value

#### Scenario: Sign-in for one application
- **WHEN** bob, whose browser holds no session, signs in at `/login?return=/profile/`
- **THEN** his browser holds a session for My profile and none for any other application

#### Scenario: Second factor required
- **WHEN** alice, who has a TOTP secret, posts her correct password to `/login`, also while no second factor is required
- **THEN** no session is created and the response redirects to `/login/mfa`

#### Scenario: Email not verified
- **WHEN** bob, who has no second factor and whose email is not verified, posts his correct password to `/login`
- **THEN** no session is created, a `confirm` code is mailed to bob and the response redirects to `/login/code`

#### Scenario: Awaiting approval
- **WHEN** nina, who awaits approval, posts her correct password to `/login`
- **THEN** the response is 403 with a page saying that her account awaits approval, and no session is created

#### Scenario: Awaiting approval, wrong password
- **WHEN** nina, who awaits approval, posts a wrong password to `/login`
- **THEN** the response is the same as for an unknown username

#### Scenario: Over-long name
- **WHEN** a name of 300 characters and any password are posted to `/login`
- **THEN** the response is the same as for an unknown username, in comparable time, the name field of the page is empty, and no user is looked up

#### Scenario: Over-long password
- **WHEN** alice's username and a password of 1025 characters are posted to `/login`
- **THEN** the response is the same as for a wrong password, the attempt counts against `alice` like a wrong password, and no session is created

#### Scenario: Name first
- **WHEN** `alice` alone is posted to `/login` with the return target `/profile/`
- **THEN** a flow cookie is set and the response redirects to `/login/password?return=%2Fprofile%2F`

#### Scenario: Same answer for every name
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`
- **THEN** the three responses have the same status and redirect, and their flow cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and shows it as a chip leading back to `/login`, read by assistive technology as "Not alice?" and "Not nobody?"

#### Scenario: Password on the second page
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts her password to `/login/password` with her flow cookie
- **THEN** a new session cookie is set, the flow cookie is cleared and the response redirects to the return target

#### Scenario: Wrong password on the second page
- **WHEN** a wrong password is posted to `/login/password` for `alice`, and any password for `nobody`
- **THEN** both are answered with the password page and the same message, with status 401

#### Scenario: No name
- **WHEN** `/login/password?return=%2Fprofile%2F` is requested without a flow cookie, or with an expired one
- **THEN** the response redirects to `/login?return=%2Fprofile%2F`

#### Scenario: Account without a password
- **WHEN** `carl`, who has no password, and any password are posted together to `/login`
- **THEN** the response is the same as for a wrong password and no email is sent

#### Scenario: No first factor
- **WHEN** `carl`, an active user an administrator created yesterday without a password, is posted alone to `/login`
- **THEN** a `sign-in` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Passkey alone refused by the application
- **WHEN** `passkey_first_factor` is on, Harbor has `refuse_passkey_alone` on, and `erin`, who has a passkey, no password and a verified address, is posted alone to `/login` with Harbor's authorization request as return target
- **THEN** a `sign-in` code is mailed to erin, the response redirects to `/login/code`, and after the code and her passkey she chooses a password

#### Scenario: No first factor, address not usable
- **WHEN** `carl` is posted alone to `/login` ten days after he was created, his address unverified, no sign-in sent since
- **THEN** the response is the one `nobody` gets and no email is sent

### Requirement: Code step
`/login/code` SHALL say "Check your email", without naming the address and without saying why the code
is asked or how long it is valid, so that the page is the same whatever asked for the code and whether
or not an account has the name. It SHALL take the code, offer sending a new code and offer a way back
to `/login`: the flow's name as the chip of the sign-in page wording where the flow holds a name, and
"Cancel" otherwise. It SHALL work without scripts. An empty code SHALL be answered with 401 and not
counted. A wrong code SHALL be answered with 401, no session and an error saying that a code is valid
for 10 minutes. A correct `sign-in` code SHALL continue with the second-factor step for
a user with a second factor and otherwise with the new-password step; a correct `confirm` code SHALL
continue with the enrolment step where it applies, else complete the sign-in with the methods and factor
kinds of the flow's earlier steps; a correct
`second-factor` code SHALL add the kind `mail` and the method `mail` and complete the sign-in. A
`second-factor` code SHALL be refused, and the flow ended, while the effective requirement of the flow's
return target does not accept the mail fallback, and a flow of a passkey
alone SHALL end at its `confirm` code while passkeys cannot sign in on their own. Sending a new code
SHALL answer with the same page and notice whether or not a mail went out; beyond 30 requests a minute
from one client address it SHALL start nothing.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Mail fallback switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail_fallback` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

#### Scenario: Same page whatever asked for the code
- **WHEN** "Forgot your password?" is pressed for `alice` and for a name no account has, and carl is mailed a `sign-in` code
- **THEN** the three code pages say "Check your email" with no sentence under it, and differ only in the name on the chip

#### Scenario: Wrong code
- **WHEN** carl posts a wrong code to `/login/code`
- **THEN** the response is 401 and the page says "That code was not accepted. A code is valid for 10 minutes.", the code field marked invalid

#### Scenario: New code notice
- **WHEN** carl asks for a new code, whether or not a mail goes out
- **THEN** the page says "If we can reach your address, a new code is on its way. Use the newest one."

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code, or the password of an
enrolment link naming `password`, and the second-factor step when the user has a second factor. It SHALL
say "Choose a password", show the user's username as the chip of the sign-in page wording, state the
password rules as a hint under the new password field that describes the field, and hold the username in a hidden field with
`autocomplete="username"` and two password fields with `autocomplete="new-password"`. A password the
rules accept and repeated alike SHALL be written, add the kind `password` and the method `pwd`, and
the sign-in SHALL continue with the enrolment step where it applies, else complete with the methods
and factor kinds of the factors checked. A mismatch or a password the rules refuse SHALL be answered
with 400 and write nothing.

#### Scenario: Password chosen
- **WHEN** no second factor is required and carl, after his code, posts `carl horse battery` twice
- **THEN** his password is set, a session with the methods `pwd` and the factors `password` is created and the response redirects to the return target

#### Scenario: Mismatch
- **WHEN** carl posts two different passwords
- **THEN** the response is 400 and no password is written

#### Scenario: Username shown
- **WHEN** bea, who signed in for the first time with her email address, reaches "Choose a password"
- **THEN** the page's chip shows `bea.tanaka133`, and the new password field is described by "At least 8 characters. Not your name or email."

### Requirement: Enrolment step
A sign-in SHALL add, after the first factor, the held factor the second-factor step asked and a
password the flow asks for, and before its session, a second factor where the flow's factor kinds do not meet the
effective requirement of its return target: a choice among the requirement's methods of an
authenticator app and a passkey, the passkey with user verification where the requirement asks it,
and, while the requirement accepts the mail fallback and the user holds no factor that counts for it,
"Email me a code instead", which mails a `second-factor` code and completes the sign-in with it, unless
a recent mail code counts in its place. It SHALL also add what an enrolment link names while that
method is among the server's `second_factor_methods`, `second-factor` offering the same choices as a
requirement that asks a second factor, and after a recovery code SHALL offer a replacement among the
requirement's methods, which the user MAY decline when the requirement is met. A password SHALL be
added first where an enrolment link names it, or where the user has none and the user has no passkey
or the return target's requirement accepts no passkey alone. Nothing SHALL be enrolled before every
earlier step passed. The choices SHALL be posted, never followed by a link. A new authenticator SHALL
replace the user's TOTP secret; a passkey SHALL never be removed by the flow. The step SHALL name what
it adds in its page title and heading alike, in plain words ("Set up two-step sign-in", "Add a
passkey"); declining an optional replacement ("Skip, sign me in") and ending the sign-in ("Stop
signing in") SHALL be labelled apart. Adding a factor SHALL create the session with the factor's kind
added, recording the factor as proved; the user's first second factor SHALL issue a set of recovery
codes, shown once after it. A passkey added without user verification SHALL be followed by the advice
to give the key a PIN to sign in with it alone, only while `passkey_first_factor` is on. A sign-in whose
flow does not meet the requirement and has nothing to offer SHALL create no session and SHALL show a
short page saying that this account cannot sign in to the application, with a way back to `/login`.

#### Scenario: Second factor required
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session of `password totp` and shows ten recovery codes

#### Scenario: Required by the application only
- **WHEN** no second factor is required by the server, GitLab has `require_second_factor` on, and bob, who has only a password and a verified address, signs in for GitLab and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey before any session, and the same sign-in for wiki would have created a session of `password`

#### Scenario: Only a passkey counts
- **WHEN** a second factor is required with `second_factor_methods` `[passkey]`, and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the enrolment page is headed "Add a passkey" and offers only adding one

#### Scenario: Methods narrowed by the application
- **WHEN** `second_factor_methods` is `[totp, passkey]`, Harbor requires a second factor with `second_factor_methods` `[passkey]`, and alice, who has only a password and a verified address, signs in for Harbor and passes the confirm code
- **THEN** the sign-in offers only adding a passkey

#### Scenario: Code by mail offered
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and carl, who has only a password and a verified address, posts his password
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", mails nothing yet, and choosing the mail code mails a `second-factor` code and redirects to `/login/code`

#### Scenario: Code by mail not offered to a holder
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and bob, who has only a password and a TOTP secret, signs in with his password and code
- **THEN** a session is created without an enrolment, and the mail code is offered nowhere in the sign-in

#### Scenario: Code by mail offered to a holder of a factor that does not count
- **WHEN** a second factor is required with `second_factor_methods` `[passkey]`, `mail_fallback` is on, and bob, who has only a TOTP secret, signs in for crm with his password and code
- **THEN** the sign-in offers adding a passkey first and "Email me a code instead", and the mailed code completes a session of `password totp mail`

#### Scenario: Nothing to offer
- **WHEN** `second_factor_methods` is empty, `mail_fallback` is on, GitLab requires a second factor and refuses the mail fallback, and carl, who has only a password and a verified address, signs in for GitLab
- **THEN** no session is created and the page says that carl's account cannot sign in to GitLab

#### Scenario: Mail fallback refused by the application
- **WHEN** `mail_fallback` is on, GitLab requires a second factor and has `refuse_mail_fallback` on, and carl, who has only a password and a verified address, signs in for GitLab
- **THEN** the sign-in offers an authenticator app or a passkey and no "Email me a code instead"

#### Scenario: Nothing to add
- **WHEN** a second factor is required and alice, who has a TOTP secret, signs in with her password and code while `totp` is among the methods
- **THEN** a session is created without an enrolment

#### Scenario: Replacement after a recovery code
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]` and alice signs in with her password, a recovery code and the confirm code
- **THEN** the sign-in offers a new authenticator app or a passkey, "Skip, sign me in" and "Stop signing in", and a new authenticator replaces her old TOTP secret

#### Scenario: Passkey with user verification required
- **WHEN** GitLab requires a second factor and user verification, and alice, who has only a password, adds a passkey in a sign-in for GitLab with her laptop's fingerprint reader
- **THEN** the passkey is registered and the session's factors are `password passkey passkey_uv`

#### Scenario: PIN hint
- **WHEN** `passkey_first_factor` is on and alice adds a security key that answers without user verification
- **THEN** the sign-in says the key was added as a second factor and that it signs in alone only with a PIN

#### Scenario: No PIN hint while passkeys may not sign in alone
- **WHEN** `passkey_first_factor` is off and alice adds the same key
- **THEN** no PIN advice is shown

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing; while the browser holds a session for the return target's application
it SHALL show that session's user's name as the chip of the sign-in page wording, leading where
"Cancel" leads, in place of the name field. In place of the sign-in page's heading, message and
sign-up link its heading SHALL say what the link is for ("Change your password", "Confirm it's you",
…), with no sentence under it. Its form SHALL start a sign-in that asks the first factor and one held factor as
always, then adds what the link names where its method is among the server's `second_factor_methods`,
then makes the session for the return target's application as a sign-in does. `proof` ("Confirm it's
you") SHALL add nothing beyond what the sign-in itself requires: the session records the held factor
proved; after a recovery code, the time of the `confirm` code that
followed it. With a session for the return target's application, the flow SHALL be completed only by
that session's user: another user's correct password or passkey SHALL be refused as a wrong one. A
session for another application SHALL neither lock the flow nor be changed by it.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` under a new browser token

#### Scenario: Locked to the signed-in user
- **WHEN** alice's enrolment flow receives bob's correct password
- **THEN** the answer is that of a wrong password

#### Scenario: GET changes nothing
- **WHEN** a signed-in browser opens `/login?enrol=totp`
- **THEN** no flow cookie is set and nothing is written

#### Scenario: Method switched off
- **WHEN** `second_factor_methods` is `[passkey]` and alice, signed in, follows `/login?enrol=totp` and posts her password and her passkey
- **THEN** no authenticator app is enrolled

#### Scenario: Confirm it's you
- **WHEN** alice, signed in with her password alone, follows `/login?enrol=proof&return=/profile/security` and posts her password and her authenticator's code
- **THEN** nothing is enrolled, and the response redirects to `/profile/security`, her session for My profile recording the code as proved

#### Scenario: Says what it is for
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` while sign-up is open and a theme sets a heading and a message
- **THEN** the page is headed "Change your password" with no sentence under it, shows alice's chip read as "Cancel, alice", and has neither the theme's heading and message nor "Create account"

#### Scenario: Session of another application
- **WHEN** alice's browser holds only her session for wiki and opens `/login?enrol=password&return=/profile/security`
- **THEN** the page shows the name field, not alice's chip

### Requirement: Form errors
A page's error SHALL be shown below its heading, above its form. When the error is about
one input, that input SHALL be marked invalid to assistive technology, described by the error, and drawn
with the error colour.

#### Scenario: Wrong password
- **WHEN** alice posts a wrong password on `/login/password`
- **THEN** "Wrong username or password." stands below the heading, and the password field carries `aria-invalid="true"` and points to the error

#### Scenario: Passwords differ
- **WHEN** a new password and its repetition differ on `/login/password-new`
- **THEN** the error stands below the heading and the repetition field is marked invalid

#### Scenario: Error not about a field
- **WHEN** a passkey is refused on the second-factor page
- **THEN** the error stands below the heading and no field is marked invalid

## ADDED Requirements

### Requirement: Sign-in page wording
The server-rendered sign-in, sign-up and notice pages SHALL say what is asked or shown by what they
show: one heading, the controls of one question, and no explanatory sentence under the heading, except
one short sentence for what the page cannot show (that only a passkey is accepted where a held factor
is left out, what an application requires of a signed-in user). A page that continues a flow for a
known name SHALL show that name at the top of the card as a chip, a link holding the name's initial and
the name, leading where the page's way back leads, which it replaces, and named to assistive technology
by "Not" and the name, or "Cancel" and the name where the way back leaves for the return target (an
enrolment link of a signed-in user); a chip without a name SHALL read "Back". Every icon SHALL be
hidden from assistive technology beside visible words, or carry an accessible name of its own. Further
detail SHALL be given only in the page's error or notice, or in an accessible name where assistive
technology needs words the eye does not. The primary action SHALL be the full-width button under the
input.

#### Scenario: Name as a chip
- **WHEN** the password page is served for `alice` with the return target `/profile/`
- **THEN** the card begins with a link to `/login?return=%2Fprofile%2F` showing `A` and `alice`, read as "Not alice?", and the page has no other link back to `/login`

#### Scenario: Locked name
- **WHEN** alice, signed in, opens `/login?enrol=totp&return=/profile/security`
- **THEN** the chip shows `alice`, leads to `/profile/security` and is read as "Cancel, alice"

#### Scenario: Locked name on later pages
- **WHEN** alice, signed in and holding a TOTP secret, follows `/login?enrol=password&return=/profile/security` and reaches `/login/mfa` after her password, or bob, signed in with his password alone and holding no second factor, follows `/login?enrol=totp&return=/profile/security` and reaches `/login/code` for the confirm code
- **THEN** that page's chip leads to `/profile/security` and is read as "Cancel, alice" or "Cancel, bob"

#### Scenario: Name not held
- **WHEN** the password page is served for a name over its maximum, held as an empty name
- **THEN** its chip shows "Back" and no initial, and leads to `/login`

#### Scenario: No explanation under the heading
- **WHEN** the authenticator app's set-up page is served
- **THEN** it shows the heading "Add an authenticator app", the QR code, the key behind "Can't scan? Show the key" and the field "Code from your app", and no sentence under the heading

#### Scenario: Detail in the error
- **WHEN** a wrong code is posted to `/login/code`
- **THEN** the error, not the page before it, says that a code is valid for 10 minutes

#### Scenario: Decorative icons
- **WHEN** the code page is served
- **THEN** its envelope icon is hidden from assistive technology, and the code field's accessible name is "Code, 6 digits"

#### Scenario: Refused by an application
- **WHEN** bob, signed in for wiki, is refused by wiki's client gate
- **THEN** the 403 page shows a no-entry sign hidden from assistive technology, bob's avatar or initials with his display name and username, "No access to Team wiki" and "Sign out", and no further sentence
