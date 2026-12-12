## MODIFIED Requirements

### Requirement: TOTP
A user SHALL have at most one TOTP secret: 160 random bits, used with HMAC-SHA1, six digits and 30-second
steps (RFC 6238), stored only encrypted under the key encryption key and bound to its user. A secret SHALL
take effect only once a correct code for it has been entered. A secret being set up SHALL be carried
only in a set-up state sealed for 5 minutes and bound to its sign-in flow. A wrong code SHALL show the
same secret again without extending those 5 minutes; a posted state no longer valid SHALL be answered
with a new secret, saying that the QR code is new. The page SHALL name what an authenticator app is
and show the key as text in groups of four characters. A code SHALL be accepted for the current
step and the one before and after, and only for a step later than the last one accepted for the user, so that no code is accepted twice, also not by concurrent requests. The secret's last use SHALL be the start
of the last accepted step once that step is later than the one after the step in which the secret was
added, and none before.

#### Scenario: Replay
- **WHEN** a code that was accepted at `/login/mfa` is entered again in the same 30 seconds
- **THEN** it is refused

#### Scenario: Clock drift
- **WHEN** alice enters the code of the previous 30-second step
- **THEN** it is accepted

#### Scenario: Last use
- **WHEN** bob added his authenticator app at 10:00:05 and signs in at 10:01:10 with its current code
- **THEN** the app's last use is 10:01:00

#### Scenario: Enrolment is not a use
- **WHEN** bob has just added his authenticator app and has entered no other code
- **THEN** the app has no last use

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

## ADDED Requirements

### Requirement: Last sign-in
Every completed sign-in, the resume of a remembered sign-in included, SHALL record its time as the user's
last sign-in, in the transaction that makes or renews the session. A step-up, a request on a session and an
application's token refresh SHALL NOT change it. Recording it SHALL leave the user's update time unchanged.

#### Scenario: Sign-in recorded
- **WHEN** alice signs in to `wiki` at 09:00
- **THEN** her last sign-in is 09:00 and her update time is unchanged

#### Scenario: Step-up not recorded
- **WHEN** alice, signed in at 09:00, adds her passkey for GitLab at 11:00
- **THEN** her last sign-in is still 09:00

#### Scenario: Resume recorded
- **WHEN** alice's remembered sign-in on her laptop resumes at 08:30
- **THEN** her last sign-in is 08:30

#### Scenario: Refresh not recorded
- **WHEN** `wiki` refreshes alice's tokens a day after her last sign-in
- **THEN** her last sign-in is unchanged
