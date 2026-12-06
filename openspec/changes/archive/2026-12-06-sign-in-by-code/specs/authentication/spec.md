## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show a form taking only a username or email,
and, while passkeys can sign in on their own, the passkey sign-in. `POST /login` with a name and no password SHALL be counted on the first page's own limit of the sign-in
throttle, SHALL look the name up alike for every name, and SHALL start a pending sign-in flow holding
the name. For an active account without a first factor, one with no password and no passkey that may
sign in on its own, whose address may receive sign-in codes, it SHALL continue with the code step for a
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
- **WHEN** alice, who has no second factor and a verified email, posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** a request carrying a valid session cookie signs in again
- **THEN** the old session no longer exists and the response sets a different cookie value

#### Scenario: Second factor required
- **WHEN** alice, who has a TOTP secret, posts her correct password to `/login`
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
- **WHEN** alice, who has no second factor and a verified email, posts her password to `/login/password` with her flow cookie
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

#### Scenario: No first factor, address not usable
- **WHEN** `carl` is posted alone to `/login` ten days after he was created, his address unverified, no sign-in sent since
- **THEN** the response is the one `nobody` gets and no email is sent

### Requirement: Password writes audited
Every write of a password hash (change, a password chosen after a sign-in code, rehash, sign-up) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password.

#### Scenario: Code recorded
- **WHEN** alice chooses a new password after "Forgot your password?" and its code
- **THEN** a `user.password.set` event targets alice with detail `{"via":"code"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`

### Requirement: Bootstrap administrator's password
When the bootstrap creates the first administrator, the binary SHALL email that user a welcome naming
the sign-in page and carrying no code, token or other secret. While that account has no password, its
address SHALL be able to receive `sign-in` codes whether or not it is verified. A failure to send SHALL
be logged and SHALL NOT stop the binary.

#### Scenario: First start
- **WHEN** the binary starts against an empty database with the bootstrap settings
- **THEN** an email to the bootstrap address names `/login` and carries no secret, and posting the bootstrap username to `/login` mails it a `sign-in` code

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, mail code entries per name as entered together
with the client address, passkey answers per client address, the
current-password checks of a password change per user and per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
kept apart from those of sign-in; "Forgot your password?" requests SHALL be counted per client address. Posts of a name alone to the first sign-in
page SHALL be counted per client address on a count of their own, apart from every other count: at most
30 SHALL be admitted in a minute, counted from the first, and a further one SHALL be refused with 429 until
that minute has passed; this count SHALL never be taken back by a success and SHALL NOT delay a password,
code or passkey check. An empty
account name or sign-up email address, or one over its maximum under the form request limits, SHALL be
counted per client address only. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
together. After five counted failures of a key, the next attempt on it SHALL be refused without checking
the password, code or passkey, and without sending any email, with status 429, until a delay has passed
since the last counted attempt: one second after the fifth, doubling with each further one, up to one
minute for an account name, a mail code's name, a password change or a sign-up's email address, and
fifteen minutes for a user's second-factor count and an address. A success SHALL clear the count of
the key it succeeded on and SHALL NOT add to the address's; a correct password of a user awaiting approval SHALL count as a
success; a correct password SHALL NOT clear the user's second-factor count; every admitted sign-up
request SHALL count as a failure. A user's second-factor count SHALL be forgotten only on a success on it or
24 hours after its last counted attempt; any other count
SHALL be forgotten fifteen minutes after its delay has run out. Accounts SHALL NOT be locked.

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

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on the session (sign-out) SHALL also carry a token bound to that session, and SHALL be refused with
403 without a matching one. The sign-in, second-factor, passkey sign-in, code, "Forgot your
password?", new-password and sign-up forms, the confirmation of a sign-up link included, SHALL be protected by the cross-origin check only, whether or not the request carries a
session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Cross-site second factor
- **WHEN** `POST /login/mfa` arrives with a valid pending sign-in and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no session is created

