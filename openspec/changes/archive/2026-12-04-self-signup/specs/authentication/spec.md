## MODIFIED Requirements

### Requirement: Sign-in
`GET /login` SHALL show a form taking a username or email and a password, and the passkey sign-in.
`POST /login` SHALL succeed only for an active user whose password matches. Every failure (unknown name,
wrong password, inactive user, no password set) SHALL produce the same response and SHALL take comparable
time, except that a user awaiting approval who is enabled and not expired and whose password matches
SHALL be answered with 403 and a page saying that the account awaits approval, and SHALL get no session. A
successful sign-in of a user without a second factor SHALL create a new session, end the session the
request carried if any, and redirect to the return target. A successful password check of a user with a
second factor SHALL create no session and SHALL continue with the second-factor step.

#### Scenario: Sign-in by email
- **WHEN** alice, who has no second factor, posts `Alice@Example.org` and her password to `/login`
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

#### Scenario: Awaiting approval
- **WHEN** nina, who awaits approval, posts her correct password to `/login`
- **THEN** the response is 403 with a page saying that her account awaits approval, and no session is created

#### Scenario: Awaiting approval, wrong password
- **WHEN** nina, who awaits approval, posts a wrong password to `/login`
- **THEN** the response is the same as for an unknown username

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, passkey answers per client address, the
current-password checks of a password change per user and per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
kept apart from those of sign-in; password-reset requests SHALL be counted per client address. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
together. After five counted failures of a key, the next attempt on it SHALL be refused without checking
the password, code or passkey, and without sending any email, with status 429, until a delay has passed
since the last counted attempt: one second after the fifth, doubling with each further one, up to one
minute for an account name, a password change or a sign-up's email address, and fifteen minutes for a
user's second-factor count and for an address. A success SHALL clear the count of the key it succeeded on
and SHALL NOT add to the address's; a correct password of a user awaiting approval SHALL count as a
success; a correct password SHALL NOT clear the user's second-factor count; every admitted sign-up
request SHALL count as a failure. A user's second-factor count SHALL be forgotten
only on a success or 24 hours after its last counted attempt; any other count SHALL be forgotten fifteen
minutes after its delay has run out. Accounts SHALL NOT be locked.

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

#### Scenario: Sign-up mails to one address
- **WHEN** a sixth sign-up for `nina@example.org` arrives within one second of the fifth
- **THEN** it is refused with 429 and no email is sent

#### Scenario: Sign-ups do not slow sign-ins
- **WHEN** ten sign-ups arrive from one client address within a second, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on the session (sign-out) SHALL also carry a token bound to that session, and SHALL be refused with
403 without a matching one. The sign-in, second-factor, passkey sign-in, password-reset and sign-up forms,
the confirmation of a sign-up link included, SHALL be protected by the cross-origin check only, whether or
not the request carries a session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Cross-site second factor
- **WHEN** `POST /login/mfa` arrives with a valid pending sign-in and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no session is created

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

#### Scenario: Cross-site sign-up confirmation
- **WHEN** `POST /signup/verify` arrives with a valid token and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, and no user and no session are created

### Requirement: Password writes audited
Every write of a password hash (change, reset, rehash, sign-up) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password.

#### Scenario: Reset recorded
- **WHEN** alice sets a password through a reset link
- **THEN** a `user.password.set` event targets alice with detail `{"via":"reset"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`
