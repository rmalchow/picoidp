## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show a form taking only a username or email,
and, while passkeys can sign in on their own, the passkey sign-in. `POST /login` with a name and no password SHALL be counted on the first page's own limit of the sign-in
throttle, SHALL look the name up alike for every name, and SHALL start a pending sign-in flow holding
the name. For an active account without a first factor, one with no password and no passkey that may
sign in on its own for the return target, whose address may receive sign-in codes, it SHALL continue with the code step for a
`sign-in` code. Every other name SHALL be answered alike, in content, flow cookie size and timing: a
redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name with a
link back to the first page ("Not you?"), a hidden field holding the name with
`autocomplete="username"`, a password field, the passkey sign-in on the same condition, and "Forgot your password?". Without a
valid pending sign-in flow at that step, `/login/password` SHALL redirect to `/login` with the return target. `POST
/login/password` SHALL check the password for the cookie's name, and `POST /login` with a name and a
password together SHALL check that password for that name. A password check SHALL succeed only for an
active user whose password matches. Every failure (unknown name, wrong password, inactive user, no
password set) SHALL produce the same response, the page the password was posted from with the same
message, and SHALL take comparable time, except that a user awaiting approval who is enabled and not
expired and whose password matches SHALL be answered with 403 and a page saying that the account
awaits approval, and SHALL get no session. A name posted with a password to an account without one
SHALL be such a failure and SHALL send nothing. A name or password over its maximum under the form
request limits SHALL be such a failure, decided without looking the name up; a name over its maximum
posted alone SHALL be held as an empty name. A successful password check of a user without a second
factor SHALL complete the sign-in. A successful password check of a user with a second factor SHALL
create no session and SHALL continue with the second-factor step. Every completed sign-in SHALL clear
the flow cookie. Completing a sign-in SHALL, for a user whose email is verified, create a new session, end the
session the request carried if any, and redirect to the return target; for a user whose email is not
verified it SHALL create no session and SHALL continue with the code step for a `confirm` code.

#### Scenario: Sign-in by email
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** a request carrying a valid session cookie signs in again
- **THEN** the old session no longer exists and the response sets a different cookie value

#### Scenario: Second factor required
- **WHEN** alice, who has a TOTP secret, posts her correct password to `/login`, also while no second factor is required
- **THEN** no session is created and the response redirects to `/login/mfa`

#### Scenario: Email not verified
- **WHEN** bob, who has no second factor and whose email is not verified, posts his correct password to `/login`
- **THEN** no session is created, a `confirm` code is mailed to bob and the response redirects to `/login/code`

#### Scenario: Awaiting approval
- **WHEN** nina, who awaits approval, posts her correct password to `/login`
- **THEN** the response is 403 with a page saying that her account awaits approval, and no session is created

#### Scenario: Awaiting approval, wrong password
- **WHEN** nina, who awaits approval, posts a wrong password to `/login`
- **THEN** the response is the same as for an unknown username

#### Scenario: Over-long name
- **WHEN** a name of 300 characters and any password are posted to `/login`
- **THEN** the response is the same as for an unknown username, in comparable time, the name field of the page is empty, and no user is looked up

#### Scenario: Over-long password
- **WHEN** alice's username and a password of 1025 characters are posted to `/login`
- **THEN** the response is the same as for a wrong password, the attempt counts against `alice` like a wrong password, and no session is created

#### Scenario: Name first
- **WHEN** `alice` alone is posted to `/login` with the return target `/profile/`
- **THEN** a flow cookie is set and the response redirects to `/login/password?return=%2Fprofile%2F`