#### Scenario: Cross-site email code
- **WHEN** `POST /login/code` arrives with a valid pending sign-in flow, the correct code and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, no session is created and the email stays unverified

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

#### Scenario: Cross-site sign-up confirmation
- **WHEN** `POST /signup/verify` arrives with a valid token and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, and no user and no session are created

### Requirement: Email delivery
Email SHALL be sent over SMTP to the server named by the required `IDP_SMTP_URL`: `smtps://` for implicit
TLS, `smtp://` for STARTTLS, which SHALL be required unless the URL carries `?tls=none`; `tls=none`
together with credentials SHALL be refused at start. The sender SHALL be `IDP_MAIL_FROM`, by default
`noreply@` followed by the host name of `IDP_BASE_URL` without port. Messages SHALL be plain text from templates embedded
in the binary. Sending SHALL NOT delay the response to the request that caused it. Messages and errors
SHALL be logged without codes, tokens, links carrying them, or SMTP credentials.

#### Scenario: Plain text with credentials
- **WHEN** `IDP_SMTP_URL` is `smtp://idp:s3cret@mail.example.org:587?tls=none`
- **THEN** the binary refuses to start, naming `IDP_SMTP_URL` and not `s3cret`

#### Scenario: Server down
- **WHEN** a mail carrying a sign-in code cannot be delivered
- **THEN** "Forgot your password?" answers as usual and the error is logged without the code

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the sign-in page
and the second-factor page SHALL allow scripts from the idp itself, and no inline script. Without scripts,
every sign-in method except passkeys SHALL work.

#### Scenario: Code page
- **WHEN** `/login/code` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy allows no script

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Themed sign-in page
- **WHEN** `/login` is served with a theme that sets an accent, a logo and a background
- **THEN** its Content-Security-Policy is the same as without a theme, `style-src 'self'` and `img-src 'self'` and no `'unsafe-inline'`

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
new-password step, and otherwise complete the sign-in as sign-in does, at the level `second-factor` for a TOTP or recovery code and `passkey` for a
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
- **THEN** `/login/mfa` offers his TOTP code, and after it crm's authorization answers with the page saying that crm needs a passkey

#### Scenario: Security key touched only
- **WHEN** the bar is `second-factor`, and dave, whose only second factor is a security key without a PIN, answers `/login/mfa` by touching it
- **THEN** a session at the level `passkey` is created

#### Scenario: Lost passkey
- **WHEN** alice's pending sign-in can be completed only by a passkey and she follows "Lost your passkey?" on `/login/mfa`
- **THEN** the flow cookie is cleared and the response redirects to `/login?return=/profile/security`

#### Scenario: Profile sign-in unaffected
- **WHEN** the bar is `passkey` and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/profile/`
- **THEN** `/login/mfa` offers her TOTP code and her passkey

### Requirement: Passkey sign-in
`/login` and `/login/password` SHALL offer signing in with a passkey without a username or password while
`passkey_sign_in` is on, and only then. The idp SHALL accept the passkey's answer only for a challenge it
issued within the last five minutes, for its own relying party ID and origin, from a passkey registered to
an active user, when the answer carries user verification, and when `passkey_sign_in` is on when the
answer arrives, decided before any use of the passkey is recorded. Acceptance SHALL complete the sign-in
as sign-in does, at the level `passkey`, without the password and without the second-factor step, with
the return target the sign-in page was opened with. Every failure SHALL produce the same response and
create no session. That response, and the page's message when the browser reports that no passkey
answered, SHALL say that a passkey signs in on its own only with its PIN or biometric, and that a
security key without a PIN needs one set in the browser's or system's security key settings or the
password instead, naming no vendor's tool; the page SHALL say the same under the passkey sign-in.

#### Scenario: Passwordless
- **WHEN** `passkey_sign_in` is on, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa` and whose level is `passkey`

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
a password and a TOTP or recovery code; `pwd hwk mfa` for a password and a passkey, a password chosen
after a sign-in code counting as a password; `hwk mfa` for a passkey
alone, which signs in only with user verification; after a step-up, the methods of the session stepped up
and of the factor added, with `mfa`, in the order `pwd`, `otp`, `hwk`, `mfa`. The methods SHALL be shown
and put into tokens, and SHALL decide nothing but which sessions and grants were made without a password.
A completed sign-in's audit event SHALL name the methods, the level and, for a passkey answer, its kind:
`key-uv`, `key`, `synced-uv` or `synced`, a security key being a passkey whose stored backup-eligible
flag is off and a synced passkey one whose flag is on.

