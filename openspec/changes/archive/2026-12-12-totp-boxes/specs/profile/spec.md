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
A proof SHALL answer until when it counts. The app SHALL start the proof with the factor the action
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
- **THEN** a `confirm` code is mailed to him, and once he enters it his session counts as recently proved

#### Scenario: No mailed code with a factor
- **WHEN** alice, holding an authenticator app, posts to `POST /api/me/proof/mail`
- **THEN** the response is 409 `has_second_factor` and no mail is sent

#### Scenario: Recovery code refused
- **WHEN** alice posts one of her recovery codes to `POST /api/me/proof`
- **THEN** the response is 400 `wrong_code` and the code is not used up
