## MODIFIED Requirements

### Requirement: Password storage
A user SHALL have at most one password, stored only as an Argon2id hash (m=19456 KiB, t=2, p=1) of
HMAC-SHA256 of the password keyed with the pepper, in PHC string format naming the pepper by an id
derived from it. A user without a stored hash SHALL NOT be able to sign in with a password.
A new password SHALL be 8 to 1024 characters long and SHALL NOT equal the user's username, email or the
email's local part, compared after Unicode NFC normalisation and case folding; there SHALL be no
composition rules and no list of common passwords. The server SHALL enforce these rules on every path
that sets a password, and every form that takes a new password SHALL state them, as one line, before the
password is typed. A stored password SHALL NOT be checked against them.
When a sign-in succeeds against a hash made with other parameters or another pepper than the current
ones, the hash SHALL be replaced by one made with the current ones, unless the stored hash changed in the
meantime.

#### Scenario: Short password
- **WHEN** a user sets the password `horse12` (7 characters)
- **THEN** it is refused, naming the minimum length

#### Scenario: Password is the email's local part
- **WHEN** alice, whose email is `Alice.Smith@example.org`, sets the password `alice.smith`
- **THEN** it is refused, saying it must not be her name or email

#### Scenario: Rules before typing
- **WHEN** a user opens a form that sets a new password
- **THEN** it states "At least 8 characters. Not your name or email." before the password field is filled

#### Scenario: Older short password
- **WHEN** bob signs in with the 6-character password he set before these rules
- **THEN** the sign-in succeeds

#### Scenario: Stored form
- **WHEN** a user sets a password
- **THEN** the stored value starts with `$argon2id$v=19$m=19456,t=2,p=1,` and does not contain the password

#### Scenario: Rehash after pepper rotation
- **WHEN** a user signs in whose hash was made with the pepper now set as `IDP_PASSWORD_PEPPER_PREVIOUS`
- **THEN** the sign-in succeeds and the stored hash afterwards names the current pepper

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show, except where it shows the account
choice or the remembered account alone under the rules on the remembered account on the sign-in page, a
form taking only a username or email, the passkey sign-in while passkeys can sign in on their own, and
"Remember me" under its rules.
`POST /login` with a name and no password SHALL be counted on the first page's own limit of the sign-in
throttle, SHALL look the name up alike for every name, and SHALL start a pending sign-in flow holding
the name. For an active account without a first factor (no password and no passkey that may sign in on
its own for the return target) whose address may receive sign-in codes, it SHALL continue with the code
step for a `sign-in` code. Every other name SHALL be answered alike, in content, flow cookie size and
timing: a redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name as the
chip of the sign-in page wording, leading back to the first page; a hidden field holding the name with
`autocomplete="username"`; a password field; the passkey sign-in on the same condition; "Remember me"
under its rules; and "Forgot your password?". Without a valid pending sign-in flow at that step it SHALL
redirect to `/login` with the return target.
`POST /login/password` SHALL check the password for the flow's name, and `POST /login` with a name and a
password together SHALL check that password for that name. A password check SHALL succeed only for an
active user whose password matches. Every failure (unknown name, wrong password, inactive user, no
password set) SHALL produce the same response, the page the password was posted from with the same
message, in comparable time. The exception: a user awaiting approval who is enabled and not expired and
whose password matches SHALL be answered with 403 and a page saying that the account awaits approval,
and SHALL get no session. A name posted with a password to an account without one SHALL be such a
failure and SHALL send nothing. A name or password over its maximum under the form request limits SHALL
be such a failure, decided without looking the name up; a name over its maximum posted alone SHALL be
held as an empty name.
A successful password check SHALL complete the sign-in for a user without a second factor; for a user
with one it SHALL create no session and continue with the second-factor step. Completing a sign-in of a
user whose email is verified SHALL make the browser's session for the return target's application under
the session rules, make or leave the browser's remembered sign-in under the rules of "Remember me", and
redirect to the return target; a user whose email is not verified SHALL continue as "Email verification
by code" requires.

#### Scenario: Sign-in by email
- **WHEN** no second factor is required and alice, who has no second factor and a verified email, posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** alice's browser, holding her sessions for My profile and for wiki, signs in again at `/login?return=/profile/`
- **THEN** the response sets a different cookie value, the previous value is accepted for nothing, and her session for wiki is valid under the new value

