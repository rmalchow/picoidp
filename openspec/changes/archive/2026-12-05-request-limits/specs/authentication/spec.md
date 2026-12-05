## ADDED Requirements

### Requirement: Form request limits
Every form post to the server-rendered pages, on the base host and on the admin host, SHALL be read
with a body limit of 64 KiB enforced before the form is parsed; a larger body, or one that is not
form-encoded, SHALL be read as a form without fields. Every field of these forms, and every link token
a page takes from its query, SHALL have a maximum length no shorter than its longest legitimate value:
a value bounded by the directory's rules or the password rules SHALL have that bound, a sign-in name
that of an email address, and a value the idp sealed or signed itself the body limit alone. A value
over its maximum SHALL be answered as that form answers invalid input in that field, before the value
is looked up, folded into a comparison key or hashed; it SHALL NOT become a throttle key and SHALL NOT
be shown back on any page.

#### Scenario: Oversized sign-in body
- **WHEN** a body of 1 MiB is posted to `/login`
- **THEN** at most 64 KiB of it is read and the response is the same as for an unknown username

#### Scenario: Form not form-encoded
- **WHEN** alice's username and correct password are posted to `/login` as `multipart/form-data`
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Over-long code
- **WHEN** a recovery code of 1 000 characters is posted to `/login/mfa` with a valid pending sign-in
- **THEN** it is refused as a wrong code, counted on the user's second-factor count, and none of the user's recovery codes is looked up

#### Scenario: Over-long reset token
- **WHEN** `/password/reset` is posted with a token of 1 000 characters and two different new passwords
- **THEN** the page says the link is invalid or has expired, does not contain the token, and no reset is looked up

#### Scenario: Over-long forgot-password name
- **WHEN** a name of 300 characters is posted to `/password/forgot`
- **THEN** the page is the same as for any other name and no user is looked up

#### Scenario: Largest passkey answer
- **WHEN** alice, who has 20 passkeys each with a credential id of 1023 bytes, answers the second-factor step with one of them
- **THEN** the answer is accepted

## MODIFIED Requirements

### Requirement: Sign-in
`GET /login` SHALL show a form taking a username or email and a password, and the passkey sign-in.
`POST /login` SHALL succeed only for an active user whose password matches. Every failure (unknown name,
wrong password, inactive user, no password set) SHALL produce the same response and SHALL take comparable
time, except that a user awaiting approval who is enabled and not expired and whose password matches
SHALL be answered with 403 and a page saying that the account awaits approval, and SHALL get no session. A name
or password over its maximum under the form request limits SHALL be such a failure, decided without
looking the name up. A
successful sign-in of a user without a second factor SHALL complete the sign-in. A successful password
check of a user with a second factor SHALL create no session and SHALL continue with the second-factor
step. Completing a sign-in SHALL, for a user whose email is verified, create a new session, end the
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

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, email verification codes per user and per client
address, passkey answers per client address, the
current-password checks of a password change per user and per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
kept apart from those of sign-in; password-reset requests SHALL be counted per client address. An empty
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