#### Scenario: Same answer for every name
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`
- **THEN** the three responses have the same status and redirect, and their flow cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and offers "Not you?"

#### Scenario: Password on the second page
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts her password to `/login/password` with her flow cookie
- **THEN** a new session cookie is set, the flow cookie is cleared and the response redirects to the return target

#### Scenario: Wrong password on the second page
- **WHEN** a wrong password is posted to `/login/password` for `alice`, and any password for `nobody`
- **THEN** both are answered with the password page and the same message, with status 401

#### Scenario: No name
- **WHEN** `/login/password?return=%2Fprofile%2F` is requested without a flow cookie, or with an expired one
- **THEN** the response redirects to `/login?return=%2Fprofile%2F`

#### Scenario: Account without a password
- **WHEN** `carl`, who has no password, and any password are posted together to `/login`
- **THEN** the response is the same as for a wrong password and no email is sent

#### Scenario: No first factor
- **WHEN** `carl`, an active user an administrator created yesterday without a password, is posted alone to `/login`
- **THEN** a `sign-in` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Passkey alone refused by the application
- **WHEN** `passkey_first_factor` is on, Harbor has `refuse_passkey_alone` on, and `erin`, who has a passkey, no password and a verified address, is posted alone to `/login` with Harbor's authorization request as return target
- **THEN** a `sign-in` code is mailed to erin, the response redirects to `/login/code`, and after the code and her passkey she chooses a password

#### Scenario: No first factor, address not usable
- **WHEN** `carl` is posted alone to `/login` ten days after he was created, his address unverified, no sign-in sent since
- **THEN** the response is the one `nobody` gets and no email is sent

### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods, the factor kinds of the sign-in
under the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor
the user holds (for a user holding no second factor, the time of the sign-in's last factor; a recovery
code only together with the mail code its flow used, and never in a step-up) and, for
the user's own overview, the client address and user agent. A session SHALL end when it has been idle
longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), when `IDP_SESSION_MAX_AGE` (default 168h) has
passed since authentication, when its user is no longer active, when its user is deleted, or when it
was made without a password and passkeys may no longer sign in on their own; a session ended this way
SHALL NOT become valid again when the user is re-enabled. A session found ended on use SHALL be
deleted; the others SHALL be deleted by a periodic purge.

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
- **THEN** her session records when the code was checked

#### Scenario: Proof without a second factor
- **WHEN** no second factor is required and bob, who holds no second factor, signs in with his password
- **THEN** his session records when the password was checked

#### Scenario: Recovery code alone proves nothing
- **WHEN** alice, whose session proved nothing recently, completes a step-up with a recovery code
- **THEN** the new session records no proof

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check or `sign-in` code of such a user, the pending sign-in flow SHALL continue at `/login/mfa`,
holding the return target, whether or not the return target's effective requirement asks a second
factor. `/login/mfa` SHALL ask one factor, the user's pick among those it offers: the user's factors of
the methods of the return target's effective requirement, a TOTP code and every passkey; where the user
holds none of those, every factor they hold; and a recovery code while any remains. Where it offers
passkeys but not the TOTP secret the user holds, it SHALL say that only a passkey is accepted there. It
SHALL request user verification of a passkey as `preferred`; an answer without it SHALL be accepted as
the held factor without the kind `passkey_uv`, and where the requirement asks user verification the
sign-in SHALL continue with the enrolment step. The recovery-code form SHALL be shown in
place of the other forms, not beside them: when asked for (`?use=recovery`), after a wrong recovery
code, and when it is the only factor offered; the page SHALL link from one view to the other. A factor it does not offer SHALL be refused
as wrong. A correct factor SHALL, after a sign-in code, continue with the new-password step, and
otherwise continue with the confirm code, the enrolment step or the session as those require, adding
the kind `totp`, `recovery` or `passkey`, and `passkey_uv` besides for a passkey answer carrying user
verification. A wrong factor SHALL be answered with 401 and no session. A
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

#### Scenario: Held factor asked where none is required
- **WHEN** no second factor is required, and alice, who has a TOTP secret, posts her password for wiki
- **THEN** the response redirects to `/login/mfa`, which asks her authenticator's code before any session

#### Scenario: User's pick
- **WHEN** alice, who has a TOTP secret and a passkey, reaches `/login/mfa` for wiki
- **THEN** the page offers both, and either one alone completes the step

#### Scenario: Passkey only
- **WHEN** Harbor's `second_factor_methods` is `[passkey]`, and alice, who has a passkey and a TOTP secret, posts her password for Harbor
- **THEN** `/login/mfa` offers her passkey and her recovery codes, not her TOTP code, and says that only a passkey is accepted there

#### Scenario: Code refused where it does not count
- **WHEN** `second_factor_methods` is `[passkey]` and alice, who has a passkey and a TOTP secret, posts the current code of her authenticator app to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Only a factor of a method switched off
- **WHEN** `second_factor_methods` is `[passkey]`, a second factor is required, and bob, who has only a TOTP secret, posts his password
- **THEN** `/login/mfa` offers his TOTP code, and after it the sign-in offers only adding a passkey

#### Scenario: User verification asked
- **WHEN** GitLab requires a second factor and user verification, and alice answers `/login/mfa` for GitLab with her passkey and its PIN
- **THEN** the passkey was asked with user verification `preferred`, and the session's factors are `password passkey passkey_uv`

#### Scenario: Touched where verification is required
- **WHEN** GitLab requires a second factor and user verification, and dave, whose only second factor is a security key without a PIN, answers `/login/mfa` for GitLab by touching it
- **THEN** the answer is accepted without `passkey_uv`, and the sign-in continues with adding a passkey that answers with user verification, or an authenticator app where `totp` counts, and "Email me a code instead" while `mail_fallback` is on: the key does not count for GitLab

#### Scenario: Security key touched only
- **WHEN** `second_factor_methods` is `[totp, passkey]`, and dave, whose only second factor is a security key without a PIN, answers `/login/mfa` by touching it
- **THEN** a session of `password passkey` is created

#### Scenario: Recovery code
- **WHEN** alice, whose email is verified, after her password posts a recovery code to `/login/mfa`
- **THEN** no session is created, a `confirm` code is mailed and the response redirects to `/login/code`

#### Scenario: Recovery code in place of the authenticator
- **WHEN** alice, who has a TOTP secret and recovery codes, follows "Use a recovery code" on `/login/mfa`
- **THEN** the page shows the recovery-code form alone, with one Verify button, and a link back to the authenticator app

### Requirement: Passkey sign-in
`/login` and `/login/password` SHALL offer signing in with a passkey without a username or password while
`passkey_first_factor` is on and the effective requirement of the return target accepts a passkey alone,
and only then. The idp SHALL accept the passkey's answer only for a challenge it issued within the last
five minutes, for its own relying party ID and origin, from a passkey registered to an active user, when
the answer carries user verification, and when, at the time the answer arrives, `passkey_first_factor`
is on and the return target's requirement accepts a passkey alone, decided before any use of the
passkey is recorded. Acceptance SHALL complete the sign-in
as sign-in does, with the factor kind `passkey_alone`, without the password and without the
second-factor step, with the return target the sign-in page was opened with. Every failure SHALL
produce the same response and create no session. That response, and the page's message when the
browser reports that no passkey answered, SHALL say that a passkey signs in on its own only with its
PIN or biometric, and that a security key without a PIN needs one set in the browser's or system's
security key settings or the password instead, naming no vendor's tool; the page SHALL say the same
under the passkey sign-in.

#### Scenario: Passwordless
- **WHEN** `passkey_first_factor` is on, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa` and whose factors are `passkey_alone`

