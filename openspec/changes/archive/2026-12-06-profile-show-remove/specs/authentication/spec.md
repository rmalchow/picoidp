## MODIFIED Requirements

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, mail code entries per name as entered together
with the client address, passkey answers per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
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

### Requirement: Passkeys
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as
discoverable credentials, with no attestation checked. Registration SHALL accept every answer, with or
without user verification. The user verification requested of the authenticator SHALL be `required` for
the passkey sign-in, `discouraged` at the second-factor step and the step-up, and `preferred` at
registration. The idp SHALL store per passkey a name of 1 to 64 characters, the credential id, the public
key, the signature counter, the backup flags and whether it ever answered with user verification (at
registration or any later use; shown only, never judged), and SHALL NOT store any private key. A user SHALL have
at most 20 passkeys. A credential id SHALL be registered at most once. An answer whose backup-eligible
flag differs from the stored one, or whose signature counter does not exceed a non-zero stored counter,
SHALL be refused, and a passkey's last use SHALL be recorded.

#### Scenario: Security key without a PIN
- **WHEN** alice registers a security key that answers without user verification
- **THEN** the passkey is registered, the second-factor step requests `discouraged` and accepts it, and the passkey sign-in refuses it

#### Scenario: User verification requested
- **WHEN** `passkey_sign_in` is on and `/login` is served
- **THEN** its passkey sign-in requests user verification as `required`

#### Scenario: Kind changed
- **WHEN** a passkey stored as a security key answers with the backup-eligible flag set
- **THEN** the answer is refused

#### Scenario: Cloned authenticator
- **WHEN** a passkey whose stored counter is 41 answers with counter 41
- **THEN** the answer is refused

#### Scenario: Twenty-first passkey
- **WHEN** alice, who has 20 passkeys, starts registering another
- **THEN** it is refused

#### Scenario: User verification remembered
- **WHEN** alice registers a security key that answers without user verification, and later signs in with it and its PIN alone while `passkey_sign_in` is on
- **THEN** the passkey is recorded as having answered with user verification

### Requirement: Password set ends other sign-ins
A password chosen in the sign-in flow, a factor added or replaced in the sign-in flow, a factor removed in My profile, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, every
application sign-in of the user made with `offline_access`, and the user's mail codes, and SHALL mail the
user that the sign-in settings changed, naming no secret. The session making the change, or the session
the sign-in creates, SHALL stay; an administrator's change keeps no session of the user. A removal that
removes nothing SHALL end nothing and mail nothing.

#### Scenario: Forgot ends other sessions
- **WHEN** alice, signed in on her laptop and with `offline_access` in `wiki`, chooses a new password after "Forgot your password?" on her phone
- **THEN** the laptop's session ends, `wiki`'s next refresh is refused with `invalid_grant`, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Administrator deletes the password
- **WHEN** carol deletes the password of alice, who is signed in on her laptop
- **THEN** the laptop's session ends and alice is mailed that her sign-in settings changed

#### Scenario: Factor added ends other sessions
- **WHEN** alice, signed in on her laptop, adds a passkey in a sign-in on her phone
- **THEN** the laptop's session ends, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Removal in My profile
- **WHEN** alice, signed in on her laptop, removes her authenticator app in My profile on her phone with a recent proof
- **THEN** the laptop's session ends, the phone's session stays, and alice is mailed that her sign-in settings changed

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing; with a session it SHALL show the session's user's name with "Cancel" in place of
the name field. Its form SHALL start a sign-in that asks the first factor and every held factor as
always, then adds what the link names, then replaces the session as a sign-in does. `proof` ("Confirm
it's you") SHALL add nothing beyond what the sign-in itself requires: the new session records the held
factor proved; after a recovery code, the time of the `confirm` code that followed it. With a session, the
flow SHALL be completed only by that user: another user's correct password or passkey SHALL be refused
as a wrong one.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` with a new session

#### Scenario: Locked to the signed-in user
- **WHEN** alice's enrolment flow receives bob's correct password
- **THEN** the answer is that of a wrong password

#### Scenario: GET changes nothing
- **WHEN** a signed-in browser opens `/login?enrol=totp`
- **THEN** no flow cookie is set and nothing is written

#### Scenario: Confirm it's you
- **WHEN** alice, signed in with her password alone, follows `/login?enrol=proof&return=/profile/security` and posts her password and her authenticator's code
- **THEN** nothing is enrolled, and the response redirects to `/profile/security` with a new session recording the code as proved
