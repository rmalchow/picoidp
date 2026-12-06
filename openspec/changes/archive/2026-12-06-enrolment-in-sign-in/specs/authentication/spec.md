## ADDED Requirements

### Requirement: Enrolment step
After the first factor, every factor the user holds and a password the flow asks for, a sign-in SHALL add,
before its session, what the level its return target needs requires and the user lacks: a passkey where
`passkey` is needed and the user has none; an authenticator app or a passkey, the user's choice, where
`second-factor` is needed and the user has neither. It SHALL also add what an enrolment link names, and
after a recovery code SHALL offer a replacement, which the user MAY decline when the level is met. A
password SHALL be added first where an enrolment link names it, or where the user has none and
`passkey_sign_in` is off or the user has no passkey. Nothing SHALL be enrolled before every earlier step
passed. A new authenticator SHALL replace the user's TOTP secret; a passkey SHALL never be removed by the
flow. Adding a factor SHALL create the session, at the level the password and the new factor complete
together, recording the factor as proved; the user's first second factor SHALL issue a set of recovery
codes, shown once after it. A passkey added without user verification SHALL be followed by the advice to
give the key a PIN to sign in with it alone, only while `passkey_sign_in` is on.

#### Scenario: Second factor required
- **WHEN** the bar is `second-factor` and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session at the level `second-factor` and shows ten recovery codes

#### Scenario: Passkey required
- **WHEN** the bar is `passkey` and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the sign-in offers only adding a passkey

#### Scenario: Nothing to add
- **WHEN** the bar is `second-factor` and alice, who has a TOTP secret, signs in with her password and code
- **THEN** a session is created without an enrolment

#### Scenario: Replacement after a recovery code
- **WHEN** the bar is `second-factor` and alice signs in with her password, a recovery code and the confirm code
- **THEN** the sign-in offers a new authenticator app or a passkey and "Not now", and a new authenticator replaces her old TOTP secret

#### Scenario: PIN hint
- **WHEN** `passkey_sign_in` is on and alice adds a security key that answers without user verification
- **THEN** the sign-in says the key was added as a second factor and that it signs in alone only with a PIN

#### Scenario: No PIN hint while passkeys may not sign in alone
- **WHEN** `passkey_sign_in` is off and alice adds the same key
- **THEN** no PIN advice is shown

### Requirement: Confirm code before enrolment
A sign-in SHALL require a correct `confirm` code before its enrolment step when the address is not
verified, when a user who proved only a password is about to add a first second factor, and after a
recovery code, unless the flow already used a mail code.

#### Scenario: Password alone, first factor
- **WHEN** the bar is `second-factor` and alice, who has only a password, posts her password
- **THEN** a `confirm` code is mailed and nothing is offered for enrolment until it is entered

#### Scenario: After a sign-in code
- **WHEN** carl, without a password, passes the `sign-in` code and chooses a password, and the bar is `second-factor`
- **THEN** the enrolment step follows without a further code

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey` or `second-factor` SHALL serve the first sign-in
page and change nothing; with a session it SHALL show the session's user's name with "Cancel" in place of
the name field. Its form SHALL start a sign-in that asks the first factor and every held factor as
always, then adds what the link names, then replaces the session as a sign-in does. With a session, the
flow SHALL be completed only by that user: another user's correct password or passkey SHALL be refused
as a wrong one.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` with a new session

#### Scenario: Locked to the signed-in user
- **WHEN** alice's enrolment flow receives bob's correct password
- **THEN** the answer is that of a wrong password

#### Scenario: GET changes nothing
- **WHEN** a signed-in browser opens `/login?enrol=totp`
- **THEN** no flow cookie is set and nothing is written

## MODIFIED Requirements

### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods, the level of the sign-in under
the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor the user
holds (none for a password alone, or a code and a new password) and, for the user's own overview, the client address and user agent. A session
SHALL end when it has been idle longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), when
`IDP_SESSION_MAX_AGE` (default 168h) has passed since authentication, when its user is no longer active,
when its user is deleted, or when it was made without a password and passkeys may no longer sign in on
their own; a session ended this way SHALL NOT become valid again when the user is re-enabled. A session
found ended on use SHALL be deleted; the others SHALL be deleted by a periodic purge.

#### Scenario: Idle timeout
- **WHEN** a session was last used 9 hours ago with the default settings
- **THEN** a request carrying its cookie is treated as signed out

#### Scenario: User disabled
- **WHEN** alice's account is disabled while she has a session
- **THEN** her next request is treated as signed out

#### Scenario: User re-enabled
- **WHEN** alice's account is disabled and re-enabled while she has a session that made no request in between
- **THEN** a request carrying that session's cookie is treated as signed out

#### Scenario: Stolen database
- **WHEN** the `sessions` table is read
- **THEN** no column holds a value that is accepted as a session cookie

#### Scenario: Level recorded
- **WHEN** alice signs in with her password and the current code of her authenticator app
- **THEN** her session records the level `second-factor`

#### Scenario: Proof recorded
- **WHEN** alice signs in with her password and her authenticator's code
- **THEN** her session records when the code was checked; a sign-in with her password alone records none

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check or `sign-in` code of such a user, the pending sign-in flow SHALL continue at `/login/mfa`,
holding the return target and whether only a passkey completes the step. Only a passkey SHALL complete
it when, at that check, the return target needs the level `passkey` and the user has a
passkey; the level a return target needs SHALL be, for an authorization request, that of the `oidc`
sign-in policy; for a path of the admin app on the same host, the bar; and for any other, none.
`/login/mfa` SHALL offer exactly the factors the user has: a TOTP code, every passkey, a recovery code
while any remains; where only a passkey completes the sign-in, it SHALL offer only the passkeys, say
that the application requires one (the administration, for a path of the admin app), refuse any other
factor as wrong, and offer a way out that ends the pending sign-in and leads to `/login` with
`/profile/security` as return target. A correct factor SHALL, after a sign-in code, continue with the
new-password step, and otherwise continue with the confirm code, the enrolment step or the session as
those require, at the level `second-factor` for a TOTP or recovery code and `passkey` for a
passkey. A wrong factor SHALL be answered with 401 and no session. A pending sign-in flow not valid under the pending
sign-in flow rules SHALL create no session; `GET /login/mfa` without a valid pending sign-in SHALL serve the step-up where it applies, and
SHALL otherwise redirect to `/login`.

#### Scenario: TOTP accepted
- **WHEN** alice, whose email is verified, after her password posts the current code of her authenticator app to `/login/mfa`
- **THEN** a session is created, the flow cookie is cleared and the response redirects to the return target

#### Scenario: TOTP accepted, email not verified
- **WHEN** carl, whose email is not verified, after his password posts the current code of his authenticator app to `/login/mfa`
- **THEN** no session is created, a `confirm` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Expired
- **WHEN** alice posts a correct code sixteen minutes after her password
- **THEN** no session is created and she is sent to `/login`

#### Scenario: Password changed meanwhile
- **WHEN** alice's password is changed between her password step and her correct code
- **THEN** no session is created

#### Scenario: Passkey only
- **WHEN** the bar is `passkey`, and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers only her passkey and says that the application requires one

#### Scenario: Code refused where a passkey is required
- **WHEN** alice's pending sign-in can be completed only by a passkey and she posts the current code of her authenticator app to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: No passkey to require
- **WHEN** the bar is `passkey`, and bob, who has only a TOTP secret, posts his password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers his TOTP code, and after it the sign-in offers only adding a passkey

#### Scenario: Security key touched only
- **WHEN** the bar is `second-factor`, and dave, whose only second factor is a security key without a PIN, answers `/login/mfa` by touching it
- **THEN** a session at the level `passkey` is created

