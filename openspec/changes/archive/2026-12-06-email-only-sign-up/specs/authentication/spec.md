## MODIFIED Requirements

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, mail code entries per name as entered together
with the client address, passkey answers per client address, and sign-up requests per
email address as entered and per client address, the client-address count of sign-up being
kept apart from those of sign-in; "Forgot your password?" requests SHALL be counted per client address. Posts of a name alone to the first sign-in
page SHALL be counted per client address on a count of their own, apart from every other count: at most
30 SHALL be admitted in a minute, counted from the first, and a further one SHALL be refused with 429 until
that minute has passed; this count SHALL never be taken back by a success and SHALL NOT delay a password,
code or passkey check. An empty
account name or sign-up email address, or one over its maximum under the form request limits, SHALL be
counted per client address only. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
together. After five counted failures of a key, the next attempt on it SHALL be refused without checking
the password, code or passkey, and without sending any email, with status 429, until a delay has passed
since the last counted attempt: one second after the fifth, doubling with each further one, up to one
minute for an account name, a mail code's name or a sign-up's email address, and
fifteen minutes for a user's second-factor count and an address. A success SHALL clear the count of
the key it succeeded on and SHALL NOT add to the address's; a correct password of a user awaiting approval SHALL count as a
success; a correct password SHALL NOT clear the user's second-factor count; every admitted sign-up
request SHALL count as a failure. A user's second-factor count SHALL be forgotten only on a success on it or
24 hours after its last counted attempt; any other count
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

#### Scenario: Mail code guesses
- **WHEN** a sixth code for `bob` arrives at `/login/code` from one client address within one second of the fifth wrong one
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