#### Scenario: Password only
- **WHEN** a user without a second factor signs in with the password
- **THEN** the session's methods are `pwd` and its level is `password`

#### Scenario: Password chosen after a code
- **WHEN** carl, who has no second factor, chooses a password after a sign-in code
- **THEN** the session's methods are `pwd` and its level is `password`

#### Scenario: Recovery code
- **WHEN** alice completes the second-factor step with a recovery code
- **THEN** the session's methods are `pwd otp mfa` and its level is `second-factor`

#### Scenario: Security key as second factor
- **WHEN** alice completes the second-factor step with her security key touched without user verification
- **THEN** the session's methods are `pwd hwk mfa`, its level is `passkey`, and the `signin.success` event records the passkey kind `key`

#### Scenario: Passkey added by a step-up
- **WHEN** alice's session's methods are `pwd otp mfa` and she completes a step-up with her synced passkey with user verification
- **THEN** the new session's methods are `pwd otp hwk mfa`, its level is `passkey`, and the `signin.success` event records the passkey kind `synced-uv`

### Requirement: Email verification audited
Every change of a user's email from unverified to verified SHALL record a `user.email.verified` event in
the same transaction, naming the user, the user as actor, and how it was verified: `signup` or
`code`. The event SHALL NOT contain a code, token or link.

#### Scenario: Verified by code
- **WHEN** bob enters the correct code at `/login/code`
- **THEN** a `user.email.verified` event targets bob with detail `{"via":"code"}`

#### Scenario: Already verified
- **WHEN** alice, whose email is verified, chooses a password after a sign-in code
- **THEN** no `user.email.verified` event is recorded

### Requirement: Form request limits
Every form post to the server-rendered pages, on the base host and on the admin host, SHALL be read
with a body limit of 64 KiB enforced before the form is parsed; a larger body, or one that is not
form-encoded, SHALL be read as a form without fields. Every field of these forms, and every link token
a page takes from its query, SHALL have a maximum length no shorter than its longest legitimate value:
a value bounded by the directory's rules or the password rules SHALL have that bound, a sign-in name
that of an email address, and a value the idp sealed or signed itself the body limit alone. A value
over its maximum SHALL be answered as that form answers invalid input in that field, before the value
is looked up, folded into a comparison key or hashed; it SHALL NOT become a throttle key and SHALL NOT
be shown back on any page.

#### Scenario: Oversized sign-in body
- **WHEN** a body of 1 MiB is posted to `/login`
- **THEN** at most 64 KiB of it is read and the response is the same as for an unknown username

#### Scenario: Form not form-encoded
- **WHEN** alice's username and correct password are posted to `/login` as `multipart/form-data`
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Over-long code
- **WHEN** a recovery code of 1 000 characters is posted to `/login/mfa` with a valid pending sign-in
- **THEN** it is refused as a wrong code, counted on the user's second-factor count, and none of the user's recovery codes is looked up

#### Scenario: Over-long mail code
- **WHEN** a code of 1 000 characters is posted to `/login/code` with a valid pending sign-in flow
- **THEN** it is refused as a wrong code, counted on the name's code count, and no code is compared

#### Scenario: Over-long name and "Forgot your password?"
- **WHEN** a name of 300 characters is posted alone to `/login` and "Forgot your password?" is then chosen
- **THEN** both pages are the same as for any other name and no email is sent

