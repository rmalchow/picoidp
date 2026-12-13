## MODIFIED Requirements

### Requirement: Proof in My profile
`POST /api/me/proof` SHALL record a proof of the caller's session, setting the time the session last
proved a factor to now and changing nothing else, when it carries one of: a correct TOTP code of the
caller's; a passkey answer of one of the caller's passkeys to request options from
`POST /api/me/proof/passkey`, which SHALL be bound to the session and refused with 409
`no_second_factor` for a caller without a passkey; or, only for a caller holding no second factor, the
`confirm` code `POST /api/me/proof/mail` mailed to the caller's address for this session, under the
mail code's rules, entered as on the code step in two fields of four; a TOTP code SHALL be entered,
here and when adding an authenticator app, in six boxes of one digit as on the sign-in pages; code fields SHALL
show the sign-in pages' placeholders. A recovery code SHALL NOT be a proof here. A caller holding a second factor SHALL be
refused the mailed code with 409 `has_second_factor`. A wrong proof SHALL be answered with 400
`wrong_code`, throttled, counted and audited as the second-factor step (a mailed code as the code step).
A proof SHALL answer until when it counts and, for a mailed code, a mail proof: a token sealed for the
session and its user, valid as long as the proof. The app SHALL start the proof with the factor the action
does not concern when the caller holds both kinds, otherwise with the factor held, and with a mailed code
for a caller holding none; it SHALL offer switching to the other held factor.

#### Scenario: The other factor first
- **WHEN** alice, holding an authenticator app and a passkey, asks to remove her authenticator app without a recent proof
- **THEN** the form asks for her passkey and offers "Use your authenticator app instead"

#### Scenario: Authenticator code in six boxes
- **WHEN** alice's form asks for her authenticator code and she types `4`, `8`, `2`
- **THEN** the code is taken in six boxes of one digit, each typed digit moves the focus to the next box, and a whole code autofilled into the first box fills all six

#### Scenario: Mailed code for a user holding nothing
- **WHEN** bob, holding no second factor and no recent proof, asks to add an authenticator app
- **THEN** a `confirm` code is mailed to him, and once he enters it his session counts as recently proved and the answer carries a mail proof

#### Scenario: No mailed code with a factor
- **WHEN** alice, holding an authenticator app, posts to `POST /api/me/proof/mail`
- **THEN** the response is 409 `has_second_factor` and no mail is sent

#### Scenario: Recovery code refused
- **WHEN** alice posts one of her recovery codes to `POST /api/me/proof`
- **THEN** the response is 400 `wrong_code` and the code is not used up

### Requirement: Adding a second factor in My profile
`POST /api/me/mfa/totp/setup` SHALL return a new authenticator key (the key, its `otpauth` URI and a QR
code) with a state sealed for the caller's session, storing nothing; `POST /api/me/mfa/totp` SHALL
store it once a code is correct for it. `POST /api/me/mfa/passkeys/setup` SHALL return registration
options with a state sealed for the session, asking user verification where My profile's requirement
does; `POST /api/me/mfa/passkeys` SHALL verify the answer and store the passkey under the name given.
A set-up SHALL be refused with 403 `proof_required` without a recent proof, the sign-in's included, and,
for a caller holding no second factor, without the mail proof of the caller's session, which it SHALL
take as `{"mail_proof": …}` (a sign-in with the password alone SHALL NOT add a first factor in My
profile); it SHALL be refused with 409 `method_off` while its method is not among the server's `second_factor_methods`; an
authenticator app SHALL be refused with 409 `totp_exists` while the caller has one. A state SHALL be
accepted only for the session it was sealed for and within its lifetime, refused with 409 `expired`
otherwise; a wrong code SHALL be answered with 400 `wrong_code`. Adding SHALL end the caller's other
sessions, remembered sign-ins and mail codes as adding a factor in the sign-in does, SHALL mail the
caller that the sign-in settings changed, SHALL count as a proof of the session, and for the caller's
first second factor SHALL issue and return a set of recovery codes.

#### Scenario: First factor
- **WHEN** bob, who holds no second factor, proves a mailed code, sets up an authenticator app with the answer's mail proof and posts a correct code
- **THEN** the secret is stored, the response carries ten recovery codes, his other sessions have ended and he is mailed

#### Scenario: First factor right after a password sign-in
- **WHEN** bob, who just signed in with his password and holds no second factor, posts to `POST /api/me/mfa/totp/setup` or `POST /api/me/mfa/passkeys/setup` without a mail proof
- **THEN** the response is 403 `proof_required`, nothing is stored, and the app asks for a code mailed to him

#### Scenario: Mail proof of another session
- **WHEN** a mail proof made for bob's session is posted with a set-up from carol's session
- **THEN** the response is 403 `proof_required`

#### Scenario: State of another session
- **WHEN** a set-up state made for alice's session is posted with a correct code from another session
- **THEN** the response is 409 `expired` and nothing is stored

#### Scenario: Second authenticator
- **WHEN** alice, who has an authenticator app, posts to `POST /api/me/mfa/totp/setup`
- **THEN** the response is 409 `totp_exists`
