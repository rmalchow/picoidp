## MODIFIED Requirements

### Requirement: User credentials over the API
`POST /api/users/{id}/sign-in-mail` ("Send sign-in") SHALL mail the user where to sign in, carrying no
code, link token or other secret, and SHALL open the user's code window, whether or not the user's email
is verified; for an inactive user it SHALL be refused with 409, and within a minute of the last one to the
same user with 429 and `Retry-After`, sending and recording nothing. It SHALL be recorded as
`user.signin.mail` with the caller as actor before the email is queued.

`DELETE /api/users/{id}/password` SHALL delete the user's password, open the user's code window, and be
recorded as `user.password.remove` with the caller as actor; it SHALL be refused with 409 for the
caller's own user and for a user without a password. `DELETE /api/users/{id}/mfa` SHALL remove the
user's TOTP secret, passkeys and recovery codes in one transaction, each removal audited as when the user
removes it. Each of these two SHALL end, in the same transaction, every session of the user, every
remembered sign-in of the user, every application sign-in of the user made with `offline_access` and the
user's mail codes, and SHALL mail the user that the sign-in settings changed.

`DELETE /api/users/{id}/avatar` SHALL remove the user's avatar. A user object SHALL tell whether the user
has a password and until when the code window is open. The administrator SHALL never receive a code or
token.

#### Scenario: Sign-in sent
- **WHEN** carol, holding `credentials` on alice, sends alice a sign-in
- **THEN** the response is 202 without a code or link, alice receives a mail naming `/login`, and a `user.signin.mail` event names carol as actor

#### Scenario: Second factors removed
- **WHEN** an administrator removes the second factors of alice, who has a TOTP secret and two passkeys
- **THEN** alice has none, her recovery codes are gone, and three removal events name the administrator as actor

#### Scenario: Sign-in sent twice
- **WHEN** carol sends alice a sign-in, and sends it again 20 seconds later
- **THEN** the second request is answered with 429, alice receives one mail, and one `user.signin.mail` event is recorded

#### Scenario: Sign-in with write only
- **WHEN** dora, holding `write` but not `credentials` on alice, sends alice a sign-in
- **THEN** the response is 403 and no email is sent

#### Scenario: Sign-in to an unverified address
- **WHEN** carol, holding `credentials` on dave, whose email is not verified and who has no password, sends dave a sign-in
- **THEN** the response is 202, dave receives the mail, and for 7 days posting `dave` alone to `/login` mails him a `sign-in` code

#### Scenario: Retired endpoint
- **WHEN** `POST /api/users/{id}/password-reset` is requested
- **THEN** the response is 404 or 405

#### Scenario: Password deleted
- **WHEN** carol, holding `credentials` on alice, who is signed in and has `offline_access` in `wiki`, deletes alice's password
- **THEN** the response is 204, alice's session ends, `wiki`'s next refresh is refused with `invalid_grant`, alice is mailed that her sign-in settings changed, a `user.password.remove` event names carol as actor, and alice's next sign-in without a passkey is "Check your email"

#### Scenario: Own password
- **WHEN** an administrator deletes her own password
- **THEN** the response is 409 and the password is unchanged

#### Scenario: Password deletion with write only
- **WHEN** dora, holding `write` but not `credentials` on alice, deletes alice's password
- **THEN** the response is 403 and the password is unchanged

#### Scenario: Removal ends sessions
- **WHEN** carol removes the second factors of alice, who is signed in
- **THEN** alice's session ends and alice is mailed that her sign-in settings changed

#### Scenario: Removal ends remembered sign-ins
- **WHEN** carol deletes the password of alice, who is remembered on her laptop
- **THEN** alice's remembered sign-in has ended, and her laptop's next authorization request gets the sign-in page