#### Scenario: Largest passkey answer
- **WHEN** alice, who has 20 passkeys each with a credential id of 1023 bytes, answers the second-factor step with one of them
- **THEN** the answer is accepted

### Requirement: Sign-in events audited
The binary SHALL record an audit event for every completed sign-in (`signin.success`), every failed
password, passkey, second-factor or mail code check of an attempt the throttle admitted
(`signin.failure`), every "Forgot your password?" request the throttle admitted
(`user.password.reset.request`), and a refusal by the throttle (`signin.throttled`) when one of the keys
refusing it has not been refused since its last admitted attempt. Input refused before the throttle is
asked SHALL record nothing. An event SHALL target the user when the entered name, the pending sign-in,
the passkey or the session resolves to one, and SHALL have no target otherwise; a refusal of the first
sign-in page, whose name is never looked up, SHALL have no target and SHALL name the step `password`. Its actor SHALL be the user for a completed sign-in and for a
signed-in user's own request, and anonymous otherwise. Its detail SHALL name the step and MAY name the
reason or the factor; it SHALL NOT contain the entered name, a password, code, token, link or cookie.
A completed sign-in's event SHALL be recorded in the transaction that creates the session; any other
event that cannot be recorded SHALL be logged and SHALL NOT change the response. Recording SHALL NOT
make the responses or their timing differ where the sign-in and "Forgot your password?" rules require them to be the
same.

#### Scenario: Wrong password
- **WHEN** a wrong password for `alice` is posted to `/login`
- **THEN** a `signin.failure` event targets alice with an anonymous actor and the step `password`

#### Scenario: Unknown name
- **WHEN** `hunter2` is posted as the name to `/login` and names no user
- **THEN** a `signin.failure` event without target is recorded, and no event contains `hunter2`

#### Scenario: Completed sign-in
- **WHEN** alice signs in with her password and TOTP code
- **THEN** one `signin.success` event targets alice, names her as actor and records the methods `pwd otp mfa`

#### Scenario: Wrong second factor
- **WHEN** alice posts a wrong TOTP code to `/login/mfa`
- **THEN** a `signin.failure` event targets alice with the step `second_factor` and does not contain the code

#### Scenario: Wrong email code
- **WHEN** bob posts a wrong code to `/login/code`
- **THEN** a `signin.failure` event targets bob with the step `code`

#### Scenario: Throttle refusals recorded once
- **WHEN** ten sign-ins for `alice` are refused with 429 within the delay after her fifth failure
- **THEN** one `signin.throttled` event targets alice

#### Scenario: Self-service reset request
- **WHEN** alice chooses "Forgot your password?" on the password page for `alice`
- **THEN** a `user.password.reset.request` event targets alice with an anonymous actor and `{"via":"forgot"}`, and the page is the same as for an unknown name

#### Scenario: Refused before the throttle
- **WHEN** bob posts an empty code to `/login/code` twenty times
- **THEN** no `signin.failure` event is recorded for these posts

### Requirement: Client band
A page of the sign-in flow SHALL begin its card, above everything else in it, with a band naming the
client when the page continues an authorization request, being that request on `/oauth2/authorize` or
carrying it as its return target, and the request names a client and one of that client's registered
redirect URIs, as the authorization endpoint identifies them at the time the page is served. Any other
page, the sign-out pages, the page reporting an internal error, and a page whose request names the
built-in admin client SHALL show no band; a band whose client cannot be read SHALL be left out and the
page served otherwise unchanged. The band SHALL show the client's logo, or a generic application icon
when it has none, then the client's display name on one line, cut with an ellipsis when it does not
fit, and no other visible text; it SHALL be no link. Assistive technology SHALL read it as "Creating an
account for" followed by the name on the sign-up pages and as "Signing in to" followed by the name on
every other page, the logo being decorative. The band SHALL take no colour from the page's theme, and
the theme's logo SHALL stay in the page header. The name SHALL reach the page only as escaped text, and
the logo only as an image at the client's host-relative logo URL, under the pages' unchanged
Content-Security-Policy.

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
- **WHEN** `IDP_ADMIN_URL` is set and the admin app's sign-in serves `/login?return=/oauth2/authorize?client_id=idp-admin&redirect_uri=…/login/callback…`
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
## ADDED Requirements