#### Scenario: Passwordless without user verification
- **WHEN** `passkey_first_factor` is on and alice's security key signs the challenge of `/login` without user verification
- **THEN** the response is 401, no session is created, the passkey's last use is not recorded, and the page says that a passkey signs in on its own only with its PIN or biometric and that a security key without a PIN needs one set

#### Scenario: Browser refuses a security key without a PIN
- **WHEN** `passkey_first_factor` is on and the browser reports on `/login` that no passkey answered, as for a security key without a PIN asked for user verification
- **THEN** the page says that no passkey was used, followed by the same text

#### Scenario: Switched off after the challenge
- **WHEN** a passwordless challenge was issued while `passkey_first_factor` was on, it is then switched off, and alice's synced passkey answers with user verification
- **THEN** no session is created and the passkey's last use is not recorded

#### Scenario: Passwordless, email not verified
- **WHEN** `passkey_first_factor` is on and carl, whose email is not verified, signs in with his passkey
- **THEN** no session is created, a `confirm` code is mailed to carl and the response redirects to `/login/code`

#### Scenario: Not offered
- **WHEN** `passkey_first_factor` is off and `/login` is served
- **THEN** it offers no passkey sign-in

#### Scenario: Posted while not offered
- **WHEN** `passkey_first_factor` is off and a passkey answer is posted to `/login/passkey`
- **THEN** the response is the same as for an unknown passkey and no session is created

