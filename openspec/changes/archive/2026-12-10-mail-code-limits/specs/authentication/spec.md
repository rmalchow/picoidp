## MODIFIED Requirements

### Requirement: Mail code
A mail code SHALL be six random digits, mailed to the user's address and stored only as an HMAC under a
key derived from the key encryption key, bound to the flow that asked for it, its purpose, the user and
the address. It SHALL be valid for 10 minutes, only for that flow and its purpose (`sign-in`, `confirm`
or `second-factor`, never one in place of another), only while the user is active, the address is the
one it was sent to and the user's credential stamp is unchanged. A flow SHALL hold at most one code: a
new one replaces it. A correct code SHALL be used up by a conditional update, so that it is accepted
once, and SHALL mark the address verified. Every entry SHALL be counted before the code is compared,
so that at most five entries are ever compared, parallel ones included; the fifth wrong entry SHALL end
the flow's code. A change of
the user's address, a password write and the ending of the user's sessions SHALL end the user's codes.
Sends SHALL be capped: `sign-in` codes at one a minute and five a day per user and client address,
twenty a day per user and ten an hour per client address; `confirm` and `second-factor` codes each at
one per 30 seconds and thirty a day per user. A capped send SHALL send nothing and leave the response
unchanged. The mail SHALL carry the code in its body only, not in its subject, and no link; the code
SHALL NOT be logged. Each send SHALL record a `signin.code.send` event naming its purpose.

#### Scenario: Used once
- **WHEN** carl's correct code is posted twice in parallel
- **THEN** one post is accepted and the other is refused as a wrong code

#### Scenario: Purposes kept apart
- **WHEN** a `sign-in` code is posted to a flow waiting for a `confirm` or `second-factor` code
- **THEN** it is refused as a wrong code

#### Scenario: Fifth wrong entry
- **WHEN** carl posts five wrong codes and then the correct one after the throttle's delay
- **THEN** the correct one is refused as a wrong code

#### Scenario: Resend within a minute
- **WHEN** carl asks for a new code 20 seconds after the first was sent
- **THEN** the page is the same as when a mail is sent, no email is sent and the first code stays valid

#### Scenario: Stored form
- **WHEN** the table holding mail codes is read
- **THEN** no column holds a code in plain text

#### Scenario: Parallel wrong entries
- **WHEN** fifteen wrong codes for carl's flow are posted at once from fifteen addresses
- **THEN** at most five are compared and carl's code is ended
