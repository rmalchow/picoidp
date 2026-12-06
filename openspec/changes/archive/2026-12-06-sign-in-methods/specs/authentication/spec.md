## MODIFIED Requirements

### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods, the factor kinds of the sign-in
under the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor
the user holds (none for a password alone, or a code and a new password) and, for the user's own
overview, the client address and user agent. A session SHALL end when it has been idle longer than
`IDP_SESSION_IDLE_TIMEOUT` (default 8h), when `IDP_SESSION_MAX_AGE` (default 168h) has passed since
authentication, when its user is no longer active, when its user is deleted, or when it was made
without a password and passkeys may no longer sign in on their own; a session ended this way SHALL NOT
become valid again when the user is re-enabled. A session found ended on use SHALL be deleted; the
others SHALL be deleted by a periodic purge.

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

#### Scenario: Factor kinds recorded
- **WHEN** alice signs in with her password and the current code of her authenticator app
- **THEN** her session records the factors `password totp`

#### Scenario: Proof recorded
- **WHEN** alice signs in with her password and her authenticator's code
- **THEN** her session records when the code was checked; a sign-in with her password alone records none

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check or `sign-in` code of such a user, the pending sign-in flow SHALL continue at `/login/mfa`,
holding the return target. `/login/mfa` SHALL offer the user's factors of the second-factor methods
switched on, a TOTP code and every passkey; where the user holds none of those, every factor they hold;
and a recovery code while any remains. Where it offers passkeys but not the TOTP secret the user holds,
it SHALL say that the server accepts only a passkey there. A factor it does not offer SHALL be refused
as wrong. A correct factor SHALL, after a sign-in code, continue with the new-password step, and
otherwise continue with the confirm code, the enrolment step or the session as those require, adding
the kind `totp`, `recovery` or `passkey`. A wrong factor SHALL be answered with 401 and no session. A
pending sign-in flow not valid under the pending sign-in flow rules SHALL create no session;
`GET /login/mfa` without a valid pending sign-in SHALL serve the step-up where it applies, and SHALL
otherwise redirect to `/login`.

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
- **WHEN** `second_factors` is `[passkey]`, and alice, who has a passkey and a TOTP secret, posts her password
- **THEN** `/login/mfa` offers her passkey and her recovery codes, not her TOTP code, and says that the server accepts only a passkey there

#### Scenario: Code refused where it is off
- **WHEN** `second_factors` is `[passkey]` and alice, who has a passkey and a TOTP secret, posts the current code of her authenticator app to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Only a factor of a method switched off
- **WHEN** `second_factors` is `[passkey]`, and bob, who has only a TOTP secret, posts his password
- **THEN** `/login/mfa` offers his TOTP code, and after it the sign-in offers only adding a passkey

#### Scenario: Security key touched only
- **WHEN** `second_factors` is `[totp, passkey]`, and dave, whose only second factor is a security key without a PIN, answers `/login/mfa` by touching it
- **THEN** a session of `password passkey` is created

#### Scenario: Recovery code
- **WHEN** alice, whose email is verified, after her password posts a recovery code to `/login/mfa`
- **THEN** no session is created, a `confirm` code is mailed and the response redirects to `/login/code`

### Requirement: Passkey sign-in
`/login` and `/login/password` SHALL offer signing in with a passkey without a username or password while
`passkey_sign_in` is on, and only then. The idp SHALL accept the passkey's answer only for a challenge it
issued within the last five minutes, for its own relying party ID and origin, from a passkey registered to
an active user, when the answer carries user verification, and when `passkey_sign_in` is on when the
answer arrives, decided before any use of the passkey is recorded. Acceptance SHALL complete the sign-in
as sign-in does, with the factor kind `passkey_alone`, without the password and without the
second-factor step, with the return target the sign-in page was opened with. Every failure SHALL
produce the same response and create no session. That response, and the page's message when the
browser reports that no passkey answered, SHALL say that a passkey signs in on its own only with its
PIN or biometric, and that a security key without a PIN needs one set in the browser's or system's
security key settings or the password instead, naming no vendor's tool; the page SHALL say the same
under the passkey sign-in.