### Requirement: Pending sign-in flow
A sign-in SHALL keep its progress in one cookie `__Host-idp_signin` (host-only, `Path=/`, Secure,
HttpOnly, SameSite=Lax), encrypted and authenticated under the key encryption key, with no server-side
state but its mail code. The flow SHALL hold the name as entered, the step it waits for and the return
target and, once a step proved the user, the user and the user's credential stamp: a digest of the
password hash, the email address, the TOTP secret and the passkeys. It SHALL expire 15 minutes after its
last step. Its steps SHALL be taken only in their order. A flow whose user is no longer active or whose
credential stamp changed SHALL end, and a page of the flow without a valid flow at its step SHALL clear the
cookie and redirect to `/login`. No write SHALL happen in a flow unless the stamp still matches and
every earlier step passed. A completed sign-in SHALL clear the cookie.

#### Scenario: Credential changed meanwhile
- **WHEN** carl passes the code step, a passkey is then added to his account, and he posts a new password
- **THEN** no password is written, no session is created and the response redirects to `/login`

#### Scenario: Step skipped
- **WHEN** a flow waiting for a code is posted to `/login/password-new`
- **THEN** no password is written and the response redirects to `/login`

#### Scenario: Idle flow
- **WHEN** carl posts the correct code sixteen minutes after his name
- **THEN** no session is created and the response redirects to `/login`

### Requirement: Mail code
A mail code SHALL be six random digits, mailed to the user's address and stored only as an HMAC under a
key derived from the key encryption key, bound to the flow that asked for it, its purpose, the user and
the address. It SHALL be valid for 10 minutes, only for that flow and its purpose (`sign-in` or
`confirm`, never one in place of the other), only while the user is active, the address is the one it
was sent to and the user's credential stamp is unchanged. A flow SHALL hold at most one code: a new one
replaces it. A correct code SHALL be used up by a conditional update, so that it is accepted once, and
SHALL mark the address verified. The fifth wrong entry SHALL end the flow's code. A change of the
user's address, a password write and the ending of the user's sessions SHALL end the user's codes.
Sends SHALL be capped: `sign-in` codes at one a minute and five a day per user and client address,
twenty a day per user and ten an hour per client address; `confirm` codes at one a minute and ten a day
per user. A capped send SHALL send nothing and leave the response unchanged. The mail SHALL carry the
code in its body only, not in its subject, and no link; the code SHALL NOT be logged. Each send SHALL
record a `signin.code.send` event naming its purpose.

#### Scenario: Used once
- **WHEN** carl's correct code is posted twice in parallel
- **THEN** one post is accepted and the other is refused as a wrong code

#### Scenario: Purposes kept apart
- **WHEN** a `sign-in` code is posted to a flow waiting for a `confirm` code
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
complete the sign-in with the methods and level of the flow's earlier steps. Sending a new code SHALL
answer with the same page and notice whether or not a mail went out.

#### Scenario: Code then new password
- **WHEN** carl, who has no password and no second factor, posts the correct `sign-in` code
- **THEN** his email is verified and the response redirects to `/login/password-new`

#### Scenario: Code then held factor
- **WHEN** alice, who has a TOTP secret, posts the correct code after "Forgot your password?"
- **THEN** no password is written and the response redirects to `/login/mfa`

### Requirement: Forgot password
"Forgot your password?" on `/login/password` SHALL be a form posted to `/login/forgot`, counted per client
address under the sign-in throttle, and SHALL answer every name alike, in content, flow cookie size and
timing, with the code step for a `sign-in` code. A code SHALL be mailed only to an active user's verified
address. A user with a second factor SHALL pass the second-factor step after the code and before any
password is written; the new-password step SHALL follow.

