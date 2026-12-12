## MODIFIED Requirements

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

The inline "Confirm it's you" SHALL show, beside its title, a decorative mark naming the proof it asks for: a phone for the authenticator app's code, an envelope for a mailed code, a fingerprint for a passkey.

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

#### Scenario: Proof mark in the inline form
- **WHEN** alice, holding an authenticator app, and carol, holding no second factor, start a removal or an addition without a recent proof
- **THEN** alice's "Confirm it's you" has a phone beside it and carol's an envelope