#### Scenario: Passwordless
- **WHEN** `passkey_sign_in` is on, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa` and whose factors are `passkey_alone`

#### Scenario: Passwordless without user verification
- **WHEN** `passkey_sign_in` is on and alice's security key signs the challenge of `/login` without user verification
- **THEN** the response is 401, no session is created, the passkey's last use is not recorded, and the page says that a passkey signs in on its own only with its PIN or biometric and that a security key without a PIN needs one set

#### Scenario: Browser refuses a security key without a PIN
- **WHEN** `passkey_sign_in` is on and the browser reports on `/login` that no passkey answered, as for a security key without a PIN asked for user verification
- **THEN** the page says that no passkey was used, followed by the same text

#### Scenario: Switched off after the challenge
- **WHEN** a passwordless challenge was issued while `passkey_sign_in` was on, it is then switched off, and alice's synced passkey answers with user verification
- **THEN** no session is created and the passkey's last use is not recorded

#### Scenario: Passwordless, email not verified
- **WHEN** `passkey_sign_in` is on and carl, whose email is not verified, signs in with his passkey
- **THEN** no session is created, a `confirm` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Not offered
- **WHEN** `passkey_sign_in` is off and `/login` is served
- **THEN** it offers no passkey sign-in

#### Scenario: Posted while not offered
- **WHEN** `passkey_sign_in` is off and a passkey answer is posted to `/login/passkey`
- **THEN** the response is the same as for an unknown passkey and no session is created

#### Scenario: Return target kept
- **WHEN** `passkey_sign_in` is on and alice signs in with a passkey on `/login?return=/profile/security`
- **THEN** the response redirects to `/profile/security`

#### Scenario: Disabled user's passkey
- **WHEN** a disabled user's passkey signs a valid challenge
- **THEN** no session is created and the response is the same as for an unknown passkey

### Requirement: Authentication methods
A session SHALL record the methods its user signed in with: `pwd` for a password alone; `pwd otp mfa` for
a password and a TOTP or recovery code; `pwd hwk mfa` for a password and a passkey; `pwd mail` for a
password and a mailed second-factor code; a password chosen after a sign-in code counting as a
password; `hwk mfa` for a passkey alone, which signs in only with user verification; after a step-up,
the methods of the session stepped up and of the factor added, with `mfa`, in the order `pwd`, `otp`,
`hwk`, `mail`, `mfa`. The methods SHALL be shown and put into tokens, and SHALL decide nothing but
which sessions and grants were made without a password. A completed sign-in's audit event SHALL name
the methods, the factor kinds and, for a passkey answer, its kind: `key-uv`, `key`, `synced-uv` or
`synced`, a security key being a passkey whose stored backup-eligible flag is off and a synced passkey
one whose flag is on.

#### Scenario: Password only
- **WHEN** a user without a second factor signs in with the password while no second factor is on
- **THEN** the session's methods are `pwd` and its factors `password`

#### Scenario: Password chosen after a code
- **WHEN** carl, who has no second factor, chooses a password after a sign-in code while no second factor is on
- **THEN** the session's methods are `pwd` and its factors `password`

#### Scenario: Recovery code
- **WHEN** alice completes the second-factor step with a recovery code
- **THEN** the session's methods are `pwd otp mfa` and its factors `password recovery`

#### Scenario: Code by mail
- **WHEN** `second_factors` is `[mail]` and carl, who has no TOTP secret and no passkey, enters the mailed second-factor code after his password
- **THEN** the session's methods are `pwd mail` and its factors `password mail`

#### Scenario: Security key as second factor
- **WHEN** alice completes the second-factor step with her security key touched without user verification
- **THEN** the session's methods are `pwd hwk mfa`, its factors `password passkey`, and the `signin.success` event records the passkey kind `key`

#### Scenario: Passkey added by a step-up
- **WHEN** alice's session's methods are `pwd otp mfa` and she completes a step-up with her synced passkey with user verification
- **THEN** the new session's methods are `pwd otp hwk mfa`, its factors `password totp passkey`, and the `signin.success` event records the passkey kind `synced-uv`

### Requirement: Step-up
`GET /login/mfa` with a valid session, a `return` target and no valid pending sign-in SHALL serve the
step-up for that target, taken under the return target rules. What the target needs SHALL be, for an
authorization request, what the `oidc` sign-in policy requires with `mfa` from its `acr_values`; for a
path of the admin app, the setting; and for any other, nothing. Where the target needs nothing or the
session's stored factor kinds meet it, the response SHALL redirect to the target. Otherwise the page
SHALL offer exactly the user's factors that would count: a TOTP code and a recovery code while any
remains, while `totp` is on, and the passkeys, while `passkey` is on; where the user has none, the
response SHALL redirect to the target. It SHALL say what the application requires, a passkey where it
offers only passkeys, naming the administration for the admin app's target on either host, and SHALL
offer signing in again through `/login`. `POST /login/mfa` SHALL decide what is needed again in the
same way. A correct factor SHALL complete the step-up by a new session of the same user with the old
session's authentication time, its methods those of the old session together with the factor's, and
its factor kinds the old session's with the factor's kind added, replacing the old session as a
sign-in does, and SHALL redirect to the target. The step-up SHALL require the old session to hold
`password`. A passkey answer SHALL be accepted only for a challenge the step-up issued to that
session. A wrong factor SHALL be answered with 401 and change nothing. The step-up SHALL be
throttled, counted and audited as the second-factor step; a completed step-up SHALL be counted and
audited as a completed sign-in, its event marked as a step-up.

#### Scenario: Second factor added
- **WHEN** a second factor is required, alice's session's factors are `password`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session is replaced by one with the methods `pwd otp mfa`, the factors `password totp` and the same authentication time, and the response redirects to the authorization request

#### Scenario: Only factors that count
- **WHEN** `second_factors` is `[passkey]`, and alice, holding a session of `password totp` and having a TOTP secret and a security key, opens the step-up for crm
- **THEN** the page offers only her security key, and a posted TOTP code is answered with 401

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to the step-up
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Nothing to step up
- **WHEN** alice's session meets the setting and she opens `/login/mfa?return=/oauth2/authorize?client_id=crm…`
- **THEN** the response redirects to the authorization request

#### Scenario: Administration on the admin host
- **WHEN** `IDP_ADMIN_URL` is set, a second factor is required, and alice, holding a session of `password` and having a TOTP secret, opens the step-up for the built-in admin client's authorization request
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Sign-ins kept
- **WHEN** alice holds a code-flow sign-in of wiki made in her session and completes a step-up for crm
- **THEN** wiki's next refresh succeeds

#### Scenario: Passkey challenge of another session
- **WHEN** alice posts to the step-up in one browser a passkey answer to a challenge the step-up issued to her session in another browser
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Step-up audited
- **WHEN** alice completes a step-up with her passkey
- **THEN** one `signin.success` event targets alice, records the methods and factor kinds of the new session and the passkey kind, and marks it as a step-up

### Requirement: Mail code
A mail code SHALL be six random digits, mailed to the user's address and stored only as an HMAC under a
key derived from the key encryption key, bound to the flow that asked for it, its purpose, the user and
the address. It SHALL be valid for 10 minutes, only for that flow and its purpose (`sign-in`, `confirm`
or `second-factor`, never one in place of another), only while the user is active, the address is the
one it was sent to and the user's credential stamp is unchanged. A flow SHALL hold at most one code: a
new one replaces it. A correct code SHALL be used up by a conditional update, so that it is accepted
once, and SHALL mark the address verified. The fifth wrong entry SHALL end the flow's code. A change of
the user's address, a password write and the ending of the user's sessions SHALL end the user's codes.
Sends SHALL be capped: `sign-in` codes at one a minute and five a day per user and client address,
twenty a day per user and ten an hour per client address; `confirm` and `second-factor` codes each at
one a minute and ten a day per user. A capped send SHALL send nothing and leave the response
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

### Requirement: Code step
`/login/code` SHALL say "Check your email" and that the code is valid for 10 minutes, without naming the
address, and SHALL take the code, offer sending a new code and offer a way back to `/login`. It SHALL
work without scripts. An empty code SHALL be answered with 401 and not counted. A wrong code SHALL be
answered with 401 and no session. A correct `sign-in` code SHALL continue with the second-factor step for
a user with a second factor and otherwise with the new-password step; a correct `confirm` code SHALL
complete the sign-in with the methods and factor kinds of the flow's earlier steps; a correct
`second-factor` code SHALL add the kind `mail` and the method `mail` and complete the sign-in. A
`second-factor` code SHALL be refused, and the flow ended, while `mail` is off, and a flow of a passkey
alone SHALL end at its `confirm` code while passkeys cannot sign in on their own. Sending a new code
SHALL answer with the same page and notice whether or not a mail went out.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Code by mail switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code, or the password of an
enrolment link naming `password`, and the second-factor step when the user has a second factor. It SHALL
say "Choose a password", state the password rules, and hold the username in a hidden field with
`autocomplete="username"` and two password fields with `autocomplete="new-password"`. A password the
rules accept and repeated alike SHALL be written, add the kind `password` and the method `pwd`, and
the sign-in SHALL continue with the enrolment step where it applies, else complete with the methods
and factor kinds of the factors checked. A mismatch or a password the rules refuse SHALL be answered
with 400 and write nothing.

#### Scenario: Password chosen
- **WHEN** no second factor is on and carl, after his code, posts `carl horse battery` twice
- **THEN** his password is set, a session with the methods `pwd` and the factors `password` is created and the response redirects to the return target

#### Scenario: Mismatch
- **WHEN** carl posts two different passwords
- **THEN** the response is 400 and no password is written

### Requirement: Enrolment step
After the first factor, every factor the user holds and a password the flow asks for, a sign-in SHALL
add, before its session, a second factor where the flow's factor kinds do not meet what its return
target needs: a choice among the second-factor methods switched on of an authenticator app and a
passkey, and, while `mail` is on and the user holds no TOTP secret and no passkey, "Email me a code
instead", which mails a `second-factor` code and completes the sign-in with it. It SHALL also add what
an enrolment link names while that method is on, `second-factor` offering the same choices, and after
a recovery code SHALL offer a replacement among the methods switched on, which the user MAY decline
when the setting is met. A password SHALL be added first where an enrolment link names it, or where
the user has none and `passkey_sign_in` is off or the user has no passkey. Nothing SHALL be enrolled
before every earlier step passed. The choices SHALL be posted, never followed by a link. A new
authenticator SHALL replace the user's TOTP secret; a passkey SHALL never be removed by the flow.
Adding a factor SHALL create the session with the factor's kind added, recording the factor as
proved; the user's first second factor SHALL issue a set of recovery codes, shown once after it. A
passkey added without user verification SHALL be followed by the advice to give the key a PIN to sign
in with it alone, only while `passkey_sign_in` is on.

#### Scenario: Second factor required
- **WHEN** `second_factors` is `[totp, passkey]` and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session of `password totp` and shows ten recovery codes

#### Scenario: Only a passkey on
- **WHEN** `second_factors` is `[passkey]` and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the sign-in says that the server requires a passkey and offers only adding one

#### Scenario: Code by mail offered
- **WHEN** `second_factors` is `[totp, mail]` and carl, who has only a password and a verified address, posts his password
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", mails nothing yet, and choosing the mail code mails a `second-factor` code and redirects to `/login/code`

#### Scenario: Code by mail not offered to a holder
- **WHEN** `second_factors` is `[passkey, mail]` and bob, who has only a TOTP secret, signs in with his password and code
- **THEN** the sign-in offers only adding a passkey

#### Scenario: Nothing to add
- **WHEN** a second factor is required and alice, who has a TOTP secret, signs in with her password and code while `totp` is on
- **THEN** a session is created without an enrolment

#### Scenario: Replacement after a recovery code
- **WHEN** `second_factors` is `[totp, passkey]` and alice signs in with her password, a recovery code and the confirm code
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
recovery code, unless the flow already used a mail code. Where "Email me a code instead" is among the
choices, the `confirm` code a first second factor after a password alone requires SHALL be sent only
once the user chooses an authenticator app or a passkey.

#### Scenario: Password alone, first factor
- **WHEN** `second_factors` is `[totp, passkey]` and alice, who has only a password, posts her password
- **THEN** a `confirm` code is mailed and nothing is offered for enrolment until it is entered

#### Scenario: Deferred while a mail code is offered
- **WHEN** `second_factors` is `[totp, mail]`, carl, who has only a password and a verified address, posts his password and chooses "Add an authenticator app"
- **THEN** a `confirm` code is mailed then, and the authenticator app is offered after it

#### Scenario: After a sign-in code
- **WHEN** carl, without a password, passes the `sign-in` code and chooses a password, and a second factor is required
- **THEN** the enrolment step follows without a further code

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing; with a session it SHALL show the session's user's name with "Cancel" in place of
the name field. Its form SHALL start a sign-in that asks the first factor and every held factor as
always, then adds what the link names where its method is on, then replaces the session as a sign-in
does. `proof` ("Confirm it's you") SHALL add nothing beyond what the sign-in itself requires: the new
session records the held factor proved; after a recovery code, the time of the `confirm` code that
followed it. With a session, the flow SHALL be completed only by that user: another user's correct
password or passkey SHALL be refused as a wrong one.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` with a new session

#### Scenario: Locked to the signed-in user
- **WHEN** alice's enrolment flow receives bob's correct password
- **THEN** the answer is that of a wrong password

#### Scenario: GET changes nothing
- **WHEN** a signed-in browser opens `/login?enrol=totp`
- **THEN** no flow cookie is set and nothing is written

#### Scenario: Method switched off
- **WHEN** `second_factors` is `[passkey]` and alice, signed in, follows `/login?enrol=totp` and posts her password and her passkey
- **THEN** no authenticator app is enrolled

#### Scenario: Confirm it's you
- **WHEN** alice, signed in with her password alone, follows `/login?enrol=proof&return=/profile/security` and posts her password and her authenticator's code
- **THEN** nothing is enrolled, and the response redirects to `/profile/security` with a new session recording the code as proved
