## MODIFIED Requirements

### Requirement: Self-service API
Every endpoint under `/api/me/` SHALL act only on the user of the browser's session for My profile,
identified by the session cookie alone, and SHALL answer 401 without a valid one; the browser's sessions
for other applications SHALL NOT be used. It SHALL accept a valid session
whose stored factor kinds meet My profile's effective requirement, the server's sign-in setting, and
SHALL answer 401 to any other, without ending it. It SHALL change no password. Responses SHALL be JSON with
`Cache-Control: no-store`; errors of the defined endpoints SHALL carry a machine-readable code and, for a refused value, the field
name. A request with a method other than GET, HEAD or OPTIONS SHALL be refused with 403 when the browser
marks it as cross-origin. A request body SHALL be accepted only with the content type the endpoint
declares, and refused with 415 otherwise; a JSON body with an unknown field SHALL be refused. A JSON body
SHALL be at most 64 KiB, read no further, and a larger one SHALL be refused with 413; an image body SHALL
be bounded by its own rules.

#### Scenario: No session
- **WHEN** `GET /api/me` arrives without a session cookie
- **THEN** the response is 401 with a JSON error

#### Scenario: Session of another application
- **WHEN** `GET /api/me` arrives from a browser holding only a valid session for the admin app
- **THEN** the response is 401 with a JSON error

#### Scenario: Cross-site write
- **WHEN** `PATCH /api/me` arrives with a valid session cookie and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and nothing changes

#### Scenario: Form post
- **WHEN** `PATCH /api/me` arrives with `Content-Type: application/x-www-form-urlencoded`
- **THEN** it is refused with 415 and the profile is unchanged

#### Scenario: Oversized JSON body
- **WHEN** `PATCH /api/me` arrives with a JSON body of 100 KiB
- **THEN** it is refused with 413 and the profile is unchanged

#### Scenario: No password change
- **WHEN** alice posts her current and a new password to `POST /api/me/password`
- **THEN** the request is not answered with success and her password is unchanged

#### Scenario: Nothing required
- **WHEN** no second factor is required and bob, who has only a password, signs in at `/login?return=/profile/security`
- **THEN** his session is accepted by `GET /api/me/mfa`

#### Scenario: Short of the setting
- **WHEN** bob holds a session of `password` made while no second factor was required, and `second_factor_required` is then switched on
- **THEN** `GET /api/me/mfa` is answered with 401, his session still exists, and the app sends him to `/login` with the current path as return target

### Requirement: Second factors overview
`GET /api/me/mfa` SHALL return whether the caller has a password, whether the caller has a TOTP secret
and since when, the caller's passkeys with id, name, creation, last use and whether it ever answered with
user verification, the number of the caller's unused recovery codes, the sign-in setting's effective
`second_factor_required`, `second_factor_methods`, `mail_fallback` and `passkey_first_factor`, and, while the session's proof is recent, until when it is. The Security section
SHALL list what the caller holds, one line each with a chip naming what it counts as: the password
(`set` or `not set`), the authenticator app (`second factor`), each passkey (`two factors` when it ever
answered with user verification, `second factor` otherwise, with the advice to give it a PIN to sign in
with it alone while `passkey_first_factor` is on) and the recovery codes (how many are left). "Change password"
SHALL be a link to the sign-in flow's enrolment link `password` returning to `/profile/security`. The
section SHALL offer adding an authenticator app while the caller has none and a passkey, each while its
method is among the server's `second_factor_methods`, removing the TOTP secret and each passkey, and
issuing new recovery codes, each in a form opened in place under what it concerns. A new set of recovery
codes SHALL be shown where the recovery codes are listed. Removing the caller's last
factor of the server's `second_factor_methods`, while the server requires a second factor, SHALL show,
at the confirmation, the line "Your next sign-in to an application asks you to add one."

#### Scenario: Nothing set up
- **WHEN** bob, who has only a password, requests `GET /api/me/mfa`
- **THEN** the response names his password as set, no TOTP secret, no passkeys and zero recovery codes

#### Scenario: Chips
- **WHEN** alice has an authenticator app, a passkey `MacBook` that answered with its fingerprint and a security key `YubiKey 5` only ever touched, and `passkey_first_factor` is on
- **THEN** Security shows `second factor` for the app, `two factors` for `MacBook`, and `second factor` for `YubiKey 5` with "To sign in with this key alone, give it a PIN."

#### Scenario: Links into the flow
- **WHEN** alice presses "Change password" in Security
- **THEN** the browser opens `/login?enrol=password&return=%2Fprofile%2Fsecurity`

#### Scenario: Removing the last factor that counts
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, whose only second factor is her authenticator app, asks to remove it
- **THEN** the confirmation says "Your next sign-in to an application asks you to add one."

#### Scenario: What can be added
- **WHEN** `second_factor_methods` is `[totp, passkey]` and alice, who has an authenticator app, opens Security
- **THEN** adding a passkey is offered and adding an authenticator app is not

#### Scenario: Method switched off
- **WHEN** `second_factor_methods` is `[passkey]` and bob, who has only a password, opens Security
- **THEN** adding a passkey is offered and adding an authenticator app is not

