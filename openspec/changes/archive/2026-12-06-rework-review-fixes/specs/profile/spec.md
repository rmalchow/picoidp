## MODIFIED Requirements

### Requirement: Recovery codes over the API
`POST /api/me/mfa/recovery-codes` SHALL issue a new set of recovery codes for the caller, replacing the
previous set, and return it; without a second factor it SHALL be refused with 409 `no_second_factor`. It
SHALL need a recent proof and SHALL end the caller's other sessions as a removal does. The Security
section SHALL list the sessions anew after a removal or a new set.
Recovery codes SHALL appear only in the response that issued them; `GET /api/me/mfa` SHALL return only their
number. The app SHALL show issued codes once, with a way to copy and to download them.

#### Scenario: New set
- **WHEN** alice, who has used three of her codes, issues a new set with a recent proof
- **THEN** the response carries ten codes, none of her old codes works any more, and `GET /api/me/mfa` reports ten

### Requirement: Removal after a recent proof
Removing a TOTP secret or a passkey and issuing recovery codes over the self-service API SHALL be refused
with 403 and the code `proof_required` unless the caller's session proved a factor the user holds (a TOTP
code, a passkey, or a recovery code followed by a `confirm` code), or enrolled one, within the last 5
minutes. The app SHALL then offer "Confirm it's you", a link to `/login?enrol=proof` returning to
`/profile/security`. A removal SHALL end every other session of the caller, every application sign-in of
the caller made with `offline_access`, including those made in the current session, and the caller's mail
codes, SHALL keep the current session and the admin sessions made from it, and SHALL mail the caller
that the sign-in settings changed;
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

#### Scenario: Removal ends offline sign-ins
- **WHEN** alice, signed in to `wiki` with `offline_access` from her current session, removes her TOTP secret with a recent proof
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

#### Scenario: Confirm it's you
- **WHEN** alice's removal is refused with `proof_required`
- **THEN** Security offers "Confirm it's you" linking to `/login?enrol=proof&return=%2Fprofile%2Fsecurity`