#### Scenario: Lost passkey
- **WHEN** alice's pending sign-in can be completed only by a passkey and she follows "Lost your passkey?" on `/login/mfa`
- **THEN** the flow cookie is cleared and the response redirects to `/login?return=/profile/security`

#### Scenario: Profile sign-in unaffected
- **WHEN** the bar is `passkey` and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/profile/`
- **THEN** `/login/mfa` offers her TOTP code and her passkey

#### Scenario: Recovery code
- **WHEN** alice, whose email is verified, after her password posts a recovery code to `/login/mfa`
- **THEN** no session is created, a `confirm` code is mailed and the response redirects to `/login/code`

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code, or the password of an
enrolment link naming `password`, and the second-factor step when the user has a second factor. It SHALL say "Choose a password", state the password rules, and hold
the username in a hidden field with `autocomplete="username"` and two password fields with
`autocomplete="new-password"`. A password the rules accept and repeated alike SHALL be written and
the sign-in SHALL continue with the enrolment step where it applies, else complete with the methods and
level of the factors checked. A mismatch or a password
the rules refuse SHALL be answered with 400 and write nothing.

#### Scenario: Password chosen
- **WHEN** carl, after his code, posts `carl horse battery` twice
- **THEN** his password is set, a session with the methods `pwd` is created and the response redirects to the return target

#### Scenario: Mismatch
- **WHEN** carl posts two different passwords
- **THEN** the response is 400 and no password is written

### Requirement: Recovery codes
Recovery codes SHALL be issued in sets of ten, each of 50 random bits, stored only as an HMAC-SHA256 under
a key derived from the key encryption key, and shown only in the response that issued them, in the sign-in flow on a page of their own after the factor
was added. A set SHALL be
issued when a user without a second factor adds one, and SHALL replace any previous set when issued on
request. A code SHALL be usable once, in place of another factor at the second-factor step; case, spaces
and hyphens SHALL be ignored on entry. Removing a user's last second factor SHALL delete their recovery
codes. A user's TOTP secret, passkeys and recovery codes SHALL be deleted with the user.

#### Scenario: Used once
- **WHEN** alice signs in with a recovery code and later enters the same code again
- **THEN** the second use is refused and she has nine codes left

#### Scenario: Last factor removed
- **WHEN** alice removes her TOTP secret while she has no passkey
- **THEN** her recovery codes are deleted and `/login` no longer asks her for a second factor

### Requirement: Password writes audited
Every write of a password hash (change, a password chosen after a sign-in code or by an enrolment link, rehash, sign-up) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password. An administrator's deletion of a password SHALL be recorded as `user.password.remove`, naming
the administrator as actor.

#### Scenario: Code recorded
- **WHEN** alice chooses a new password after "Forgot your password?" and its code
- **THEN** a `user.password.set` event targets alice with detail `{"via":"code"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`

### Requirement: Password set ends other sign-ins
A password change, a password chosen in the sign-in flow, a factor added or replaced in the sign-in flow, and an administrator's deletion of a password or removal of second factors SHALL end the user's other sessions, every
application sign-in of the user made with `offline_access`, and the user's mail codes, and SHALL mail the
user that the sign-in settings changed, naming no secret. The session making the change, or the session
the sign-in creates, SHALL stay; an administrator's change keeps no session of the user.

#### Scenario: Forgot ends other sessions
- **WHEN** alice, signed in on her laptop and with `offline_access` in `wiki`, chooses a new password after "Forgot your password?" on her phone
- **THEN** the laptop's session ends, `wiki`'s next refresh is refused with `invalid_grant`, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Administrator deletes the password
- **WHEN** carol deletes the password of alice, who is signed in on her laptop
- **THEN** the laptop's session ends and alice is mailed that her sign-in settings changed

#### Scenario: Factor added ends other sessions
- **WHEN** alice, signed in on her laptop, adds a passkey in a sign-in on her phone
- **THEN** the laptop's session ends, the phone holds a session, and alice is mailed that her sign-in settings changed