### Requirement: Removal after a recent proof
Removing a TOTP secret or a passkey and issuing recovery codes over the self-service API SHALL be refused
with 403 and the code `proof_required` unless the caller's session proved a factor the user holds (a TOTP
code, a passkey, or a recovery code followed by a `confirm` code), or enrolled one, within the last 5
minutes, or proved one in My profile within them. The app SHALL ask for that proof in place, as the
requirement on the proof in My profile says, before the action. A removal SHALL end every other session of the caller, those of this browser for
other applications and the admin sessions made from them included, the caller's remembered sign-ins
except the one this browser holds, every application sign-in of the
caller made with `offline_access`, and the caller's mail codes, SHALL keep the current session and this
browser's remembered sign-in, and
SHALL mail the caller that the sign-in settings changed;
removing the last second factor SHALL also delete the recovery codes.

#### Scenario: No proof
- **WHEN** alice, signed in with her password alone, deletes her TOTP secret
- **THEN** the request is refused with 403 `proof_required` and the secret remains

#### Scenario: Proof too old
- **WHEN** alice's session proved her authenticator's code six minutes ago and she removes a passkey
- **THEN** the request is refused with 403 `proof_required`

#### Scenario: Removal ends other sessions
- **WHEN** alice, signed in on two devices, removes a passkey on one of them four minutes after proving her authenticator's code there
- **THEN** the passkey is gone, her session on the other device no longer exists, the session she used remains, and she is mailed that her sign-in settings changed

#### Scenario: Removal ends the browser's other applications
- **WHEN** alice, whose browser also holds her session for the admin app, removes her authenticator app in My profile with a recent proof
- **THEN** her session for the admin app and her admin session have ended, and her session for My profile remains

#### Scenario: Removal ends offline sign-ins
- **WHEN** alice, signed in to `wiki` with `offline_access`, removes her TOTP secret with a recent proof
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Confirm it's you
- **WHEN** alice, whose session proved no factor within 5 minutes, asks to remove a passkey in Security
- **THEN** the form under the passkey asks for her proof before the removal, and no sign-in page opens

#### Scenario: Removal forgets the other browsers
- **WHEN** alice, remembered on her laptop and her phone, removes a passkey in My profile on her laptop with a recent proof
- **THEN** her phone's remembered sign-in has ended and her laptop's is still valid

### Requirement: Recovery codes over the API
`POST /api/me/mfa/recovery-codes` SHALL issue a new set of recovery codes for the caller, replacing the
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`. It
SHALL need a recent proof and SHALL end the caller's other sessions as a removal does. The Security
section SHALL list the sessions anew after a removal or a new set.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy them, one per line, and to download
them, and SHALL let them be closed only once the box "I have saved the codes" is ticked.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set with a recent proof
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten

#### Scenario: Closing the new set
- **WHEN** alice's new set is shown in Security
- **THEN** "Done" is disabled until she ticks "I have saved the codes"

## ADDED Requirements

### Requirement: Proof in My profile
`POST /api/me/proof` SHALL record a proof of the caller's session, setting the time the session last
proved a factor to now and changing nothing else, when it carries one of: a correct TOTP code of the
caller's; a passkey answer of one of the caller's passkeys to request options from
`POST /api/me/proof/passkey`, which SHALL be bound to the session and refused with 409
`no_second_factor` for a caller without a passkey; or, only for a caller holding no second factor, the
`confirm` code `POST /api/me/proof/mail` mailed to the caller's address for this session, under the
mail code's rules. A recovery code SHALL NOT be a proof here. A caller holding a second factor SHALL be
refused the mailed code with 409 `has_second_factor`. A wrong proof SHALL be answered with 400
`wrong_code`, throttled, counted and audited as the second-factor step (a mailed code as the code step).
A proof SHALL answer until when it counts. The app SHALL start the proof with the factor the action
does not concern when the caller holds both kinds, otherwise with the factor held, and with a mailed code
for a caller holding none; it SHALL offer switching to the other held factor.

#### Scenario: The other factor first
- **WHEN** alice, holding an authenticator app and a passkey, asks to remove her authenticator app without a recent proof
- **THEN** the form asks for her passkey and offers "Use your authenticator app instead"

#### Scenario: Mailed code for a user holding nothing
- **WHEN** bob, holding no second factor and no recent proof, asks to add an authenticator app
- **THEN** a `confirm` code is mailed to him, and once he enters it his session counts as recently proved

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
A set-up SHALL be refused with 403 `proof_required` without a recent proof, the sign-in's included,
and with 409 `method_off` while its method is not among the server's `second_factor_methods`; an
authenticator app SHALL be refused with 409 `totp_exists` while the caller has one. A state SHALL be
accepted only for the session it was sealed for and within its lifetime, refused with 409 `expired`
otherwise; a wrong code SHALL be answered with 400 `wrong_code`. Adding SHALL end the caller's other
sessions, remembered sign-ins and mail codes as adding a factor in the sign-in does, SHALL mail the
caller that the sign-in settings changed, SHALL count as a proof of the session, and for the caller's
first second factor SHALL issue and return a set of recovery codes.

#### Scenario: First factor
- **WHEN** bob, who just signed in with his password and holds no second factor, sets up an authenticator app and posts a correct code
- **THEN** the secret is stored, the response carries ten recovery codes, his other sessions have ended and he is mailed

#### Scenario: State of another session
- **WHEN** a set-up state made for alice's session is posted with a correct code from another session
- **THEN** the response is 409 `expired` and nothing is stored

#### Scenario: Second authenticator
- **WHEN** alice, who has an authenticator app, posts to `POST /api/me/mfa/totp/setup`
- **THEN** the response is 409 `totp_exists`
