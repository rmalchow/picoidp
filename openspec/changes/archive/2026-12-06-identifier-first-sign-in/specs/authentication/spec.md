## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show a form taking only a username or email,
and the passkey sign-in. `POST /login` with a name and no password SHALL do the same work for every name,
without looking the name up, SHALL be counted on the first page's own limit of the sign-in throttle, and
SHALL answer every name alike: a sealed, host-only, Secure, HttpOnly cookie of one size whatever the
name, holding the name for 15 minutes, and a redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name with a
link back to the first page ("Not you?"), a hidden field holding the name with
`autocomplete="username"`, a password field, the passkey sign-in and "Forgot your password?". Without a
valid name cookie, `/login/password` SHALL redirect to `/login` with the return target. `POST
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
create no session and SHALL continue with the second-factor step. Every success SHALL clear the name
cookie. Completing a sign-in SHALL, for a user whose email is verified, create a new session, end the
session the request carried if any, and redirect to the return target; for a user whose email is not
verified it SHALL create no session and SHALL continue with the email verification step.

#### Scenario: Sign-in by email
- **WHEN** alice, who has no second factor and a verified email, posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** a request carrying a valid session cookie signs in again
- **THEN** the old session no longer exists and the response sets a different cookie value

#### Scenario: Second factor required
- **WHEN** alice, who has a TOTP secret, posts her correct password to `/login`
- **THEN** no session is created and the response redirects to `/login/mfa`

#### Scenario: Email not verified
- **WHEN** bob, who has no second factor and whose email is not verified, posts his correct password to `/login`
- **THEN** no session is created and the response redirects to `/login/email`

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
- **THEN** a name cookie is set, the response redirects to `/login/password?return=%2Fprofile%2F`, and no user is looked up

#### Scenario: Same answer for every name
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`
- **THEN** the three responses have the same status and redirect, and their name cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and offers "Not you?"

#### Scenario: Password on the second page
- **WHEN** alice, who has no second factor and a verified email, posts her password to `/login/password` with her name cookie
- **THEN** a new session cookie is set, the name cookie is cleared and the response redirects to the return target

#### Scenario: Wrong password on the second page
- **WHEN** a wrong password is posted to `/login/password` for `alice`, and any password for `nobody`
- **THEN** both are answered with the password page and the same message, with status 401

#### Scenario: No name
- **WHEN** `/login/password?return=%2Fprofile%2F` is requested without a name cookie, or with an expired one
- **THEN** the response redirects to `/login?return=%2Fprofile%2F`

#### Scenario: Account without a password
- **WHEN** `carl`, who has no password, and any password are posted together to `/login`
- **THEN** the response is the same as for a wrong password and no email is sent

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, email verification codes per user and per client
address, passkey answers per client address, the
current-password checks of a password change per user and per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
kept apart from those of sign-in; password-reset requests SHALL be counted per client address. Posts of a name alone to the first sign-in
page SHALL be counted per client address on a count of their own, apart from every other count: at most
30 SHALL be admitted in a minute, counted from the first, and a further one SHALL be refused with 429 until
that minute has passed; this count SHALL never be taken back by a success and SHALL NOT delay a password,
code or passkey check. An empty
account name or sign-up email address, or one over its maximum under the form request limits, SHALL be
counted per client address only. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
together. After five counted failures of a key, the next attempt on it SHALL be refused without checking
the password, code or passkey, and without sending any email, with status 429, until a delay has passed
since the last counted attempt: one second after the fifth, doubling with each further one, up to one
minute for an account name, a password change or a sign-up's email address, and fifteen minutes for a
user's second-factor count, a user's email-code count and an address. A success SHALL clear the count of
the key it succeeded on and SHALL NOT add to the address's; a correct password of a user awaiting approval SHALL count as a
success; a correct password SHALL NOT clear the user's second-factor count; every admitted sign-up
request SHALL count as a failure. A user's second-factor count and email-code count SHALL be kept apart
and each forgotten only on a success on it or 24 hours after its last counted attempt; any other count
SHALL be forgotten fifteen minutes after its delay has run out. Accounts SHALL NOT be locked.

#### Scenario: Sixth attempt too soon
- **WHEN** a sixth sign-in for `alice` arrives within one second of the fifth failure
- **THEN** it is refused with 429 without the password being checked

#### Scenario: Parallel attempts
- **WHEN** ten sign-ins for `alice` arrive at once after five failures and the delay has passed
- **THEN** one password is checked and the others are refused with 429

#### Scenario: After the delay
- **WHEN** the correct password for `alice` arrives after the delay has passed
- **THEN** the sign-in succeeds

#### Scenario: Second-factor guesses
- **WHEN** a sixth TOTP code for alice arrives at `/login/mfa` within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Second-factor count kept
- **WHEN** an hour after ten wrong TOTP codes for alice another wrong code arrives, and then another at once
- **THEN** the second is refused with 429

#### Scenario: Email-code guesses
- **WHEN** a sixth email verification code for bob arrives at `/login/email` within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Second factor does not clear the email-code count
- **WHEN** bob, after five wrong email verification codes, signs in again with his password and TOTP code and posts another code within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Sign-up mails to one address
- **WHEN** a sixth sign-up for `nina@example.org` arrives within one second of the fifth
- **THEN** it is refused with 429 and no email is sent

#### Scenario: Sign-ups do not slow sign-ins
- **WHEN** ten sign-ups arrive from one client address within a second, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

#### Scenario: Over-long names are not keys
- **WHEN** fifty sign-ins with fifty different names of 300 characters arrive from one client address
- **THEN** those admitted are counted on that address only, and no account name count holds any of the names

#### Scenario: First page limit
- **WHEN** a 31st name is posted alone to `/login` from one client address within a minute of the first
- **THEN** it is refused with 429 and a `Retry-After` header, and alice's correct password posted from that address to `/login/password` still signs her in

### Requirement: Sign-in events audited
The binary SHALL record an audit event for every completed sign-in (`signin.success`), every failed
password, passkey, second-factor or email verification code check of an attempt the throttle admitted
(`signin.failure`), every self-service password-reset request the throttle admitted
(`user.password.reset.request`), and a refusal by the throttle (`signin.throttled`) when one of the keys
refusing it has not been refused since its last admitted attempt. Input refused before the throttle is
asked SHALL record nothing. An event SHALL target the user when the entered name, the pending sign-in,
the passkey or the session resolves to one, and SHALL have no target otherwise; a refusal of the first
sign-in page, whose name is never looked up, SHALL have no target and SHALL name the step `password`. Its actor SHALL be the user for a completed sign-in and for a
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