#### Scenario: Unknown name
- **WHEN** "Forgot your password?" is chosen for `nobody` and for `alice`
- **THEN** both answers redirect to `/login/code` with flow cookies of the same length, and only alice is mailed

#### Scenario: Unverified address
- **WHEN** "Forgot your password?" is chosen for `bob`, whose email is not verified
- **THEN** the answer is the same and no email is sent

### Requirement: New password step
`/login/password-new` SHALL be reached only after a correct `sign-in` code and the second-factor step
when the user has a second factor. It SHALL say "Choose a password", state the password rules, and hold
the username in a hidden field with `autocomplete="username"` and two password fields with
`autocomplete="new-password"`. A password the rules accept and repeated alike SHALL be written and
SHALL complete the sign-in with the methods and level of the factors checked. A mismatch or a password
the rules refuse SHALL be answered with 400 and write nothing.

#### Scenario: Password chosen
- **WHEN** carl, after his code, posts `carl horse battery` twice
- **THEN** his password is set, a session with the methods `pwd` is created and the response redirects to the return target

#### Scenario: Mismatch
- **WHEN** carl posts two different passwords
- **THEN** the response is 400 and no password is written

### Requirement: Email verification by code
A user's address SHALL become verified only through a sign-up link or a correct mail code. A sign-in
completed for a user whose address is not verified SHALL create no session, mail a `confirm` code and
continue with the code step. For a flow begun by a passkey alone, the code SHALL be accepted only while
passkeys may sign in on their own, decided before the code is used.

#### Scenario: Verified by the code
- **WHEN** bob, whose email is not verified, posts his password and then the `confirm` code
- **THEN** his email is verified and a session with the methods `pwd` is created

#### Scenario: Passkey alone switched off
- **WHEN** carl signed in with his passkey alone, `passkey_sign_in` is then switched off, and he posts the `confirm` code
- **THEN** no session is created, the code stays unused and his email stays unverified

### Requirement: Code window
A user's unverified address SHALL be able to receive `sign-in` codes, while the account has no password,
for 7 days after an administrator created the user, changed the user's email or sent the user a sign-in.
"Forgot your password?" SHALL mail only verified addresses.

#### Scenario: Window opened by Send sign-in
- **WHEN** carl was created ten days ago, his address unverified, and an administrator sends him a sign-in
- **THEN** posting `carl` alone to `/login` mails him a `sign-in` code

### Requirement: Password set ends other sign-ins
Every password a user changes or chooses after a sign-in code SHALL end the user's other sessions, every
application sign-in of the user made with `offline_access`, and the user's mail codes, and SHALL mail the
user that the sign-in settings changed, naming no secret. The session making the change, or the session
the sign-in creates, SHALL stay.

#### Scenario: Forgot ends other sessions
- **WHEN** alice, signed in on her laptop and with `offline_access` in `wiki`, chooses a new password after "Forgot your password?" on her phone
- **THEN** the laptop's session ends, `wiki`'s next refresh is refused with `invalid_grant`, the phone holds a session, and alice is mailed that her sign-in settings changed

## REMOVED Requirements

### Requirement: Password reset
**Reason**: A reset link is replaced by "Forgot your password?" with a mail code inside the sign-in flow.
**Migration**: The links already mailed stop working; `password_resets` is dropped. Users choose "Forgot your password?" again.

### Requirement: Email verification step
**Reason**: Replaced by the code step for a `confirm` code (Email verification by code).
**Migration**: `/login/email` is gone; pending verifications are dropped and the user signs in again.

### Requirement: Email verification message
**Reason**: Replaced by Mail code; the mail carries a code only, no link.
**Migration**: `email_verifications` is dropped; old codes and links stop working.

### Requirement: Email verification link
**Reason**: No mail carries a link any more.
**Migration**: `/login/email/verify` is gone; the user signs in and enters a code.
