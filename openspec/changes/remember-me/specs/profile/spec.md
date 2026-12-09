## ADDED Requirements

### Requirement: Remembered sign-ins in My profile
`GET /api/me/remembered` SHALL list the caller's remembered sign-ins, each with id, when it was made,
last resumed and ends, client address and user agent, marking the one the requesting browser holds.
`DELETE /api/me/remembered/{id}` SHALL end that remembered sign-in when it is the caller's and SHALL
leave another user's unchanged; ending the one the requesting browser holds SHALL also end the caller's
sessions in this browser and clear the cookies as forgetting on the sign-in page does, and SHALL be
audited as forgotten in My profile. The Security section SHALL list the remembered sign-ins under
"Sign-ins", before the sessions, each named "Remembered" with its browser and operating system in words
and when it ends, the requesting browser's marked "This browser" and offering "Forget this browser",
every other offering "Forget".

#### Scenario: Listed
- **WHEN** alice is remembered on her laptop's Firefox and on her phone's Safari, and opens Security on the laptop
- **THEN** "Sign-ins" begins with two entries named "Remembered", `Firefox 161 on Linux` marked "This browser" with "Forget this browser", and `Safari 19 on iOS` with "Forget"

#### Scenario: Forget another browser
- **WHEN** alice chooses "Forget" on her phone's entry
- **THEN** her phone's remembered sign-in has ended, and her laptop's remembered sign-in and her sessions on the laptop are valid

#### Scenario: Forget this browser
- **WHEN** alice chooses "Forget this browser" on her laptop
- **THEN** her laptop's remembered sign-in and her sessions in that browser, My profile's included, have ended, both cookies are cleared, and the app goes to the sign-in page, which shows no remembered account

#### Scenario: Foreign remembered sign-in
- **WHEN** alice deletes `/api/me/remembered/{id}` with the id of bob's remembered sign-in
- **THEN** bob's remembered sign-in is unchanged

## MODIFIED Requirements

### Requirement: Removal after a recent proof
Removing a TOTP secret or a passkey and issuing recovery codes over the self-service API SHALL be refused
with 403 and the code `proof_required` unless the caller's session proved a factor the user holds (a TOTP
code, a passkey, or a recovery code followed by a `confirm` code), or enrolled one, within the last 5
minutes. The app SHALL then offer "Confirm it's you", a link to `/login?enrol=proof` returning to
`/profile/security`. A removal SHALL end every other session of the caller, those of this browser for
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
- **WHEN** alice's removal is refused with `proof_required`
- **THEN** Security offers "Confirm it's you" linking to `/login?enrol=proof&return=%2Fprofile%2Fsecurity`

#### Scenario: Removal forgets the other browsers
- **WHEN** alice, remembered on her laptop and her phone, removes a passkey in My profile on her laptop with a recent proof
- **THEN** her phone's remembered sign-in has ended and her laptop's is still valid