#### Scenario: Refused by the application
- **WHEN** `passkey_first_factor` is on and `/login` is served with Harbor's authorization request as return target while Harbor has `refuse_passkey_alone` on
- **THEN** it offers no passkey sign-in, and a passkey answer posted to `/login/passkey` for that target is answered as an unknown passkey

#### Scenario: Return target kept
- **WHEN** `passkey_first_factor` is on and alice signs in with a passkey on `/login?return=/profile/security`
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
- **WHEN** a user without a second factor signs in with the password while no second factor is required
- **THEN** the session's methods are `pwd` and its factors `password`

#### Scenario: Password chosen after a code
- **WHEN** carl, who has no second factor, chooses a password after a sign-in code while no second factor is required
- **THEN** the session's methods are `pwd` and its factors `password`

#### Scenario: Recovery code
- **WHEN** alice completes the second-factor step with a recovery code
- **THEN** the session's methods are `pwd otp mfa` and its factors `password recovery`

#### Scenario: Code by mail
- **WHEN** a second factor is required, `mail_fallback` is on, and carl, who holds no second factor, enters the mailed second-factor code after his password
- **THEN** the session's methods are `pwd mail` and its factors `password mail`

#### Scenario: Security key as second factor
- **WHEN** alice completes the second-factor step with her security key touched without user verification
- **THEN** the session's methods are `pwd hwk mfa`, its factors `password passkey`, and the `signin.success` event records the passkey kind `key`

#### Scenario: Passkey added by a step-up
- **WHEN** alice's session's methods are `pwd otp mfa` and she completes a step-up with her synced passkey with user verification
- **THEN** the new session's methods are `pwd otp hwk mfa`, its factors `password totp passkey passkey_uv`, and the `signin.success` event records the passkey kind `synced-uv`

### Requirement: Passkeys
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as
discoverable credentials, with no attestation checked. Registration SHALL accept every answer, with or
without user verification, except in a sign-in whose return target's effective requirement asks user
verification of a passkey, where an answer without it SHALL be refused and nothing registered. The user
verification requested of the authenticator SHALL be `required` for the passkey sign-in and, where the
return target's requirement asks a second factor with user verification, at the step-up and
registration; `preferred` at the second-factor step; and otherwise `discouraged` at the step-up and
`preferred` at registration. The idp SHALL store per passkey a name of 1 to 64 characters, the credential id, the public
key, the signature counter, the backup flags and whether it ever answered with user verification (at
registration or any later use; shown only, never judged), and SHALL NOT store any private key. A user SHALL have
at most 20 passkeys. A credential id SHALL be registered at most once. An answer whose backup-eligible
flag differs from the stored one, or whose signature counter does not exceed a non-zero stored counter,
SHALL be refused, and a passkey's last use SHALL be recorded.

#### Scenario: Security key without a PIN
- **WHEN** alice registers a security key that answers without user verification
- **THEN** the passkey is registered, the second-factor step requests `preferred` and accepts it, and the passkey sign-in refuses it

#### Scenario: User verification requested
- **WHEN** `passkey_first_factor` is on and `/login` is served
- **THEN** its passkey sign-in requests user verification as `required`

#### Scenario: Registration where user verification is required
- **WHEN** GitLab requires a second factor and user verification, and bob, adding a passkey in a sign-in for GitLab, answers with a security key touched without a PIN
- **THEN** registration requested user verification as `required`, the answer is refused, and no passkey is registered

#### Scenario: Kind changed
- **WHEN** a passkey stored as a security key answers with the backup-eligible flag set
- **THEN** the answer is refused

#### Scenario: Cloned authenticator
- **WHEN** a passkey whose stored counter is 41 answers with counter 41
- **THEN** the answer is refused

#### Scenario: Twenty-first passkey
- **WHEN** alice, who has 20 passkeys, starts registering another
- **THEN** it is refused

#### Scenario: User verification remembered
- **WHEN** alice registers a security key that answers without user verification, and later signs in with it and its PIN alone while `passkey_first_factor` is on
- **THEN** the passkey is recorded as having answered with user verification

