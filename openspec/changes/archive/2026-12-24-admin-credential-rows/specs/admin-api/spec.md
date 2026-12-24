## MODIFIED Requirements

### Requirement: Browsing
`GET /api/objects/{id}` SHALL return the object's attributes and the folders above it, from the root down.
A user SHALL be returned with whether the user is active, when it was approved or that it awaits approval,
whether its email is verified, its last sign-in, whether it has a second factor, whether it has a TOTP secret
and its last use, how many passkeys it has and the latest use among them; a caller holding `credentials` on the
user SHALL also be given when the TOTP secret was enrolled and each passkey's identifier, name and enrolment time;
no factor's secret, public key or credential identifier SHALL be returned to anyone; and a client with its
settings, and never its principals, its secret or its secret hash. A folder's contents SHALL be listed
through the search, a client's principals through their listing.

#### Scenario: Factor details for credentials
- **WHEN** carol holds `credentials` on alice, who has a TOTP secret and two passkeys, and dave holds only `read` on alice
- **THEN** carol's read of alice carries the TOTP enrolment time and each passkey's identifier, name and enrolment time, and dave's read carries only the counts and last uses

#### Scenario: Client returned
- **WHEN** the confidential client `wiki` is requested
- **THEN** the response carries its settings and no secret

#### Scenario: Located from the root
- **WHEN** bob, whose principals hold entries only on `staff/engineering`, requests alice in `staff/engineering`
- **THEN** her folders above are the root folder, `staff` and `engineering`

#### Scenario: User awaiting approval
- **WHEN** an administrator requests nina, who awaits approval
- **THEN** the response gives her as not active and with no approval time

#### Scenario: Factors of a user
- **WHEN** carol, holding `read` on walter, who has a TOTP secret and two passkeys, requests walter
- **THEN** the response gives him with a second factor, a TOTP secret and two passkeys, and no passkey's name, id or key

#### Scenario: Last uses of a user
- **WHEN** an administrator requests walter, who last signed in on 2026-12-11, last used his TOTP on 2026-12-10 and his passkeys on 2026-12-09 and 2026-12-11
- **THEN** the response gives his last sign-in as 2026-12-11, his TOTP's last use as 2026-12-10 and his passkeys' latest use as 2026-12-11

#### Scenario: Never signed in
- **WHEN** an administrator requests nina, who has never signed in
- **THEN** the response gives no last sign-in

#### Scenario: Unverified email
- **WHEN** an administrator requests dave, whom an administrator created and who has not yet verified his email
- **THEN** the response gives his email as not verified

#### Scenario: No children endpoint
- **WHEN** `GET /api/folders/{staff}/children` is requested by an administrator
- **THEN** the response is 404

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

`DELETE /api/users/{id}/totp` SHALL remove the user's TOTP secret, and `DELETE /api/users/{id}/passkeys/{passkey}`
SHALL remove that one passkey of the user. Each SHALL be refused with 404 when there is nothing to remove, SHALL be
recorded as the removal of the factor it names, and SHALL do what `DELETE /api/users/{id}/mfa` does for the user's
sessions, sign-ins and mail codes, and mail the user that the sign-in settings changed.

`DELETE /api/users/{id}/avatar` SHALL remove the user's avatar. A user object SHALL tell whether the user
has a password and until when the code window is open. The administrator SHALL never receive a code or
token.

#### Scenario: One factor removed
- **WHEN** carol, holding `credentials` on alice, removes one of alice's two passkeys
- **THEN** the response is 204, alice's other passkey and her TOTP secret remain, alice is mailed, and a `user.mfa.passkey.remove` event names the removed passkey and carol as actor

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