#### Scenario: Sign-in for one application
- **WHEN** bob, whose browser holds no session, signs in at `/login?return=/profile/`
- **THEN** his browser holds a session for My profile and none for any other application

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
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`, each with "Remember me" ticked and the same public key
- **THEN** the three responses have the same status and redirect, and their flow cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and shows it as a chip leading back to `/login`, read by assistive technology as "Not alice?" and "Not nobody?"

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

#### Scenario: Passkey sign-in remembered
- **WHEN** `passkey_first_factor` is on and erin ticks "Remember me" on `/login` and signs in with her passkey and its PIN
- **THEN** her browser holds a session and a remembered sign-in with the factors `passkey_alone`

### Requirement: Sessions
A browser SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax, without an expiry) holding 256 random bits, the browser token; the database SHALL store
only its SHA-256 hash, with each of the browser's sessions. A browser SHALL hold at most one session per
application.
Every completed sign-in, resume of a remembered sign-in and step-up SHALL issue a new browser token: the
browser's other valid sessions of the same user SHALL stay valid under it, its sessions of any other user
SHALL end, and the previous token SHALL name no session afterwards. A sign-in, resume or step-up of the
user a valid session belongs to, for its application in its browser, SHALL keep the session's id; any
other sign-in or resume for that application SHALL end the browser's session for it, if any, and make a
new one.
A session SHALL record its application; the user; the authentication time; the authentication methods;
the factor kinds of the sign-in under the `oidc` sign-in policy; when the sign-in or its last step-up
last proved or enrolled a factor the user holds (for a user holding no second factor, the time of the
sign-in's last factor; a recovery code only together with the mail code its flow used, and never in a
step-up); and, for the user's own overview, the client address and user agent; a session made by a
resume SHALL record those of the remembered sign-in.
A session SHALL end when it has been idle longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), its idle
time counted from its own last use; when `IDP_SESSION_MAX_AGE` (default 168h) has passed since its
authentication or, for a session made by a resume, since that resume; when its user is no longer active
or is deleted; when its client is deleted; or when it was made without a password and passkeys may no
longer sign in on their own. A session ended this way SHALL NOT become valid again when the user is
re-enabled. A session found ended on use SHALL be deleted; the others SHALL be deleted by a periodic
purge. A cookie that names no valid session SHALL be ignored, not cleared; the next sign-in replaces it.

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
- **THEN** her session still records no recent proof

#### Scenario: Idle counted per application
- **WHEN** alice's browser holds sessions for My profile and for wiki, and only My profile is used for 9 hours
- **THEN** her session for wiki has ended and her session for My profile is valid

#### Scenario: Client deleted
- **WHEN** carol deletes the client `wiki` while alice's browser holds a session for it
- **THEN** that session no longer exists and alice's session for My profile is valid

#### Scenario: Another user on a shared browser
- **WHEN** bob left his session for wiki in a shared browser, and alice signs in there at `/login?return=/profile/`
- **THEN** bob's session for wiki no longer exists, the browser holds alice's session for My profile, and alice opening wiki gets the sign-in page

#### Scenario: Ended session not revived
- **WHEN** alice's session for wiki in her browser idled out, and she signs in for wiki there again
- **THEN** the browser holds a new session for wiki with a new id

#### Scenario: Resumed session outlives the remembered authentication time
- **WHEN** alice was remembered 10 days ago, has resumed since, and resumes for wiki today with the default settings
- **THEN** her session for wiki is valid, records the authentication time of 10 days ago, and ends at the latest 168 hours after today's resume

### Requirement: Sign-out
`/logout` SHALL act on the browser's session for the application of its `return` target, taken under
the return target rules, or My profile's without one. `GET /logout` SHALL show a confirmation form
headed by a question naming that application ("Sign out of My profile?", "Sign out of Wiki?"), with no
further sentence, a "Sign out" button and "Cancel". `POST /logout` SHALL end that session and revoke
every grant made in it, an admin session included; SHALL clear the admin session cookie of the base
host when the admin app's session ended; and SHALL redirect to `/login` carrying the return target and
`noresume=1`. The browser's sessions for other applications and its remembered sign-in SHALL stay; the
session cookie SHALL be cleared only when the browser then holds no valid session. Without a session for
that application, `GET` and `POST /logout` SHALL end nothing and redirect to `/login` with the return
target and `noresume=1`.

#### Scenario: Sign-out
- **WHEN** alice, whose browser holds sessions for My profile and for wiki, posts the sign-out form of `/logout`
- **THEN** her session for My profile no longer exists, her session for wiki is valid, and the response redirects to `/login` with `noresume=1`

#### Scenario: Sign-out of an application
- **WHEN** bob, refused by wiki's client gate, follows "Sign out" to `/logout?return=` wiki's authorization request and posts the form
- **THEN** his session for wiki and its grants have ended, his session for My profile is valid, and the response redirects to `/login` with `noresume=1` and wiki's request as return target

#### Scenario: Confirmation names the application
- **WHEN** alice opens `/logout?return=` the authorization request of the client named "Wiki"
- **THEN** the page asks "Sign out of Wiki?" and offers "Sign out" and "Cancel", and says nothing more

#### Scenario: Last session
- **WHEN** alice, whose browser holds only her session for My profile, posts the sign-out form
- **THEN** that session no longer exists and the session cookie is cleared

#### Scenario: Remembered sign-in offered after sign-out
- **WHEN** alice, remembered, signs out of My profile
- **THEN** her remembered sign-in is still valid, and the sign-in page served next shows her card and does not resume

### Requirement: Password writes audited
Every write of a password hash SHALL record an audit event in the same transaction, naming the user and
how the password was set, and SHALL NOT include the hash or the password. An administrator's deletion
of a password SHALL be recorded as `user.password.remove`, naming the administrator as actor. A password
write SHALL NOT change the user's `updated_at`.

#### Scenario: Code recorded
- **WHEN** alice chooses a new password after "Forgot your password?" and its code
- **THEN** a `user.password.set` event targets alice with detail `{"via":"code"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`

#### Scenario: User not touched
- **WHEN** alice's password is set, by alice after a sign-in code or by the dev seed
- **THEN** alice's `updated_at` is what it was before

### Requirement: Sign-in throttle
Attempts SHALL be counted in memory on these keys: sign-in attempts per account name as entered and per
client address; TOTP and recovery-code attempts per user (the user's second-factor count) and per client
address; mail code entries per name as entered together with the client address; passkey answers per
client address; sign-up requests per email address as entered and per client address, the latter apart
from sign-in's client-address count; "Forgot your password?" requests per client address; and user code
entries on the device code page per client address, on a count of their own apart from every other
count. An empty account name or sign-up email address, or one over its maximum under the form request
limits, SHALL be counted per client address only. An attempt SHALL be counted when it is admitted, so
that concurrent attempts cannot pass together.
After five counted failures of a key, the next attempt on it SHALL be refused with 429, without checking
the password, code or passkey and without sending any email, until a delay has passed since the last
counted attempt: one second after the fifth, doubling with each further one, up to one minute for an
account name, a mail code's name or a sign-up's email address, and fifteen minutes for a user's
second-factor count and a client address, the device code page's included.
A success SHALL clear the count of the key it succeeded on and SHALL NOT add to the address's, except
that a right user code SHALL only take back its own entry from the device code page's count. A correct
password of a user awaiting approval SHALL count as a success; a correct password SHALL NOT clear the
user's second-factor count; every admitted sign-up request SHALL count as a failure. A user's
second-factor count SHALL be forgotten only on a success on it or 24 hours after its last counted
attempt, and the device code page's count only 24 hours after its last counted entry; any other count
SHALL be forgotten fifteen minutes after its delay has run out. Accounts SHALL NOT be locked.
Posts of a name alone to the first sign-in page SHALL be counted per client address on a count of their
own, apart from every other count: at most 30 SHALL be admitted in a minute, counted from the first, and
a further one SHALL be refused with 429 until that minute has passed. This count SHALL never be taken
back by a success and SHALL NOT delay a password, code or passkey check.

#### Scenario: Sixth attempt too soon
- **WHEN** a sixth sign-in for `alice` arrives within one second of the fifth failure
- **THEN** it is refused with 429 without the password being checked

#### Scenario: Parallel attempts
- **WHEN** ten sign-ins for `alice` arrive at once after five failures and the delay has passed
- **THEN** one password is checked and the others are refused with 429

#### Scenario: After the delay
- **WHEN** the correct password for `alice` arrives after the delay has passed
- **THEN** the sign-in succeeds

#### Scenario: Second-factor guesses
- **WHEN** a sixth TOTP code for alice arrives at `/login/mfa` within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Second-factor count kept
- **WHEN** an hour after ten wrong TOTP codes for alice another wrong code arrives, and then another at once
- **THEN** the second is refused with 429

#### Scenario: Mail code guesses
- **WHEN** a sixth code for `bob` arrives at `/login/code` from one client address within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Sign-up mails to one address
- **WHEN** a sixth sign-up for `nina@example.org` arrives within one second of the fifth
- **THEN** it is refused with 429 and no email is sent

#### Scenario: Sign-ups do not slow sign-ins
- **WHEN** ten sign-ups arrive from one client address within a second, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

#### Scenario: Over-long names are not keys
- **WHEN** fifty sign-ins with fifty different names of 300 characters arrive from one client address
- **THEN** those admitted are counted on that address only, and no account name count holds any of the names

#### Scenario: First page limit
- **WHEN** a 31st name is posted alone to `/login` from one client address within a minute of the first
- **THEN** it is refused with 429 and a `Retry-After` header, and alice's correct password posted from that address to `/login/password` still signs her in

#### Scenario: Device code guesses
- **WHEN** a sixth wrong user code arrives at `/device` from one client address within one second of the fifth
- **THEN** it is refused with 429 without any device authorization being looked up

#### Scenario: Device codes do not slow sign-ins
- **WHEN** ten wrong user codes arrive at `/device` from one client address, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

#### Scenario: Device code count kept
- **WHEN** an hour after ten wrong user codes from one client address another wrong one arrives from it, and then another at once
- **THEN** the second is refused with 429

#### Scenario: Own right code does not reset
- **WHEN** after five wrong user codes from one client address a right code of the same address's own pending authorization is entered, and then a wrong one within one second
- **THEN** the wrong one is refused with 429

#### Scenario: Malformed user code not counted
- **WHEN** `KDRT-WQPA`, which holds a vowel, is posted to `/device` twenty times from one client address
- **THEN** none is refused with 429 and none is counted

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a
successful password check or `sign-in` code of such a user, the pending sign-in flow SHALL continue at
`/login/mfa`, holding the return target, whether or not the return target's effective requirement asks
a second factor.
`/login/mfa` SHALL ask one factor, the user's pick among those it offers: the user's factors of the
methods of the return target's effective requirement, a TOTP code and every passkey; where the user
holds none of those, every factor they hold; and a recovery code while any remains. Where it offers
passkeys but not the TOTP secret the user holds, it SHALL say that only a passkey is accepted there. A
factor it does not offer SHALL be refused as wrong. A passkey answer without user verification SHALL be
accepted as the held factor without the kind `passkey_uv`; where the requirement asks user verification,
the sign-in SHALL then continue with the enrolment step. The recovery-code form SHALL be shown in place
of the other forms, not beside them: when asked for (`?use=recovery`), after a wrong recovery code, and
when it is the only factor offered; the page SHALL link from one view to the other.
A correct factor SHALL, after a sign-in code, continue with the new-password step, and otherwise
continue with the confirm code, the enrolment step or the session as those require, adding the kind
`totp`, `recovery` or `passkey`, and `passkey_uv` besides for a passkey answer carrying user
verification. A wrong factor SHALL be answered with 401 and no session. A pending sign-in flow not valid
under the pending sign-in flow rules SHALL create no session; `GET /login/mfa` without a valid pending
sign-in SHALL serve the step-up where it applies, and SHALL otherwise redirect to `/login`.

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
passkey is recorded. Acceptance SHALL complete the sign-in as sign-in does, with the factor kind
`passkey_alone`, without the password and without the second-factor step, with the return target the
sign-in page was opened with. Every failure SHALL produce the same response and create no session. That
response, the page's message when the browser reports that no passkey answered, and the text under the
passkey sign-in SHALL say that a passkey signs in on its own only with its PIN or biometric, and that a
security key without a PIN needs one set in the browser's or system's security key settings or the
password instead, naming no vendor's tool.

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

### Requirement: TOTP
A user SHALL have at most one TOTP secret: 160 random bits, used with HMAC-SHA1, six digits and 30-second
steps (RFC 6238), stored only encrypted under the key encryption key and bound to its user. A secret SHALL
take effect only once a correct code for it has been entered. A secret being set up SHALL be carried
only in a set-up state sealed for 5 minutes and bound to its sign-in flow. A wrong code SHALL show the
same secret again without extending those 5 minutes; a posted state no longer valid SHALL be answered
with a new secret, saying that the QR code is new. The page SHALL name what an authenticator app is
and show the key as text in groups of four characters. A code SHALL be accepted for the current step and
the one before and after, and only for a step later than the last one accepted for the user, concurrent
requests included. The secret's last use SHALL be the start of the last accepted step once that step is
later than the one after the step in which the secret was added, and none before.

#### Scenario: Replay
- **WHEN** a code that was accepted at `/login/mfa` is entered again in the same 30 seconds
- **THEN** it is refused

#### Scenario: Clock drift
- **WHEN** alice enters the code of the previous 30-second step
- **THEN** it is accepted

#### Scenario: Last use
- **WHEN** bob added his authenticator app at 10:00:05 and signs in at 10:01:10 with its current code
- **THEN** the app's last use is 10:01:00

#### Scenario: Enrolment is not a use
- **WHEN** bob has just added his authenticator app and has entered no other code
- **THEN** the app has no last use

#### Scenario: Stored form
- **WHEN** the `totp_secrets` table is read
- **THEN** no column holds the seed in plain text

#### Scenario: Wrong code keeps the QR code
- **WHEN** bob, adding an authenticator app, posts a wrong code and then the current code of the secret first shown
- **THEN** the first answer is 401 showing the same key and set-up state and storing no secret, and the second adds that secret

#### Scenario: Expired set-up
- **WHEN** bob posts a code 6 minutes after the authenticator page was shown
- **THEN** the answer shows a new key and says the set-up expired and the QR code is new

#### Scenario: State dead after success
- **WHEN** bob's set-up state and flow cookie are posted again after his authenticator was added
- **THEN** nothing is stored and the browser is sent to `/login`

### Requirement: Step-up
`GET /login/mfa` with a `return` target and no valid pending sign-in SHALL serve the step-up for that
target, taken under the return target rules, of the browser's session for the target's application.
The browser's sessions for other applications SHALL NOT be stepped up or consulted; without a session
for the target's application the response SHALL redirect to `/login` with the target.
What the target needs SHALL be its effective requirement under the `oidc` capability: for an
authorization request its client's, with `mfa` from its `acr_values`, and for any other target the
server's sign-in setting. Where the session's stored factor kinds meet it, the response SHALL redirect to
the target. Otherwise the page SHALL offer exactly the user's factors that would count: a TOTP code and
a recovery code while any remains, while `totp` is among the requirement's methods, and the passkeys
while `passkey` is; where the user has none, the response SHALL redirect to the target. The page SHALL
say what the application requires, a passkey where it offers only passkeys, naming the administration
for the built-in admin client's authorization request, and SHALL offer signing in again through
`/login`. `POST /login/mfa` SHALL decide what is needed again in the same way.
The step-up SHALL require the session to hold `password`. A passkey answer SHALL be accepted only for a
challenge the step-up issued to that session. A correct factor SHALL complete the step-up on the same
session, keeping its id and its authentication time, adding the factor's methods to its methods and the
factor's kind to its factor kinds, under a new browser token as a sign-in issues, and SHALL redirect to
the target. A wrong factor SHALL be answered with 401 and change nothing. The step-up SHALL be
throttled, counted and audited as the second-factor step; a completed step-up SHALL be counted and
audited as a completed sign-in, its event marked as a step-up.

#### Scenario: Second factor added
- **WHEN** crm requires a second factor, alice's session's factors are `password`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session for crm keeps its id and the same authentication time and now has the methods `pwd otp mfa` and the factors `password totp`, and the response redirects to the authorization request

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

#### Scenario: Grants kept
- **WHEN** alice holds a code-flow grant of crm made in her session for crm and completes a step-up for crm
- **THEN** crm's next refresh succeeds, and its ID token carries the same `sid`

#### Scenario: Other applications untouched
- **WHEN** alice's browser holds sessions of `password` for My profile and for crm, and she completes a step-up for crm with her authenticator's code
- **THEN** her session for My profile still has the factors `password`

#### Scenario: No session for the target's application
- **WHEN** alice's browser holds only a session for My profile and she opens `/login/mfa?return=` crm's authorization request
- **THEN** the response redirects to `/login` with crm's request as return target

#### Scenario: Passkey challenge of another session
- **WHEN** alice posts to the step-up in one browser a passkey answer to a challenge the step-up issued to her session in another browser
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Step-up audited
- **WHEN** alice completes a step-up with her passkey
- **THEN** one `signin.success` event targets alice, records the methods and factor kinds of the stepped-up session and the passkey kind, and marks it as a step-up

#### Scenario: Other targets judged by the server's setting
- **WHEN** alice, who has a TOTP secret, holds a session for My profile of `password` while the server requires no second factor, and opens `/login/mfa?return=/admin/`
- **THEN** the response redirects to `/admin/`, whose entry's authorization judges the admin app's requirement

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client when the page continues:
an authorization request (that request on `/oauth2/authorize`, the request a consent form carries, or a
page carrying it as its return target) that names a client and one of that client's registered redirect
URIs, as the authorization endpoint identifies them when the page is served; or a device confirmation
(the device confirmation page, a page answering its form, or a page carrying the confirmation as its
return target) of a device authorization stored and unexpired when the page is served.
Any other page, the sign-out pages, the page reporting an internal error, and a page whose request names
the built-in admin client SHALL show no band. A band whose client cannot be read SHALL be left out, the
page served otherwise unchanged.
The band SHALL show the client's logo, or a generic application icon when it has none, then the
client's display name on one line, cut with an ellipsis when it does not fit, and no other visible
text; it SHALL be no link. Assistive technology SHALL read it as "Creating an account for" and the name
on the sign-up pages and as "Signing in to" and the name on every other page, the logo being
decorative. The band SHALL take no colour from the page's theme; the theme's logo SHALL stay in the
page header. The name SHALL reach the page only as escaped text, and the logo only as an image at the
client's host-relative logo URL, under the pages' unchanged Content-Security-Policy.

#### Scenario: Client with a logo
- **WHEN** `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://jellyfin.example/sso/cb…` is served, `jellyfin` has the built-in logo `jellyfin` and `https://jellyfin.example/sso/cb` is one of its redirect URIs
- **THEN** the card begins, above the heading, with a band showing `/static/app-logos/jellyfin.svg` with an empty text alternative and the name `Jellyfin`, read by assistive technology as "Signing in to Jellyfin"

#### Scenario: Client without logo shows the generic disc
- **WHEN** the same page is served for the client `wiki`, named `Company Wiki`, which has no logo
- **THEN** the band shows the generic application icon on a muted disc and `Company Wiki`

#### Scenario: Unvalidated request shows no band
- **WHEN** `/login?return=/oauth2/authorize?client_id=payroll` is served and no client is `payroll`, or `/login?return=/oauth2/authorize?client_id=jellyfin&redirect_uri=https://evil.example/cb` is served
- **THEN** the page shows no band, and the second page still shows jellyfin's theme

#### Scenario: Later pages of the flow
- **WHEN** alice signs in from jellyfin's validated request and is sent to `/login/mfa`, bob is sent to `/login/code` or `/login/password-new` from it, or carol's session is stepped up at `/login/mfa?return=` that request
- **THEN** that page shows the band for `Jellyfin`, read as "Signing in to Jellyfin"

#### Scenario: Sign-up pages
- **WHEN** nina opens `/signup` with jellyfin's validated request as return target, and later the link of the sign-up message she requested there
- **THEN** both pages show the band for `Jellyfin`, read as "Creating an account for Jellyfin"

#### Scenario: Pages without a band
- **WHEN** `/login` without a return target, `/login?return=/profile/`, or the sign-out confirmation for jellyfin is served
- **THEN** the page shows no band

#### Scenario: Built-in admin client
- **WHEN** `IDP_ADMIN_URL` is set and the admin app's sign-in serves `/login?return=/oauth2/authorize?client_id=idp-admin&redirect_uri=…/admin/login/callback…`
- **THEN** the page shows no band

#### Scenario: Client changed during the flow
- **WHEN** jellyfin's redirect URI is removed while alice is on the second-factor page and she submits a wrong code
- **THEN** the page served again shows no band

#### Scenario: Band beside a themed page
- **WHEN** jellyfin's theme has a logo and an accent, jellyfin has an uploaded logo, and jellyfin's sign-in page is served
- **THEN** the header shows the theme's logo, the band shows `/client-logos/{id}?v=…` on the page's own origin with its name not drawn in the accent, and the Content-Security-Policy is the one of the same page without a band

#### Scenario: Name escaped and cut
- **WHEN** a client is named `<b>Wiki</b>` followed by 110 more characters and its sign-in page is served
- **THEN** the band shows the characters `<b>Wiki</b>` literally on one line ending in an ellipsis, and the full name is in the page's text

#### Scenario: Consent pages
- **WHEN** the consent page for jellyfin's validated request is served, and its post is answered with the 403 page because the gate now refuses
- **THEN** both pages show the band for `Jellyfin`, read as "Signing in to Jellyfin"

#### Scenario: Device sign-in
- **WHEN** alice enters a right user code of `kubectl`, named `kubectl`, and is sent to `/login?return=/device/confirm?id=…`, then to `/login/mfa`, then to the confirmation page
- **THEN** each of these pages shows the band for `kubectl`, read as "Signing in to kubectl"

#### Scenario: Device code page
- **WHEN** `/device` is served, with or without `user_code`
- **THEN** the page shows no band

### Requirement: Mail code
A mail code SHALL be eight random characters, lower-case letters and digits without `0`, `1`, `i`, `l`
and `o`, the first a letter, written as two groups of four joined by a dash (`kp7m-x2ae`). It SHALL be
mailed to the user's address and stored only as an HMAC under a key derived from the key encryption
key, bound to the flow that asked for it, its purpose, the user and the address. It SHALL be valid for
10 minutes, only for that flow and its purpose (`sign-in`, `confirm` or `second-factor`, never one in
place of another), only while the user is active, the address is the one it was sent to and the user's
credential stamp is unchanged. A flow SHALL hold at most one code: a new one replaces it. A correct code
SHALL be accepted once, parallel posts included, and SHALL mark the address verified.
An entry SHALL be compared without case, white space and dashes. An entry starting with a digit SHALL
be refused as wrong without being counted or compared. Every other entry SHALL be counted before the
code is compared; at most five entries SHALL ever be compared, parallel ones included, and the fifth
wrong entry SHALL end the flow's code. A change of the user's address, a password write and the ending
of the user's sessions SHALL end the user's codes.
Sends SHALL be capped: `sign-in` codes at one a minute and five a day per user and client address,
twenty a day per user and ten an hour per client address; `confirm` and `second-factor` codes each at
one per 30 seconds and thirty a day per user. A capped send SHALL send nothing and leave the response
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

#### Scenario: Parallel wrong entries
- **WHEN** fifteen wrong codes for carl's flow are posted at once from fifteen addresses
- **THEN** at most five are compared and carl's code is ended

#### Scenario: Typed any way
- **WHEN** carl's code is `kp7m-x2ae` and he posts `KP7M X2AE`
- **THEN** the code is accepted

#### Scenario: Authenticator code by mistake
- **WHEN** carl posts `123456` for his mail code five times, then his correct code
- **THEN** the five entries are refused without being counted, and the correct code is accepted

### Requirement: Code step
`/login/code` SHALL be the same page, but for the name on its chip, whatever asked for the code and
whether or not an account has the name: it SHALL say "Check your email", without naming the address and
without saying why the code is asked or how long it is valid. It SHALL take the code in two fields of
four characters joined by a dash, both posted as `code` and joined by the server, the first also taking
a whole code; its script SHALL spread a pasted or autofilled code over both fields and drop a digit typed
first. It SHALL offer sending a new code and a way back to `/login`: the flow's name as the chip of the
sign-in page wording where the flow holds a name, and "Cancel" otherwise. It SHALL work without scripts.
An empty code SHALL be answered with 401 and not counted. A code starting with a digit SHALL be answered
with 401, not counted, and an error saying that the code from the mail starts with a letter. A wrong
code SHALL be answered with 401, no session and an error saying that a code is valid for 10 minutes.
A correct `sign-in` code SHALL continue with the second-factor step for a user with a second factor and
otherwise with the new-password step. A correct `confirm` code SHALL continue with the enrolment step
where it applies, else complete the sign-in with the methods and factor kinds of the flow's earlier
steps. A correct `second-factor` code SHALL add the kind `mail` and the method `mail` and complete the
sign-in; it SHALL be refused, and the flow ended, while the effective requirement of the flow's return
target does not accept the mail fallback.
Sending a new code SHALL answer with the same page and notice whether or not a mail went out; beyond 30
requests a minute from one client address it SHALL start nothing.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

#### Scenario: Mail fallback switched off meanwhile
- **WHEN** carl was mailed a `second-factor` code, `mail_fallback` is switched off, and carl posts the code
- **THEN** no session is created and he is sent to `/login`

#### Scenario: Same page whatever asked for the code
- **WHEN** "Forgot your password?" is pressed for `alice` and for a name no account has, and carl is mailed a `sign-in` code
- **THEN** the three code pages say "Check your email" with no sentence under it, and differ only in the name on the chip

#### Scenario: Wrong code
- **WHEN** carl posts a wrong code to `/login/code`
- **THEN** the response is 401 and the page says "That code was not accepted. A code is valid for 10 minutes.", the code field marked invalid

#### Scenario: Authenticator code on the code page
- **WHEN** carl posts `123456` to `/login/code`
- **THEN** the response is 401 and the page says "That looks like a code from an authenticator app. The code from the mail starts with a letter."

#### Scenario: Whole code in the first field
- **WHEN** carl, without scripts, types his whole code `kp7m-x2ae` into the first field and leaves the second empty
- **THEN** the code is accepted

#### Scenario: New code notice
- **WHEN** carl asks for a new code, whether or not a mail goes out
- **THEN** the page says "If we can reach your address, a new code is on its way. Use the newest one."

### Requirement: Email verification by code
A user's address SHALL become verified only through a sign-up link or a correct mail code. A sign-in
completed for a user whose address is not verified SHALL create no session, mail a `confirm` code and
continue with the code step. For a flow begun by a passkey alone, the `confirm` code SHALL be accepted
only while passkeys may sign in on their own, decided before the code is used; otherwise the flow SHALL
end.

#### Scenario: Verified by the code
- **WHEN** no second factor is required and bob, whose email is not verified and who holds no second factor, posts his password and then the `confirm` code
- **THEN** his email is verified and a session with the methods `pwd` is created

#### Scenario: Passkey alone switched off
- **WHEN** carl signed in with his passkey alone, `passkey_first_factor` is then switched off, and he posts the `confirm` code
- **THEN** no session is created, the code stays unused and his email stays unverified

### Requirement: Code window
A user's unverified address SHALL be able to receive `sign-in` codes, while the account has no password,
for 7 days after an administrator created the user, changed the user's email or sent the user a sign-in.

#### Scenario: Window opened by Send sign-in
- **WHEN** carl was created ten days ago, his address unverified, and an administrator sends him a sign-in
- **THEN** posting `carl` alone to `/login` mails him a `sign-in` code


### Requirement: Credential changes end other sign-ins
A credential change SHALL be any of: a password chosen, or a factor added or replaced, in the sign-in
flow; a factor removed or a set of recovery codes issued in My profile; an administrator's deletion of
a password or removal of second factors. A credential change SHALL:
- end the user's sessions, those of the same browser for other applications included;
- end the user's remembered sign-ins, except the one the browser making the change holds;
- revoke every grant of the user made with `offline_access`;
- end the user's mail codes;
- forget the user's known networks, except the network the change is made from;
- mail the user that the sign-in settings changed, naming no secret.

The session making the change, or the session the sign-in makes, SHALL stay, and so SHALL that
browser's remembered sign-in. An administrator's change SHALL keep no session, no remembered sign-in
and no known network of the user. A removal that removes nothing SHALL end nothing and mail nothing.

#### Scenario: Forgot ends other sessions
- **WHEN** alice, signed in on her laptop and with `offline_access` in `wiki`, chooses a new password after "Forgot your password?" on her phone
- **THEN** the laptop's session ends, `wiki`'s next refresh is refused with `invalid_grant`, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Administrator deletes the password
- **WHEN** carol deletes the password of alice, who is signed in on her laptop
- **THEN** the laptop's session ends and alice is mailed that her sign-in settings changed

#### Scenario: Factor added ends other sessions
- **WHEN** alice, signed in on her laptop, adds a passkey in a sign-in on her phone
- **THEN** the laptop's session ends, the phone holds a session, and alice is mailed that her sign-in settings changed

#### Scenario: Removal in My profile
- **WHEN** alice, signed in on her laptop, removes her authenticator app in My profile on her phone with a recent proof
- **THEN** the laptop's session ends, the phone's session stays, and alice is mailed that her sign-in settings changed

#### Scenario: Same browser, other application
- **WHEN** alice, whose browser holds sessions for My profile and for the admin app, removes a passkey in My profile with a recent proof
- **THEN** her session for My profile stays, and her session for the admin app and the admin session made from it have ended

#### Scenario: New recovery codes
- **WHEN** alice, signed in on her laptop, issues a new set of recovery codes in My profile on her phone with a recent proof
- **THEN** the laptop's session ends, the phone's session stays, and alice is mailed that her sign-in settings changed

#### Scenario: Other browsers forget
- **WHEN** alice is remembered on her laptop and on her phone, and chooses a new password after "Forgot your password?" on her phone
- **THEN** her laptop's remembered sign-in has ended and her phone's is still valid

#### Scenario: Administrator's change forgets everywhere
- **WHEN** carol removes the second factors of alice, who is remembered on her laptop
- **THEN** alice's remembered sign-in on her laptop has ended

#### Scenario: Known networks forgotten
- **WHEN** alice knows her home and office networks and removes her authenticator app in My profile from home
- **THEN** her home network is still known and her office network is not

#### Scenario: Administrator's change forgets every network
- **WHEN** carol deletes the password of alice, who knows two networks
- **THEN** alice knows no network

### Requirement: Enrolment step
A sign-in SHALL add a second factor, after the first factor, the held factor the second-factor step
asked and a password the flow asks for, and before its session, where the flow's factor kinds do not
meet the effective requirement of its return target and no recent mail code counts in its place. The
step SHALL offer a choice among the requirement's methods of an authenticator app and a passkey, the
passkey with user verification where the requirement asks it. While the requirement accepts the mail
fallback and the user holds no factor that counts for it, the step SHALL also offer "Email me a code
instead", which mails a `second-factor` code and completes the sign-in with it.

A sign-in SHALL also add what an enrolment link names while that method is among the server's
`second_factor_methods`, `second-factor` offering the same choices as a requirement that asks a second
factor. After a recovery code it SHALL offer a replacement among the requirement's methods, which the
user MAY decline when the requirement is met. A password SHALL be added first where an enrolment link
names it, or where the user has none and the user has no passkey or the return target's requirement
accepts no passkey alone.

Nothing SHALL be enrolled before every earlier step passed. The choices SHALL be posted, never followed
by a link. A new authenticator SHALL replace the user's TOTP secret; the flow SHALL never remove a
passkey. The step's page title and heading SHALL both name what it adds in plain words ("Set up
two-step sign-in", "Add a passkey"). Declining an optional replacement ("Skip, sign me in") and ending
the sign-in ("Stop signing in") SHALL be labelled apart.

Adding a factor SHALL create the session with the factor's kind added, recording the factor as proved.
The user's first second factor SHALL issue a set of recovery codes, shown once after it. While
`passkey_first_factor` is on, a passkey added without user verification SHALL be followed by the
advice to give the key a PIN to sign in with it alone. A sign-in whose flow does not meet the
requirement and has nothing to offer SHALL create no session and SHALL show a short page saying that
this account cannot sign in to the application, with a way back to `/login`.

#### Scenario: Second factor required
- **WHEN** a second factor is required with `second_factor_methods` `[totp, passkey]`, and alice, who has only a password and a verified address, signs in for crm and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey, creates no session before one is added, and after her authenticator's code creates a session of `password totp` and shows ten recovery codes

#### Scenario: Required by the application only
- **WHEN** no second factor is required by the server, GitLab has `require_second_factor` on, and bob, who has only a password and a verified address, signs in for GitLab and passes the confirm code
- **THEN** the sign-in offers an authenticator app or a passkey before any session, and the same sign-in for wiki would have created a session of `password`

#### Scenario: Only a passkey counts
- **WHEN** a second factor is required with `second_factor_methods` `[passkey]`, and bob, who has a password and a TOTP secret, signs in for crm with both
- **THEN** the enrolment page is headed "Add a passkey" and offers only adding one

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
Unless the flow accepted a mail code within the last 5 minutes, a sign-in SHALL require a correct
`confirm` code:
- before its enrolment step, when the address is not verified;
- before its enrolment step, when a user who proved only a password is about to add a first second
  factor;
- after a recovery code, before its session, its password write or its enrolment step, whatever the
  sign-in adds.

Where "Email me a code instead" is among the choices, the `confirm` code for a first second factor
after a password alone SHALL be sent only once the user chooses an authenticator app or a passkey.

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
sign-in page and change nothing. While the browser holds a session for the return target's
application, the page SHALL show that session's user's name as the chip of the sign-in page wording,
leading where "Cancel" leads, in place of the name field. In place of the sign-in page's heading,
message and sign-up link, its heading SHALL say what the link is for ("Change your password", "Confirm
it's you", …), with no sentence under it.

Its form SHALL start a sign-in that asks the first factor and one held factor as always, then adds what
the link names where its method is among the server's `second_factor_methods`, then makes the session
for the return target's application as a sign-in does. `proof` ("Confirm it's you") SHALL add nothing
beyond what the sign-in itself requires: the session records the held factor proved or, after a
recovery code, the time of the `confirm` code that followed it.

With a session for the return target's application, only that session's user SHALL complete the flow:
another user's correct password or passkey SHALL be refused as a wrong one. A session for another
application SHALL neither lock the flow nor be changed by it.

#### Scenario: Change password
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` and posts her password and new password
- **THEN** her password is replaced, recorded with `{"via":"enrol"}`, and the response redirects to `/profile/security` under a new browser token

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
- **THEN** nothing is enrolled, and the response redirects to `/profile/security`, her session for My profile recording the code as proved

#### Scenario: Says what it is for
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security` while sign-up is open and a theme sets a heading and a message
- **THEN** the page is headed "Change your password" with no sentence under it, shows alice's chip read as "Cancel, alice", and has neither the theme's heading and message nor "Create account"

#### Scenario: Session of another application
- **WHEN** alice's browser holds only her session for wiki and opens `/login?enrol=password&return=/profile/security`
- **THEN** the page shows the name field, not alice's chip

### Requirement: Page top bar
Every server-rendered page SHALL begin with a top bar across the window's full width, drawn to the same
written values as the profile and admin apps' top bar: height, padding, bottom border, opaque
background, no shadow. Its left SHALL hold the brand the theming capability defines, linking to `/`.

Its right SHALL hold an account menu when a page of the sign-in flow is rendered for a browser holding
a valid session for the page's application (that of its return target, or that of the client of the
request a consent form carries), or for the session the response makes. The account menu SHALL be the
user's avatar, or else their initials, and display name as one control that opens, without script, a
menu offering "My profile" (`/profile/`) and "Sign out" (`/logout`, carrying the page's return target
when it has one). Otherwise, and on the attributions page, the top bar SHALL hold no account menu.

The card SHALL stay below the bar, the client band inside the card; on a narrow window the card SHALL
start directly below the bar.

#### Scenario: Signed out
- **WHEN** `/login` is served to a request without a session
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Signed in
- **WHEN** alice, signed in to My profile, opens `/logout`
- **THEN** the top bar's right holds her avatar or initials and display name, opening a menu with "My profile" and "Sign out"

#### Scenario: Signed in to another application only
- **WHEN** alice's browser holds only a session for wiki and opens `/login?return=/profile/`
- **THEN** the top bar holds the brand and no account menu

#### Scenario: Session started by the page's response
- **WHEN** bob completes his first authenticator in a sign-in and is shown his recovery codes
- **THEN** that page carries the account menu

#### Scenario: Phone
- **WHEN** `/login` is shown 390 pixels wide
- **THEN** the card starts directly below the top bar, not centred in the window

#### Scenario: Page answering the consent form
- **WHEN** alice, holding a session for `notes`, chooses Allow on the consent page and the post is answered with the consent page again
- **THEN** that page's top bar holds her account menu, its "Sign out" carrying `notes`'s request as return target

### Requirement: Recent mail code counts
A correct `sign-in` or `confirm` code accepted in the flow SHALL count as the second factor `mail`, for
5 minutes after it was accepted, where the enrolment step would offer "Email me a code instead"
because the flow's factor kinds do not meet the effective requirement of its return target. It SHALL
count only while the user has chosen no factor to add, the flow follows no enrolment link other than
"Confirm it's you", and no recovery code was used in it. The sign-in SHALL then add the kind `mail` and
the method `mail` and complete without the enrolment step and without mailing a `second-factor` code.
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

### Requirement: Sign-in page wording
The server-rendered sign-in, sign-up and notice pages SHALL say what is asked or shown by what they
show: one heading, the controls of one question, and no explanatory sentence under the heading. The
only exception SHALL be one short sentence for what the page cannot show (that only a passkey is
accepted where a held factor is left out, what an application requires of a signed-in user). Further
detail SHALL be given only in the page's error or notice, or in an accessible name where assistive
technology needs words the eye does not. Every icon SHALL be hidden from assistive technology beside
visible words, or carry an accessible name of its own.

A page that continues a flow for a known name SHALL show that name at the top of the card as a chip: a
link holding the name's initial and the name, leading where the page's way back leads, which it
replaces. The chip SHALL be named to assistive technology by "Not" and the name, or by "Cancel" and the
name where the way back leaves for the return target (an enrolment link of a signed-in user). A chip
without a name SHALL read "Back".

The primary action SHALL be the full-width button under the input. A code field SHALL be as wide as
that button and show a faint example of its format as its placeholder. An authenticator code SHALL be
taken in six boxes of one digit, falling back to one field without script. The account choice and the
consent page, which have no input, SHALL instead follow "Account choice on the sign-in page" and
"Consent page".

The second-factor page SHALL show, beside its heading "Confirm it's you", a decorative mark naming the
proof it asks for: a phone for the authenticator app's code, a fingerprint where it asks only for a
passkey, a shield for a recovery code or when no factor is accepted.

#### Scenario: Name as a chip
- **WHEN** the password page is served for `alice` with the return target `/profile/`
- **THEN** the card begins with a link to `/login?return=%2Fprofile%2F` showing `A` and `alice`, read as "Not alice?", and the page has no other link back to `/login`

#### Scenario: Locked name
- **WHEN** alice, signed in, opens `/login?enrol=totp&return=/profile/security`
- **THEN** the chip shows `alice`, leads to `/profile/security` and is read as "Cancel, alice"

#### Scenario: Locked name on later pages
- **WHEN** alice, signed in and holding a TOTP secret, follows `/login?enrol=password&return=/profile/security` and reaches `/login/mfa` after her password, or bob, signed in with his password alone and holding no second factor, follows `/login?enrol=totp&return=/profile/security` and reaches `/login/code` for the confirm code
- **THEN** that page's chip leads to `/profile/security` and is read as "Cancel, alice" or "Cancel, bob"

#### Scenario: Name not held
- **WHEN** the password page is served for a name over its maximum, held as an empty name
- **THEN** its chip shows "Back" and no initial, and leads to `/login`

#### Scenario: No explanation under the heading
- **WHEN** the authenticator app's set-up page is served
- **THEN** it shows the heading "Add an authenticator app", the QR code, the key behind "Can't scan? Show the key" and the field "Code from your authenticator app", and no sentence under the heading

#### Scenario: Detail in the error
- **WHEN** a wrong code is posted to `/login/code`
- **THEN** the error, not the page before it, says that a code is valid for 10 minutes

#### Scenario: Decorative icons
- **WHEN** the code page is served
- **THEN** its envelope icon is hidden from assistive technology, and the code fields are named "Code, 8 characters" as a group, and "First 4 characters" and "Last 4 characters" each

#### Scenario: Code placeholders
- **WHEN** the code page and the authenticator app's code page are served
- **THEN** the mail code's fields show `ab2c` and `d3ef`, and the authenticator code's field `123456`, as faint placeholders

#### Scenario: Authenticator code in six boxes
- **WHEN** `/login/mfa` asks alice for her authenticator code in a browser running the page's script
- **THEN** the code is taken in six boxes of one digit, named "Code from your authenticator app, 6 digits" as a group and "Digit 1 of 6" to "Digit 6 of 6" each, showing `1` to `6` as faint placeholders, and `482913` pasted into any box fills all six and is posted as `code`

#### Scenario: Authenticator code without script
- **WHEN** `/login/enrol/totp` is served to a browser without script
- **THEN** the code is taken in one field named `code`

#### Scenario: Refused by an application
- **WHEN** bob, signed in for wiki, is refused by wiki's client gate
- **THEN** the 403 page shows a no-entry sign hidden from assistive technology, bob's avatar or initials with his display name and username, "No access to Team wiki" and "Sign out", and no further sentence

#### Scenario: Account choice in few words
- **WHEN** the account choice is served for Harbor's request with alice's card, under a theme that sets a message
- **THEN** the page shows its heading, the card with its ×, the card "Another account", and no input, no full-width button, no message and no other sentence

#### Scenario: Consent in few words
- **WHEN** the consent page is served for Notes's request for `openid email`
- **THEN** it shows no visible heading, no sentence, the row Email, and Deny and Allow side by side, Allow filled

#### Scenario: Proof mark on the second-factor page
- **WHEN** `/login/mfa` is served to alice, holding an authenticator app, and to bob, holding only passkeys
- **THEN** alice's heading has a phone beside it and bob's a fingerprint, each hidden from assistive technology

### Requirement: Remember me
`/login`, `/login/password` and `/login/password-new` SHALL offer a checkbox "Remember me", unticked
unless the pending sign-in flow holds the choice; the pages of an enrolment link's flow SHALL NOT offer
it. The box SHALL be rendered hidden and shown only by the page's script where it can hold a browser
key; otherwise the page SHALL say nothing about it. Every form of these pages that starts or completes
a sign-in, the passkey sign-in included, SHALL carry the choice and, once the browser key is ready, the
browser's public key and the device value.

The idp SHALL accept a posted public key only when it decodes to at most 91 bytes forming an SPKI
encoding of a point on P-256, decided before it enters the flow, and SHALL otherwise treat the post as
carrying no key. It SHALL accept a posted device value only when it is 43 base64url characters
decoding to 32 bytes. The pending sign-in flow SHALL keep, until the sign-in completes, the choice last
posted, the last accepted key and the device value posted beside that key; a post with the choice and
no key SHALL keep the key and device value the flow holds.

A sign-in completed with the choice, a key and a device value SHALL, in the transaction that makes its
session, end the browser's remembered sign-in, whoever's, and make the browser's remembered sign-in
from that session, without the factor kind `mail` and the method `mail`, holding that key and the
device value's keyed hash. When the user then holds more than 20 remembered sign-ins, the least
recently used SHALL end. Any other completed sign-in SHALL make its session alone and SHALL leave the
browser's remembered sign-in, whoever's, as it is. A sign-in that makes no session SHALL make no
remembered sign-in.

#### Scenario: Off by default
- **WHEN** `/login` is served to a browser that holds no pending sign-in flow
- **THEN** it carries "Remember me" unticked and hidden until the page's script shows it

#### Scenario: Remembered
- **WHEN** alice ticks "Remember me" on `/login/password` for wiki and posts her password and then her authenticator's code
- **THEN** her browser holds a session for wiki and a remembered sign-in of alice with the factors `password totp`, and the response sets `__Host-idp_remember` for 30 days

#### Scenario: Not ticked
- **WHEN** bob signs in for wiki without ticking "Remember me"
- **THEN** his browser holds a session for wiki, no remembered sign-in is made, and no `__Host-idp_remember` cookie is set

#### Scenario: Another user's remembered sign-in replaced
- **WHEN** bob is remembered in a browser and alice signs in there with "Remember me" ticked
- **THEN** bob's remembered sign-in has ended and the browser's remembered sign-in is alice's

#### Scenario: Another user's remembered sign-in kept
- **WHEN** bob is remembered in a browser and alice signs in there without ticking "Remember me"
- **THEN** bob's remembered sign-in is still valid, and bob's sessions in that browser have ended

#### Scenario: Choice carried through the flow
- **WHEN** a second factor is required, and carl, who has no password, ticks "Remember me" on `/login`, posts his name, enters the `sign-in` code, chooses a password and adds an authenticator app
- **THEN** the session made at the end and a remembered sign-in of `password totp` are made together

#### Scenario: Key kept from an earlier page
- **WHEN** alice ticks "Remember me" on `/login` with her browser's key and device value, and the password page posts the choice before its script has a key ready
- **THEN** the flow keeps the key and device value posted on `/login`, and her completed sign-in makes a remembered sign-in

#### Scenario: Mail fallback not remembered
- **WHEN** GitLab requires a second factor, `mail_fallback` is on, and carl, who holds no second factor, signs in for GitLab with "Remember me" ticked and passes with "Email me a code instead"
- **THEN** his session for GitLab has the factors `password mail`, and his remembered sign-in the factors `password` and the methods `pwd`

#### Scenario: Browser that cannot hold a key
- **WHEN** `/login` is served to a browser without scripts, or whose script finds no WebCrypto or no IndexedDB
- **THEN** no "Remember me" is shown, no sentence stands in its place, and a sign-in from that page makes no remembered sign-in

#### Scenario: Not on an enrolment link
- **WHEN** alice, signed in, opens `/login?enrol=password&return=/profile/security`
- **THEN** the page carries no "Remember me"

#### Scenario: Key not valid
- **WHEN** alice posts her correct password with "Remember me" ticked and a public key on the curve P-384, or one of 4 000 bytes
- **THEN** the key is not stored in the flow, her session is made and no remembered sign-in is made

#### Scenario: No device value
- **WHEN** alice posts her correct password with "Remember me" ticked, a valid key and an empty device value, or one of 12 characters
- **THEN** her session is made and no remembered sign-in is made

#### Scenario: Twenty-first browser
- **WHEN** alice holds 20 remembered sign-ins and signs in with "Remember me" in a 21st browser
- **THEN** her least recently used remembered sign-in has ended and she holds 20

### Requirement: Remembered sign-in
A browser SHALL hold at most one remembered sign-in, named by a cookie `__Host-idp_remember` (host-only,
`Path=/`, Secure, HttpOnly, SameSite=Lax) that holds the remembered sign-in's id sealed under the key
encryption key and lasts 30 days. Whenever the remembered sign-in is resumed, the same value SHALL be
sent again with a new lifetime of 30 days. The cookie SHALL NOT sign anyone in by itself: a remembered
sign-in SHALL be used only through a resume signed by the key it was made with.

A remembered sign-in SHALL record its user; the methods, factor kinds, authentication time and proof
time of the sign-in that made it; the factor kinds upgrades add; the browser's public key; the device
value's keyed hash (HMAC-SHA-256 under the key encryption key's purpose `idp/remember-device` of the
remembered sign-in's id and the device value, never the value); when it was made and last resumed;
and the client address and user agent of its last use.

It SHALL be valid while its user is active and not expired. It SHALL end:
- 30 days after it was made or last resumed, with no maximum age;
- when its user is no longer active or is deleted;
- when it was made by a passkey alone, at the moment passkeys may no longer sign in on their own;
- when it is forgotten;
- when a resume's signature, device check or network check fails;
- when a sign-in with "Remember me" in its browser replaces it, or the user's cap of 20 drops it;
- under the rules on credential changes.

An ended remembered sign-in SHALL NOT become valid again. A remembered sign-in SHALL be resumable only
while it is valid and its user's email is verified. A cookie that names no valid remembered sign-in
SHALL be cleared by a page that reads it and SHALL otherwise be ignored. The periodic purge SHALL
delete ended remembered sign-ins, those of expired users, and expired challenges.

#### Scenario: Cookie alone
- **WHEN** alice's `__Host-idp_remember` cookie is copied into a browser that does not hold her browser key, and that browser requests an authorization for wiki
- **THEN** no session is made for alice in that browser

#### Scenario: Sliding expiry
- **WHEN** alice was remembered 25 days ago and resumes for wiki today, and then does not use the browser for 31 days
- **THEN** her remembered sign-in was valid 30 days after today's resume and has ended after them, and her next request for wiki gets the sign-in page without her card

#### Scenario: Same cookie value renewed
- **WHEN** alice's remembered sign-in is resumed
- **THEN** the response sends `__Host-idp_remember` with the value it had and a lifetime of 30 days

#### Scenario: No maximum age
- **WHEN** alice was remembered two months ago with her password and authenticator code and has resumed at least every 10 days since from her home network
- **THEN** her remembered sign-in is valid and still records the authentication time of two months ago

#### Scenario: User disabled and re-enabled
- **WHEN** alice is remembered, her account is disabled and then re-enabled
- **THEN** her remembered sign-in has ended and her next request for wiki gets the sign-in page without her card

#### Scenario: User expired
- **WHEN** alice is remembered and her account's expiry passes
- **THEN** her remembered sign-in is not valid, and the purge deletes it

#### Scenario: Forged cookie
- **WHEN** a request carries a `__Host-idp_remember` cookie holding a remembered sign-in's id that the idp did not seal
- **THEN** it is treated as no remembered sign-in and the page that reads it clears it

#### Scenario: Stolen database
- **WHEN** the `remembered_sign_ins` table is read
- **THEN** no column holds a value accepted as a remembered cookie, a private key or a device value, and two remembered sign-ins made on the same machine hold different device hashes

#### Scenario: Passkey alone switched off
- **WHEN** erin was remembered after signing in with her passkey alone, and `passkey_first_factor` is switched off
- **THEN** her remembered sign-in has ended, and alice's, made with her password, is still valid

#### Scenario: Email no longer verified
- **WHEN** alice is remembered and an administrator changes her email, which is then unverified
- **THEN** her remembered sign-in is not resumed, and choosing her card leads to the password page with her name

### Requirement: Resuming a remembered sign-in
`GET /login` with a return target SHALL redirect to `/login/resume` with that target, in place of the
sign-in page, only when all of these hold:
- the request carries neither `prompt=login`, nor `enrol`, nor `noresume=1`;
- the remembered cookie names a resumable remembered sign-in;
- the target's application is not the admin app;
- the target does not ask for the account under the `oidc` account choice for authorization;
- the browser holds no valid session of another user and no valid session, whoever's, for the target's
  application;
- judged as a session for the target, the remembered sign-in would not force a sign-in under the
  `oidc` capability (the target's `max_age`, a passkey alone its requirement refuses) and, where the
  target is My profile, its factor kinds meet the server's sign-in setting;
- the client address's resume count is not exhausted.

`GET /login/resume` SHALL apply the same conditions, redirecting to `/login` with the target and
`noresume=1` where one fails, except that, for a target that does not ask for the account, a valid
session of the remembered user for the target's application SHALL redirect to `/login/mfa` with the
target. The card's Continue (`POST /login/continue`) SHALL start a resume by the user's choice: it
SHALL apply none of the conditions on another user's session, the admin app, the account choice and
the resume count, and SHALL apply the others. Where a resume is started for a remembered sign-in that
is valid but not resumable, or whose factor kinds do not meet the server's sign-in setting for My
profile, the idp SHALL start a pending sign-in flow for its user's username and the target and
redirect to `/login/password`; where the remembered sign-in would force a sign-in, to `/login` with
`prompt=login` and the target.

A resume started SHALL issue a challenge of 256 random bits, stored only as its hash, bound to the
remembered sign-in and to the target, valid for 2 minutes and usable once; at most five SHALL be open
for one remembered sign-in, a further one replacing the oldest. It SHALL serve a page showing the
remembered account and a visible "Continue" button that posts the challenge without a signature. The
page's script SHALL hide the button when it starts, sign the challenge with the browser key and post
it with the device value without any action of the user; on a page served again after a stale
challenge it SHALL sign and post only when the button is pressed.

`POST /login/resume` SHALL take its return target under the return target rules before anything else.
It SHALL be counted per client address on a count of its own, apart from every other count: at most 60
SHALL be admitted in a minute, counted from the first, and a further one SHALL be refused with 429
until that minute has passed. Then:
- a challenge that is unknown, expired, used, or bound to another remembered sign-in or another target
  SHALL change nothing and redirect to `GET /login/resume` with the target, marked as served again
  after a stale challenge; any other challenge SHALL be used up before the signature is looked at;
- without a signature, the remembered sign-in SHALL be kept with nothing recorded of it, and a pending
  sign-in flow SHALL be started for the remembered user's username and the target, redirecting to
  `/login/password`;
- a signature of `nokey`, or one that does not verify, SHALL end the remembered sign-in, clear its
  cookie, and start that flow in the same way, without looking at the device value;
- after a signature that verifies, the posted device value SHALL match the remembered sign-in's keyed
  hash, compared in constant time, and the client address's network SHALL be one of the user's known
  networks. On a mismatch (the device value missing, malformed or different, or the network not
  known) the idp SHALL end the remembered sign-in, clear its cookie, mail the user once that the
  browser no longer remembers them, and start that flow in the same way.

The mismatch mail SHALL name the browser and system of the remembered sign-in's last use, when it was
made and when the mismatch happened, and SHALL advise changing the password or asking an administrator
to end the sign-ins; it SHALL NOT contain a device value, a hash or the client address. The device
value SHALL NOT be logged, recorded in an audit event or mailed.

A signature that verifies and passes both checks SHALL, where the browser holds a valid session of the
remembered user for the target's application, leave it unchanged and redirect to `/login/mfa` with the
target. Otherwise it SHALL make the browser's session for the target's application as a completed
sign-in does, with the remembered user, methods, factor kinds and authentication time and without a
proof time; move the remembered sign-in's end to 30 days later; record this use; renew its cookie; and
redirect to the target. A remembered sign-in no longer valid at that moment SHALL make nothing and
redirect to `/login` with the target and `noresume=1`.

#### Scenario: Silent resume
- **WHEN** alice was remembered on Saturday with her password and authenticator code, starts her browser on Monday and opens wiki, whose requirement her factors meet
- **THEN** the authorization request redirects to `/login` with wiki's request as return target, which redirects to `/login/resume`, whose script posts the signature without her doing anything; her browser then holds a session for wiki with the factors `password totp` and Saturday's authentication time, and the authorization request issues a code

#### Scenario: Each application once
- **WHEN** alice, resumed for wiki, then opens Grafana
- **THEN** Grafana's authorization request is resumed the same way once, and later requests of wiki and Grafana issue codes without passing `/login`

#### Scenario: Copied cookie
- **WHEN** a browser carrying alice's remembered cookie but another browser key posts its signature for a valid challenge
- **THEN** no session is made, alice's remembered sign-in has ended, the response clears the remembered cookie and redirects to `/login/password`, whose chip shows `alice`, and alice is not mailed

#### Scenario: Copied profile on another machine
- **WHEN** a copy of alice's browser profile, key included, resumes on a machine with another graphics card and posts a valid signature
- **THEN** no session is made, alice's remembered sign-in has ended, the response clears the remembered cookie and redirects to `/login/password` for `alice`, and alice is mailed that the browser no longer remembers her

#### Scenario: Unknown network
- **WHEN** alice's laptop, remembered at home, resumes from a café she has not signed in from within 14 days
- **THEN** her remembered sign-in has ended, she is mailed, and after signing in there with "Remember me" ticked she resumes from both home and the café

#### Scenario: Natural change
- **WHEN** alice's remembered laptop resumes after she travelled to New York and its time zone changed
- **THEN** her remembered sign-in has ended, she is mailed once, and her next request gets the password page with her name

#### Scenario: Key lost
- **WHEN** alice's browser lost its IndexedDB but kept her remembered cookie, and the resume page posts the signature `nokey`
- **THEN** her remembered sign-in has ended and the response redirects to `/login/password` for `alice`

#### Scenario: Without scripts
- **WHEN** alice's remembered browser has scripts switched off, opens wiki and presses "Continue" on the resume page
- **THEN** the challenge is used up, her remembered sign-in is still valid, no `remember.forget` is recorded, and the response redirects to `/login/password` for `alice`

#### Scenario: Stale challenge
- **WHEN** a challenge already used is posted again with a valid signature
- **THEN** nothing changes, the remembered sign-in is still valid, and the response redirects to `/login/resume` with the posted return target, whose page waits for "Continue" to be pressed

#### Scenario: Challenge for another target
- **WHEN** a challenge issued for wiki's request is posted with My profile as return target
- **THEN** no session is made and the response redirects to `/login/resume` for My profile

#### Scenario: Expired challenge
- **WHEN** a challenge is posted 3 minutes after it was issued
- **THEN** no session is made and the remembered sign-in is still valid

#### Scenario: Foreign return target
- **WHEN** `POST /login/resume` arrives with the return target `//evil.example/` and a valid challenge and signature for `/profile/`
- **THEN** no response of it redirects to `evil.example`

#### Scenario: Session for the application exists
- **WHEN** alice's browser holds her valid session for GitLab, stepped up to `password totp`, and a resume for GitLab is posted with a valid signature for her remembered sign-in of `password`
- **THEN** her session for GitLab is unchanged and the response redirects to `/login/mfa` with GitLab's request

#### Scenario: Another user signed in
- **WHEN** bob is remembered in a browser, alice signed in there to My profile without "Remember me", and opens wiki
- **THEN** wiki's sign-in page shows bob's card and does not resume, and `GET /login/resume` with wiki's request redirects to `/login` with `noresume=1`

#### Scenario: Continue as the remembered user
- **WHEN** alice, on that page, chooses "Continue as bob" and the resume completes
- **THEN** her browser holds bob's session for wiki, and her session for My profile has ended

#### Scenario: Sign-out lands on the card
- **WHEN** alice, remembered, signs out of wiki
- **THEN** her session for wiki has ended, the response redirects to `/login` with `noresume=1` and wiki's request, that page shows her card, and nothing is resumed

#### Scenario: Admin app not resumed by itself
- **WHEN** carol, remembered, enters the admin app in a browser holding no session for it
- **THEN** the sign-in page for the admin app shows her card and does not resume, and her Continue resumes and leads to "Confirm it's you"

#### Scenario: My profile short of the setting
- **WHEN** a second factor is required by the server, bob is remembered with the factors `password`, and opens `/profile/` in a browser holding no session
- **THEN** the sign-in page for My profile shows his card and does not resume, and his Continue leads to `/login/password` for `bob`

#### Scenario: Remembered sign-in older than max_age
- **WHEN** alice's browser holds no session for wiki, her remembered sign-in authenticated three days ago, and wiki's request carries `max_age=86400`
- **THEN** the sign-in page shows her card and does not resume, and her Continue leads to `/login` with `prompt=login`

#### Scenario: No loop with a session short of the requirement
- **WHEN** bob holds a session for My profile short of the server's setting, the self-service API answers 401, and the app sends him to `/login` with its path
- **THEN** that page shows his card and does not resume

#### Scenario: Resume throttled
- **WHEN** a 61st `POST /login/resume` arrives from one client address within a minute of the first
- **THEN** it is refused with 429, and `/login` served to that address within the minute shows the card without resuming

#### Scenario: Not resumed by itself for an application that asks
- **WHEN** alice is remembered, her browser holds no session, and she opens Harbor, which asks every time
- **THEN** the sign-in page for Harbor's request shows the account choice and does not resume, and `GET /login/resume` with that request redirects to `/login` with `noresume=1`

#### Scenario: Own session and an application that asks
- **WHEN** alice is remembered, her browser holds her valid session for Harbor, which asks every time, and `GET /login/resume` is requested with Harbor's request
- **THEN** the response redirects to `/login` with the request and `noresume=1`, not to `/login/mfa`

### Requirement: Remembered account on the sign-in page
`GET /login` SHALL show, while the remembered cookie names a valid remembered sign-in, except with
`prompt=login`, with `other=1` and in an enrolment link's flow, the remembered account as a card, first in
the account choice and otherwise alone. The card SHALL show the user's avatar or else initial, display
name and username, and SHALL be a button posting to `/login/continue` with the page's return target,
named to assistive technology "Continue as" and the username. Beside it SHALL stand an icon button
without visible words, named "Forget", the username and "on this browser", posting to `/login/forget`
with the return target. The page SHALL add no sentence for them.

Outside the account choice the page SHALL show, besides its heading and messages, only the card and a
link "Use a different account" to `/login` with `other=1`, `noresume=1` and the return target: no name
field, no passkey sign-in, no "Remember me", no theme message and no "Create account". `GET /login`
with `other=1` SHALL show the sign-in form without the card and SHALL NOT resume. A failed attempt on
the sign-in form SHALL render the form again without the card.

`POST /login/forget` SHALL end the remembered sign-in its cookie names and every session of that
remembered sign-in's user the browser holds, revoking every grant made in them. It SHALL clear the
remembered cookie and, when the browser then holds no valid session, the session cookie, and SHALL
redirect to `/login` with the return target and `noresume=1`. Without a valid remembered sign-in it
SHALL end nothing and redirect the same way.

#### Scenario: Card
- **WHEN** alice, display name `Alice Smith`, is remembered and `/login?noresume=1` is served with wiki's request as return target
- **THEN** the page shows a card that shows her initial or avatar, `Alice Smith` and `alice`, is a button posting to `/login/continue` with wiki's request, and is read as "Continue as alice", and beside it an × is read as "Forget alice on this browser"

#### Scenario: The card alone
- **WHEN** that page is served
- **THEN** it shows the heading, the card with its ×, and a link "Use a different account" to `/login` with `noresume=1`, `other=1` and wiki's request, and no name field, no passkey button and no "Remember me"

#### Scenario: Use a different account
- **WHEN** alice follows "Use a different account"
- **THEN** the page shows the name field and no card, and a wrong password typed there for `bob` renders the name field again without the card

#### Scenario: Forget
- **WHEN** alice presses × on that page
- **THEN** her remembered sign-in has ended, the remembered cookie is cleared, and the page served next shows the name field and no card

#### Scenario: Forget ends this browser's sessions
- **WHEN** alice, resumed this morning for wiki and Grafana in a shared browser, presses × on the sign-in page
- **THEN** her sessions for wiki and Grafana in that browser have ended, wiki's refresh token from that session is refused, and her remembered sign-in has ended

#### Scenario: Forced sign-in
- **WHEN** alice is remembered and `/login?prompt=login` is served with wiki's request as return target
- **THEN** the page shows the name field and no card

#### Scenario: Nothing remembered
- **WHEN** `/login` is served to a browser without a valid remembered cookie
- **THEN** the page shows no card and no ×

### Requirement: Upgrades reach the remembered sign-in
Each of these SHALL, in a browser whose remembered sign-in is of the same user, add to that remembered
sign-in in the same transaction: a completed step-up, a sign-in that adds a factor, and a completed
"Confirm it's you". It SHALL add the factor kinds and methods the session gained there, except the
kind `mail` and the method `mail`. The remembered sign-in's proof time, authentication time and end SHALL NOT change. No other sign-in
without "Remember me" SHALL change a remembered sign-in.

#### Scenario: Step-up written back
- **WHEN** alice is remembered with the factors `password`, resumes for GitLab, which requires a second factor, and completes the step-up with her authenticator's code
- **THEN** her session for GitLab and her remembered sign-in both have the factors `password totp`, and the remembered authentication time and proof time are unchanged

#### Scenario: Next resume brings it along
- **WHEN** alice then opens crm, which also requires a second factor
- **THEN** the resume for crm makes a session of `password totp` and crm's authorization issues a code without a step-up

#### Scenario: Recent proof stays with its application
- **WHEN** alice proves her authenticator's code at "Confirm it's you" for the admin app, and a minute later is resumed for My profile and removes a passkey
- **THEN** the removal is refused with `proof_required`

#### Scenario: A resumed session holds no proof
- **WHEN** alice signs in to My profile with her password and authenticator code and "Remember me", and a minute later, the browser restarted, is resumed for My profile and removes her authenticator app
- **THEN** the removal is refused with `proof_required`, and her Continue for the admin app leads to "Confirm it's you"

#### Scenario: Mail fallback not written back
- **WHEN** carl is remembered with the factors `password`, resumes for GitLab, which requires a second factor and allows the mail fallback, and passes with "Email me a code instead"
- **THEN** his session for GitLab has the factors `password mail` and his remembered sign-in still `password`

#### Scenario: Another user's remembered sign-in untouched
- **WHEN** bob is remembered in a browser where alice completes a step-up for wiki
- **THEN** bob's remembered sign-in is unchanged

### Requirement: Account choice on the sign-in page
`GET /login` SHALL show the account choice for a return target that asks for the account under the
`oidc` account choice for authorization, without `prompt=login` and outside an enrolment link's flow,
whenever it has an account to offer, in place of the name form, the passkey sign-in, "Remember me", the
sign-up link and the theme's message. The account choice SHALL offer:
- first, the card of the browser's valid remembered sign-in with its ×, under the rules on the
  remembered account on the sign-in page;
- then, when the browser holds a valid session for the target's application whose user is not the
  remembered one, that user's card (the avatar or else initial, display name and username) as a button
  posting to `/login/choose` with the return target, named to assistive technology "Continue as" and
  the username, without ×;
- last, a card "Another account", a link to `/login` with `prompt=login`, `another=1` and the return
  target.

The page SHALL keep its heading and SHALL add no sentence. Without an account to offer it SHALL be the
sign-in page as for any other target. The sign-in page opened with `prompt=login` and `another=1` for a
target that asks SHALL begin with a chip without a name, read "Back", leading to `/login` with the
return target and `noresume=1`.

The idp SHALL add a fresh choice mark to a return target that asks, replacing any it carries, only on
the user's answer:
- `POST /login/continue`, for the remembered user, before it decides where the browser goes: every
  target it leads to, the resume's included, SHALL carry the mark;
- `POST /login/choose`, for the user of the browser's valid session for the target's application,
  redirecting to the target; without such a session it SHALL redirect to `/login` with the target and
  `noresume=1`, adding nothing;
- every completed sign-in and enrolment link, whichever step completes it, for the user signed in.

#### Scenario: Account choice
- **WHEN** Harbor asks every time, the theme has a message, alice, display name `Alice Smith`, is remembered, and `/login` is served with Harbor's request as return target
- **THEN** under Harbor's band the page shows alice's card, read as "Continue as alice", with its ×, read as "Forget alice on this browser", and a card "Another account" linking to `/login` with `prompt=login`, `another=1` and the same return target; it shows no name field, no passkey button, no "Remember me", not the theme's message and no sentence

#### Scenario: Continue as the remembered account
- **WHEN** alice presses her card on that page while her browser holds no session for Harbor
- **THEN** the resume page's return target is Harbor's request with a mark made for alice, her remembered sign-in is resumed for Harbor, and the request issues a code without the account choice

#### Scenario: Continue with a session for the application
- **WHEN** alice is remembered, her browser holds her valid session for Harbor meeting Harbor's requirement, and she presses her card on the account choice
- **THEN** the response leads through `/login/mfa` to Harbor's request with a mark made for alice, which issues a code without a form

#### Scenario: Session card
- **WHEN** Harbor asks every time, nobody is remembered in bob's browser, and it holds bob's valid session for Harbor
- **THEN** Harbor's account choice shows bob's card without ×, posting to `/login/choose`, and "Another account"; pressing the card redirects to Harbor's request with a mark made for bob, which issues a code

#### Scenario: Session card after the session ended
- **WHEN** bob's session for Harbor ends while his card is shown, and he then presses it
- **THEN** the response redirects to `/login` with Harbor's request and `noresume=1`, and the target carries no mark

#### Scenario: Another account
- **WHEN** alice follows "Another account" on Harbor's account choice
- **THEN** the page shows the name field, no card, and at the top a chip read "Back" leading to `/login` with Harbor's request and `noresume=1`, which shows the account choice again

#### Scenario: Another account for this application only
- **WHEN** alice is remembered and holds a session for wiki, follows "Another account" on Harbor's account choice, and signs in as `deploy-bot` without ticking "Remember me"
- **THEN** the sign-in redirects to Harbor's request with a mark made for deploy-bot, which issues a code for deploy-bot; the browser holds deploy-bot's session for Harbor, alice's session for wiki has ended, and alice's remembered sign-in is still valid

#### Scenario: Two accounts offered
- **WHEN** Harbor then sends a new authorization request while deploy-bot's session for Harbor is valid
- **THEN** the account choice shows alice's card with its × first, then deploy-bot's card without ×, then "Another account"

#### Scenario: Another account remembered
- **WHEN** alice is remembered, follows "Another account" on Harbor's account choice, and signs in as `deploy-bot` with "Remember me" ticked
- **THEN** alice's remembered sign-in has ended, deploy-bot's is the browser's, and Harbor's next account choice shows deploy-bot's card alone with its ×

#### Scenario: Forget on the account choice
- **WHEN** alice, remembered and holding sessions for wiki and Harbor, presses × on Harbor's account choice
- **THEN** her remembered sign-in and both sessions have ended, and the page served next for Harbor's request is the sign-in page with the name field and no card

#### Scenario: Nothing to offer
- **WHEN** Harbor asks every time, nobody is remembered in bob's browser, and it holds bob's session for My profile only
- **THEN** `/login` with Harbor's request is the sign-in page with the name field and no chip

#### Scenario: Forced sign-in shows no choice
- **WHEN** alice is remembered and `/login?prompt=login` is served with Harbor's request, without `another=1`
- **THEN** the page shows the name field, no card and no chip

### Requirement: Passkey hand-over
A page that asks the browser for a passkey, in the sign-in flow or in My profile, SHALL show, from the
user's action until the browser answers, a modal panel over the page naming what the browser asks for
("Use your passkey", "Create your passkey"), with a Cancel that aborts the browser's request, as Escape
does. When the browser returns no passkey, the page SHALL say that no passkey was used and keep its
form.

#### Scenario: Sign in with a passkey
- **WHEN** alice presses "Sign in with a passkey" on `/login`
- **THEN** a panel "Use your passkey" covers the page until her browser answers

#### Scenario: Cancelled
- **WHEN** alice presses Cancel on that panel
- **THEN** the browser's request is aborted, the panel closes and the page says that no passkey was used

### Requirement: Language of a user
A user SHALL have an optional language, none unless set as stated here. A completed sign-in, the resume
of a remembered sign-in included and a step-up not, in a browser whose language cookie names an offered
language other than the user's SHALL record that language as the user's, in the transaction that makes
the session, leaving the user's update time unchanged and recording no audit event. Neither
`ui_locales` nor `Accept-Language` SHALL set a user's language.

#### Scenario: Pick remembered at sign-in
- **WHEN** alice, with no language, picks Deutsch on `/login` and completes her sign-in
- **THEN** her language is `de` and her update time is unchanged

#### Scenario: Browser language not stored
- **WHEN** bob, with no language, signs in from a browser sending `Accept-Language: de` without picking
- **THEN** bob has no language

#### Scenario: Step-up stores nothing
- **WHEN** alice, signed in with language `de`, picks English and then confirms a step-up
- **THEN** her language stays `de`


## RENAMED Requirements

- FROM: `### Requirement: Password set ends other sign-ins`
- TO: `### Requirement: Credential changes end other sign-ins`