### Requirement: Step-up
`GET /login/mfa` with a valid session, a `return` target and no valid pending sign-in SHALL serve the
step-up for that target, taken under the return target rules. What the target needs SHALL be its
effective requirement under the `oidc` capability: for an authorization request its client's, with
`mfa` from its `acr_values`, and for any other target the server's sign-in setting. Where the session's
stored factor kinds meet it, the response SHALL redirect to the target. Otherwise the page SHALL offer
exactly the user's factors that would count: a TOTP code and a recovery code while any remains, while
`totp` is among the requirement's methods, and the passkeys, while `passkey` is, asked with user
verification `required` where the requirement asks it; where the user has none, the response SHALL
redirect to the target. It SHALL say what the application requires, a passkey where it
offers only passkeys, naming the administration for the built-in admin client's authorization request, and SHALL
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
- **WHEN** crm requires a second factor, alice's session's factors are `password`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session is replaced by one with the methods `pwd otp mfa`, the factors `password totp` and the same authentication time, and the response redirects to the authorization request

#### Scenario: Only factors that count
- **WHEN** crm requires a second factor with `second_factor_methods` `[passkey]`, and alice, holding a session of `password totp` and having a TOTP secret and a security key, opens the step-up for crm
- **THEN** the page offers only her security key, and a posted TOTP code is answered with 401

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to the step-up
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Nothing to step up
- **WHEN** alice's session meets the setting and she opens `/login/mfa?return=/oauth2/authorize?client_id=crm…`
- **THEN** the response redirects to the authorization request

#### Scenario: Administration on the admin host
- **WHEN** `IDP_ADMIN_URL` is set, no second factor is required by the server, and alice, holding a session of `password` and having a TOTP secret, opens the step-up for the built-in admin client's authorization request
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

#### Scenario: Other targets judged by the server's setting
- **WHEN** alice, who has a TOTP secret, holds a session of `password` while the server requires no second factor, and opens `/login/mfa?return=/admin/`
- **THEN** the response redirects to `/admin/`, whose entry's authorization judges the admin app's requirement

### Requirement: Code step
`/login/code` SHALL say "Check your email" and that the code is valid for 10 minutes, without naming the
address, and SHALL say why the code is asked by what asked for it, never by anything about the account
beyond what the page sequence already showed: to reset the password after "Forgot your password?",
that the account has no password yet for another `sign-in` code, to make sure it is the user for a
`confirm` code, and as the second step for a `second-factor` code. It SHALL take
the code, offer sending a new code and offer a way back to `/login`. It SHALL
work without scripts. An empty code SHALL be answered with 401 and not counted. A wrong code SHALL be
answered with 401 and no session. A correct `sign-in` code SHALL continue with the second-factor step for
a user with a second factor and otherwise with the new-password step; a correct `confirm` code SHALL
continue with the enrolment step where it applies, else complete the sign-in with the methods and factor
kinds of the flow's earlier steps; a correct
`second-factor` code SHALL add the kind `mail` and the method `mail` and complete the sign-in. A
`second-factor` code SHALL be refused, and the flow ended, while the effective requirement of the flow's
return target does not accept the mail fallback, and a flow of a passkey
alone SHALL end at its `confirm` code while passkeys cannot sign in on their own. Sending a new code
SHALL answer with the same page and notice whether or not a mail went out; beyond 30 requests a minute
from one client address it SHALL start nothing.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Mail fallback switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail_fallback` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

#### Scenario: Why the code, after Forgot
- **WHEN** "Forgot your password?" is pressed for `alice` and for a name no account has
- **THEN** both code pages say "To reset your password, enter the code we sent. Valid for 10 minutes."

#### Scenario: New code notice
- **WHEN** carl asks for a new code, whether or not a mail goes out
- **THEN** the page says "If we can reach your address, a new code is on its way (at most one a minute, a few a day). Use the newest code you got, and check your spam folder."

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code, or the password of an
enrolment link naming `password`, and the second-factor step when the user has a second factor. It SHALL
say "Choose a password", show the user's username, state the password rules, and hold the username in a hidden field with
`autocomplete="username"` and two password fields with `autocomplete="new-password"`. A password the
rules accept and repeated alike SHALL be written, add the kind `password` and the method `pwd`, and
the sign-in SHALL continue with the enrolment step where it applies, else complete with the methods
and factor kinds of the factors checked. A mismatch or a password the rules refuse SHALL be answered
with 400 and write nothing.

#### Scenario: Password chosen
- **WHEN** no second factor is required and carl, after his code, posts `carl horse battery` twice
- **THEN** his password is set, a session with the methods `pwd` and the factors `password` is created and the response redirects to the return target

#### Scenario: Mismatch
- **WHEN** carl posts two different passwords
- **THEN** the response is 400 and no password is written

#### Scenario: Username shown
- **WHEN** bea, who signed in for the first time with her email address, reaches "Choose a password"
- **THEN** the page says "Your username is bea.tanaka133."

### Requirement: Email verification by code
A user's address SHALL become verified only through a sign-up link or a correct mail code. A sign-in
completed for a user whose address is not verified SHALL create no session, mail a `confirm` code and
continue with the code step. For a flow begun by a passkey alone, the code SHALL be accepted only while
passkeys may sign in on their own, decided before the code is used.

#### Scenario: Verified by the code
- **WHEN** no second factor is required and bob, whose email is not verified and who holds no second factor, posts his password and then the `confirm` code
- **THEN** his email is verified and a session with the methods `pwd` is created

#### Scenario: Passkey alone switched off
- **WHEN** carl signed in with his passkey alone, `passkey_first_factor` is then switched off, and he posts the `confirm` code
- **THEN** no session is created, the code stays unused and his email stays unverified

### Requirement: Enrolment step
A sign-in SHALL add, after the first factor, the held factor the second-factor step asked and a
password the flow asks for, and before its session, a second factor where the flow's factor kinds do not meet the
effective requirement of its return target: a choice among the requirement's methods of an
authenticator app and a passkey, the passkey with user verification where the requirement asks it,
and, while the requirement accepts the mail fallback and the user holds no factor that counts for it,
"Email me a code instead", which mails a `second-factor` code and completes the sign-in with it, unless
a recent mail code counts in its place. It SHALL also add what an enrolment link names while that
method is among the server's `second_factor_methods`, `second-factor` offering the same choices as a
requirement that asks a second factor, and after a recovery code SHALL offer a replacement among the
requirement's methods, which the user MAY decline when the requirement is met. A password SHALL be
added first where an enrolment link names it, or where the user has none and the user has no passkey
or the return target's requirement accepts no passkey alone. Nothing SHALL be enrolled before every
earlier step passed. The choices SHALL be posted, never followed by a link. A new authenticator SHALL
replace the user's TOTP secret; a passkey SHALL never be removed by the flow. The step SHALL name what
it adds in its page title and heading alike, in plain words ("Set up two-step sign-in", "Add a
passkey"); declining an optional replacement ("Skip, sign me in") and ending the sign-in ("Stop
signing in") SHALL be labelled apart. Adding a factor SHALL create the session with the factor's kind
added, recording the factor as proved; the user's first second factor SHALL issue a set of recovery
codes, shown once after it. A passkey added without user verification SHALL be followed by the advice
to give the key a PIN to sign in with it alone, only while `passkey_first_factor` is on. A sign-in whose
flow does not meet the requirement and has nothing to offer SHALL create no session and SHALL show a
short page saying that this account cannot sign in to the application, with a way back to `/login`.

#### Scenario: Second factor required
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session of `password totp` and shows ten recovery codes

#### Scenario: Required by the application only
- **WHEN** no second factor is required by the server, GitLab has `require_second_factor` on, and bob, who has only a password and a verified address, signs in for GitLab and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey before any session, and the same sign-in for wiki would have created a session of `password`

#### Scenario: Only a passkey counts
- **WHEN** a second factor is required with `second_factor_methods` `[passkey]`, and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the sign-in says that a passkey is required and offers only adding one

#### Scenario: Methods narrowed by the application
- **WHEN** `second_factor_methods` is `[totp, passkey]`, Harbor requires a second factor with `second_factor_methods` `[passkey]`, and alice, who has only a password and a verified address, signs in for Harbor and passes the confirm code
- **THEN** the sign-in offers only adding a passkey

#### Scenario: Code by mail offered
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and carl, who has only a password and a verified address, posts his password
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", mails nothing yet, and choosing the mail code mails a `second-factor` code and redirects to `/login/code`

#### Scenario: Code by mail not offered to a holder
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and bob, who has only a password and a TOTP secret, signs in with his password and code
- **THEN** a session is created without an enrolment, and the mail code is offered nowhere in the sign-in

#### Scenario: Code by mail offered to a holder of a factor that does not count
- **WHEN** a second factor is required with `second_factor_methods` `[passkey]`, `mail_fallback` is on, and bob, who has only a TOTP secret, signs in for crm with his password and code
- **THEN** the sign-in offers adding a passkey first and "Email me a code instead", and the mailed code completes a session of `password totp mail`

#### Scenario: Nothing to offer
- **WHEN** `second_factor_methods` is empty, `mail_fallback` is on, GitLab requires a second factor and refuses the mail fallback, and carl, who has only a password and a verified address, signs in for GitLab
- **THEN** no session is created and the page says that carl's account cannot sign in to GitLab

#### Scenario: Mail fallback refused by the application
- **WHEN** `mail_fallback` is on, GitLab requires a second factor and has `refuse_mail_fallback` on, and carl, who has only a password and a verified address, signs in for GitLab
- **THEN** the sign-in offers an authenticator app or a passkey and no "Email me a code instead"

#### Scenario: Nothing to add
- **WHEN** a second factor is required and alice, who has a TOTP secret, signs in with her password and code while `totp` is among the methods
- **THEN** a session is created without an enrolment

#### Scenario: Replacement after a recovery code
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]` and alice signs in with her password, a recovery code and the confirm code
- **THEN** the sign-in offers a new authenticator app or a passkey, "Skip, sign me in" and "Stop signing in", and a new authenticator replaces her old TOTP secret

#### Scenario: Passkey with user verification required
- **WHEN** GitLab requires a second factor and user verification, and alice, who has only a password, adds a passkey in a sign-in for GitLab with her laptop's fingerprint reader
- **THEN** the passkey is registered and the session's factors are `password passkey passkey_uv`

#### Scenario: PIN hint
- **WHEN** `passkey_first_factor` is on and alice adds a security key that answers without user verification
- **THEN** the sign-in says the key was added as a second factor and that it signs in alone only with a PIN

#### Scenario: No PIN hint while passkeys may not sign in alone
- **WHEN** `passkey_first_factor` is off and alice adds the same key
- **THEN** no PIN advice is shown

### Requirement: Confirm code before enrolment
A sign-in SHALL require a correct `confirm` code before its enrolment step when the address is not
verified and when a user who proved only a password is about to add a first second factor, and, after a
recovery code, before its session, its password write or its enrolment step, whatever the sign-in
adds; unless the flow accepted a mail code within the last 5 minutes. Where "Email me a code instead" is among the
choices, the `confirm` code a first second factor after a password alone requires SHALL be sent only
once the user chooses an authenticator app or a passkey.

#### Scenario: Password alone, first factor
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, who has only a password, posts her password
- **THEN** a `confirm` code is mailed and nothing is offered for enrolment until it is entered

#### Scenario: Deferred while a mail code is offered
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and carl, who has only a password and a verified address, posts his password and chooses "Add an authenticator app"
- **THEN** a `confirm` code is mailed then, and the authenticator app is offered after it

#### Scenario: After a sign-in code
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and carl, without a password, passes the `sign-in` code and chooses a password
- **THEN** the enrolment step follows without a further code

#### Scenario: Code older than 5 minutes
- **WHEN** the same carl chooses his password 7 minutes after his `sign-in` code and picks an authenticator app
- **THEN** a `confirm` code is mailed before the authenticator app is offered

#### Scenario: Recovery code with nothing to add
- **WHEN** no second factor is required, alice holds a TOTP secret, and she follows `/login?enrol=password` and posts her password and a recovery code
- **THEN** a `confirm` code is mailed and no password can be chosen before it is entered

### Requirement: Enrolment links
`GET /login?enrol=` with `password`, `totp`, `passkey`, `second-factor` or `proof` SHALL serve the first
sign-in page and change nothing; with a session it SHALL show the session's user's name with "Cancel" in place of
the name field. In place of the sign-in page's heading, message and sign-up link it SHALL say what the
link is for ("Change your password", "Confirm it's you", …) and, unless it only proves, that the user
confirms it is them first. Its form SHALL start a sign-in that asks the first factor and one held factor as
always, then adds what the link names where its method is among the server's `second_factor_methods`,
then replaces the session as a sign-in does. `proof` ("Confirm it's you") SHALL add nothing beyond what
the sign-in itself requires: the new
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
- **WHEN** `second_factor_methods` is `[passkey]` and alice, signed in, follows `/login?enrol=totp` and posts her password and her passkey
- **THEN** no authenticator app is enrolled

#### Scenario: Confirm it's you
- **WHEN** alice, signed in with her password alone, follows `/login?enrol=proof&return=/profile/security` and posts her password and her authenticator's code
- **THEN** nothing is enrolled, and the response redirects to `/profile/security` with a new session recording the code as proved

#### Scenario: Says what it is for
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` while sign-up is open and a theme sets a heading and a message
- **THEN** the page says "Change your password" and "First confirm it's you.", without the theme's heading and message and without "No account? Create one"

### Requirement: Recent mail code counts
A correct `sign-in` or `confirm` code accepted in the flow SHALL count as the second factor `mail` where
the enrolment step would offer "Email me a code instead" because the flow's factor kinds do not meet the
effective requirement of its return target, until 5 minutes after the code was accepted, and only while
the user has chosen no factor to add, the flow follows no enrolment link but "Confirm it's you", and no
recovery code was used in it: the
sign-in SHALL then add the kind `mail` and the method `mail` and complete without the enrolment step and
without mailing a `second-factor` code. A flow that has not accepted a code in it SHALL NOT count one.
After 5 minutes the flow SHALL continue as it would without the code.

#### Scenario: Password chosen after a sign-in code
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and carl, who has no password and no second factor, posts his `sign-in` code and chooses a password 2 minutes later
- **THEN** a session of `password mail` with the methods `pwd mail` is created, no enrolment is offered, and carl received one mail in the whole sign-in

#### Scenario: Too late
- **WHEN** the same carl chooses his password 6 minutes after his `sign-in` code
- **THEN** the sign-in offers an authenticator app and "Email me a code instead", as without the earlier code

#### Scenario: Confirm code then second factor
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and bob, whose email is not verified and who has only a password, posts his password and then the `confirm` code
- **THEN** a session of `password mail` is created and no `second-factor` code is mailed

#### Scenario: Factor chosen before the code
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and carl, who has a password and a verified address, posts his password, chooses "Add an authenticator app" and posts the `confirm` code
- **THEN** the authenticator app is offered, and no session of `password mail` is created

#### Scenario: Enrolment link
- **WHEN** `second_factor_methods` is `[totp]`, `mail_fallback` is on, and carl, after a `sign-in` code and a new password, follows `/login?enrol=second-factor`
- **THEN** the sign-in offers an authenticator app and "Email me a code instead"

#### Scenario: Mail fallback off
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is off, and carl posts his `sign-in` code and chooses a password
- **THEN** the sign-in offers an authenticator app without a further code

#### Scenario: Mail fallback refused by the application
- **WHEN** `mail_fallback` is on, GitLab requires a second factor and has `refuse_mail_fallback` on, and carl posts his `sign-in` code for GitLab and chooses a password
- **THEN** the sign-in offers an authenticator app or a passkey without a further code, and no session of `password mail` is created

#### Scenario: Held factor still asked
- **WHEN** `mail_fallback` is on and alice, who has a TOTP secret, posts the code after "Forgot your password?"
- **THEN** the second-factor step still asks her authenticator's code

#### Scenario: Nothing needed
- **WHEN** no second factor is required, `mail_fallback` is on, and carl posts his `sign-in` code for wiki and chooses a password
- **THEN** a session of `password` is created, without the kind `mail`

#### Scenario: After a recovery code
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and bob, who has a TOTP secret and recovery codes, posts his password, a recovery code and the `confirm` code
- **THEN** the sign-in offers a replacement authenticator app, no "Email me a code instead", and creates no session of `password recovery mail`

#### Scenario: Sign-up without a code
- **WHEN** a second factor is required with `second_factor_methods` `[totp]`, `mail_fallback` is on, and nina completes her sign-up through its link
- **THEN** the sign-in offers an authenticator app and "Email me a code instead"
