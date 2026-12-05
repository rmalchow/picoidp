## MODIFIED Requirements

### Requirement: Sign-in
`GET /login` SHALL show a form taking a username or email and a password, and the passkey sign-in.
`POST /login` SHALL succeed only for an active user whose password matches. Every failure (unknown name,
wrong password, inactive user, no password set) SHALL produce the same response and SHALL take comparable
time, except that a user awaiting approval who is enabled and not expired and whose password matches
SHALL be answered with 403 and a page saying that the account awaits approval, and SHALL get no session. A
successful sign-in of a user without a second factor SHALL complete the sign-in. A successful password
check of a user with a second factor SHALL create no session and SHALL continue with the second-factor
step. Completing a sign-in SHALL, for a user whose email is verified, create a new session, end the
session the request carried if any, and redirect to the return target; for a user whose email is not
verified it SHALL create no session and SHALL continue with the email verification step.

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
- **THEN** no session is created and the response redirects to `/login/email`

#### Scenario: Awaiting approval
- **WHEN** nina, who awaits approval, posts her correct password to `/login`
- **THEN** the response is 403 with a page saying that her account awaits approval, and no session is created

#### Scenario: Awaiting approval, wrong password
- **WHEN** nina, who awaits approval, posts a wrong password to `/login`
- **THEN** the response is the same as for an unknown username

### Requirement: Password reset
`/password/forgot` SHALL take a username or email and SHALL answer identically whether or not it names an
active user, and whether or not that user's email is verified, in content and in timing. For an active
user whose email is verified it SHALL email a link to `/password/reset` carrying a 256-bit token stored
only as its SHA-256 hash, valid for 30 minutes, usable once and only while the user is active; for any
other it SHALL send nothing. A user SHALL have at most one valid token: a new one replaces the old. A
token SHALL be usable only while the user's email is the address it was sent to, and a change of the
user's email address SHALL invalidate the pending token. At most one reset email per user
SHALL be sent per minute, whoever requests it. Setting a password through the link SHALL end every
session of the user and SHALL mark the user's email verified. The same email SHALL be sendable on behalf
of an administrator, whether or not the user's email is verified, who never sees the token or the
password.

#### Scenario: Unknown address
- **WHEN** `nobody@example.org` is submitted to `/password/forgot`
- **THEN** the page is the same as for a known address and no email is sent

#### Scenario: Unverified address
- **WHEN** `bob`, whose email is not verified, is submitted to `/password/forgot`
- **THEN** the page is the same as for a verified address and no email is sent

#### Scenario: Token used twice
- **WHEN** a reset link sets a password and is then submitted again
- **THEN** the second submission is refused as an invalid or expired link

#### Scenario: Disabled user's link
- **WHEN** alice is disabled after requesting a reset and the link is then submitted
- **THEN** it is refused as an invalid or expired link

#### Scenario: Replaced token
- **WHEN** alice requests two resets two minutes apart
- **THEN** only the link in the second email works

#### Scenario: Email changed
- **WHEN** alice's email is changed after she requested a reset and the link is then submitted
- **THEN** it is refused as an invalid or expired link

#### Scenario: Link sent to a former address
- **WHEN** a reset link of alice's was sent to `alice@example.org`, her email is now `dora@evil.example`, and the link is submitted
- **THEN** it is refused as an invalid or expired link, and her email stays unverified

#### Scenario: Reset verifies
- **WHEN** an administrator sends bob, whose email is not verified, a password reset and bob sets a password through its link
- **THEN** bob's email is verified

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, email verification codes per user and per client
address, passkey answers per client address, the
current-password checks of a password change per user and per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
kept apart from those of sign-in; password-reset requests SHALL be counted per client address. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
together. After five counted failures of a key, the next attempt on it SHALL be refused without checking
the password, code or passkey, and without sending any email, with status 429, until a delay has passed
since the last counted attempt: one second after the fifth, doubling with each further one, up to one
minute for an account name, a password change or a sign-up's email address, and fifteen minutes for a
user's second-factor count, a user's email-code count and an address. A success SHALL clear the count of
the key it succeeded on and SHALL NOT add to the address's; a correct password of a user awaiting approval SHALL count as a
success; a correct password SHALL NOT clear the user's second-factor count; every admitted sign-up
request SHALL count as a failure. A user's second-factor count and email-code count SHALL be kept apart
and each forgotten only on a success on it or 24 hours after its last counted attempt; any other count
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

#### Scenario: Email-code guesses
- **WHEN** a sixth email verification code for bob arrives at `/login/email` within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Second factor does not clear the email-code count
- **WHEN** bob, after five wrong email verification codes, signs in again with his password and TOTP code and posts another code within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Sign-up mails to one address
- **WHEN** a sixth sign-up for `nina@example.org` arrives within one second of the fifth
- **THEN** it is refused with 429 and no email is sent

#### Scenario: Sign-ups do not slow sign-ins
- **WHEN** ten sign-ups arrive from one client address within a second, and then alice signs in from that address with her correct password
- **THEN** her sign-in is not refused with 429

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on the session (sign-out) SHALL also carry a token bound to that session, and SHALL be refused with
403 without a matching one. The sign-in, second-factor, passkey sign-in, email verification,
password-reset and sign-up forms, the confirmation of an email verification link and of a sign-up link
included, SHALL be protected by the cross-origin check only, whether or not the request carries a
session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Cross-site second factor
- **WHEN** `POST /login/mfa` arrives with a valid pending sign-in and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no session is created

#### Scenario: Cross-site email code
- **WHEN** `POST /login/email` arrives with a valid pending verification, the correct code and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, no session is created and the email stays unverified

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

#### Scenario: Cross-site sign-up confirmation
- **WHEN** `POST /signup/verify` arrives with a valid token and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403, and no user and no session are created

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check of such a user, the response SHALL set a pending sign-in cookie `__Host-idp_mfa`
(host-only, `Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/mfa`. The cookie SHALL be
encrypted and authenticated under the key encryption key, SHALL name the user, the password hash that was
verified, the return target and whether only a passkey completes it, and SHALL expire five minutes after
the password check; no session or other server-side state SHALL exist for it. Only a passkey SHALL
complete it when, at the password check, the sign-in policy that governs the return target requires a
passkey and the user has one; the policy that governs a return target SHALL be, for an authorization request, the effective
policy of the client it names, or the default's when it names no directory client; for a path of the admin
app on the same host, the default's; and for any other, none. `/login/mfa` SHALL offer exactly the factors the user has: a
TOTP code, a passkey, a recovery code while any remains; where only a passkey completes the sign-in, it
SHALL offer only the passkey, say that the application requires one (the administration, for a path of
the admin app), refuse any other factor as wrong, and offer a way out that ends the pending sign-in and
leads to `/login` with `/profile/security` as return target. A correct factor SHALL clear the pending
cookie and complete the sign-in as sign-in does. A wrong factor SHALL be answered
with 401 and no session. A pending sign-in that is missing, expired or altered, whose user is no longer
active, or whose user's password changed since SHALL create no session; `GET /login/mfa` without a valid
pending sign-in SHALL redirect to `/login`.

#### Scenario: TOTP accepted
- **WHEN** alice, whose email is verified, after her password posts the current code of her authenticator app to `/login/mfa`
- **THEN** a session is created, the pending cookie is cleared and the response redirects to the return target

#### Scenario: TOTP accepted, email not verified
- **WHEN** carl, whose email is not verified, after his password posts the current code of his authenticator app to `/login/mfa`
- **THEN** no session is created, the pending cookie is cleared and the response redirects to `/login/email`

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Expired
- **WHEN** alice posts a correct code six minutes after her password
- **THEN** no session is created and she is sent to `/login`

#### Scenario: Password reset meanwhile
- **WHEN** alice's password is reset between her password step and her correct code
- **THEN** no session is created

#### Scenario: Passkey only
- **WHEN** crm's effective policy requires a passkey, and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers only her passkey and says that the application requires one

#### Scenario: Code refused where a passkey is required
- **WHEN** alice's pending sign-in can be completed only by a passkey and she posts the current code of her authenticator app to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: No passkey to require
- **WHEN** crm's effective policy requires a passkey, and bob, who has only a TOTP secret, posts his password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers his TOTP code, and after it crm's authorization answers with the page saying that crm needs a passkey

#### Scenario: Lost passkey
- **WHEN** alice's pending sign-in can be completed only by a passkey and she follows "Lost your passkey?" on `/login/mfa`
- **THEN** the pending cookie is cleared and the response redirects to `/login?return=/profile/security`

#### Scenario: Profile sign-in unaffected
- **WHEN** the default requires a passkey and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/profile/`
- **THEN** `/login/mfa` offers her TOTP code and her passkey

### Requirement: Passkey sign-in
`/login` SHALL offer signing in with a passkey without a username or password. The idp SHALL accept the
passkey's answer only for a challenge it issued within the last five minutes, for its own relying party ID
and origin, at level 2, from a passkey registered to an active user. Acceptance SHALL complete the sign-in
as sign-in does, without the password and without the second-factor step, with the return target the
sign-in page was opened with. Every failure SHALL produce the same response and create no session.

#### Scenario: Passwordless
- **WHEN** `IDP_PASSKEY_LEVEL` is unset, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa`

#### Scenario: Passwordless without user verification
- **WHEN** `IDP_PASSKEY_LEVEL` is `sign-in` and alice's security key signs the challenge without user verification
- **THEN** a session is created whose methods are `hwk` and whose level is `pwd`

#### Scenario: Passwordless, email not verified
- **WHEN** carl, whose email is not verified, signs in with his passkey
- **THEN** no session is created and the response redirects to `/login/email`

#### Scenario: Not offered
- **WHEN** `IDP_PASSKEY_LEVEL` is `none` and `/login` is served
- **THEN** it offers no passkey sign-in

#### Scenario: Posted while not offered
- **WHEN** `IDP_PASSKEY_LEVEL` is `none` and a passkey answer is posted to `/login/passkey`
- **THEN** the response is the same as for an unknown passkey and no session is created

#### Scenario: Return target kept
- **WHEN** alice signs in with a passkey on `/login?return=/profile/security`
- **THEN** the response redirects to `/profile/security`

#### Scenario: Disabled user's passkey
- **WHEN** a disabled user's passkey signs a valid challenge
- **THEN** no session is created and the response is the same as for an unknown passkey

## ADDED Requirements

### Requirement: Email verification step
The email verification step SHALL set a pending verification cookie `__Host-idp_verify` (host-only,
`Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/email`. The cookie SHALL be encrypted
and authenticated under the key encryption key, SHALL name the user, the password hash that was verified
if a password was, the authentication methods of the sign-in and the return target, and SHALL expire 30
minutes after it was set; no session SHALL exist for it. Entering the step SHALL send the user a
verification email under the verification rules. `/login/email` SHALL say that a message was sent to the
user's address, shown masked, and SHALL offer entering the code from it, following its link instead, and
sending a new message. A correct code SHALL mark the email verified, clear the pending cookie and create
the session as sign-in does, with the methods the cookie names and, as its authentication time, the time
the sign-in's last factor was checked, then redirect to the return target; a pending verification whose
user's email is already verified SHALL be completed that way without a code. A wrong code SHALL be
answered with 401 and no session; continuing without a code while the email is unverified SHALL be
answered likewise and SHALL NOT count as a code attempt. A pending verification that is missing, expired
or altered, whose user is no longer active, or whose user's password changed since a verified password
SHALL create no session; `GET /login/email` without a valid pending verification SHALL redirect to
`/login`. The step SHALL work without scripts.

#### Scenario: Code accepted
- **WHEN** bob, after his password, posts the code from his verification email to `/login/email`
- **THEN** his email is verified, a session with the methods `pwd` is created, the pending cookie is cleared and the response redirects to the return target

#### Scenario: Address masked
- **WHEN** bob, whose email is `bob@example.org`, reaches `/login/email`
- **THEN** the page names `b***@example.org` and not `bob@example.org`

#### Scenario: Wrong code
- **WHEN** bob posts a wrong code to `/login/email`
- **THEN** the response is 401, no session is created and his email stays unverified

#### Scenario: Authentication time kept
- **WHEN** bob posts his password at 10:00 and the code from his verification email at 10:25
- **THEN** the session's authentication time is 10:00

#### Scenario: Continue without a code
- **WHEN** bob, whose email is not verified, continues `/login/email` without a code six times within a second
- **THEN** each answer is 401, none is 429, and his email-code count is unchanged

#### Scenario: Verified elsewhere
- **WHEN** bob followed the link of his verification email on his phone, and then continues `/login/email` on his laptop without a code
- **THEN** a session is created on the laptop and the response redirects to the return target

#### Scenario: Expired
- **WHEN** bob posts his correct code 31 minutes after his password
- **THEN** no session is created and he is sent to `/login`

#### Scenario: No scripts
- **WHEN** `/login/email` is served
- **THEN** its Content-Security-Policy allows no script

### Requirement: Email verification message
A verification email SHALL carry a six-digit numeric code and a link to `/login/email/verify` carrying a
256-bit token, and no value entered by anyone but an administrator or the user. The code SHALL be stored only as an
HMAC under a key derived from the key encryption key, bound to the user, the token only as its SHA-256
hash. Both SHALL be valid for 30 minutes, SHALL be used up together by the first successful use of either,
and SHALL be valid only while the user is active and its email is the address they were sent to. A user SHALL have at most one
valid pair: a new one replaces the old. At most one verification email per user SHALL be sent per minute,
whoever causes it. The code, the token and the link SHALL NOT be logged.

#### Scenario: Resend within a minute
- **WHEN** bob asks for a new message 20 seconds after the first was sent
- **THEN** no email is sent and the first code and link stay valid

#### Scenario: Replaced
- **WHEN** bob asks for a new message two minutes after the first was sent
- **THEN** only the code and link of the second message work

#### Scenario: Email changed
- **WHEN** an administrator changes bob's email after his verification email was sent
- **THEN** its code and its link are refused

#### Scenario: Stored form
- **WHEN** the table holding pending verifications is read
- **THEN** no column holds the code or the token in plain text

### Requirement: Email verification link
`GET /login/email/verify` SHALL show, for a usable link, a form confirming the address, and SHALL change
nothing; `POST /login/email/verify` SHALL mark the user's email verified and use up the code and link.
Then, when the browser holds a valid pending verification of the same user, it SHALL complete it as a
correct code does; otherwise it SHALL answer with a page saying that the address is verified, leading to
`/login`, with the return target of the browser's pending verification of that user when there is one. A
link that is unknown, expired, used, or whose user is inactive or has another email since SHALL be
answered with a page saying that the link is invalid or has expired.

#### Scenario: Link opened by a mail scanner
- **WHEN** a mail gateway requests bob's verification link with `GET`
- **THEN** his email stays unverified and the link stays usable

#### Scenario: Same browser
- **WHEN** bob, holding a valid pending verification, confirms the link of his verification email in the same browser
- **THEN** his email is verified, a session is created and the response redirects to the return target

#### Scenario: Other device
- **WHEN** bob confirms the link of his verification email on a device without his pending verification
- **THEN** his email is verified, no session is created, and the page says so and leads to `/login`

#### Scenario: Link used twice
- **WHEN** bob confirms his link a second time
- **THEN** the page says the link is invalid or has expired

### Requirement: Email verification audited
Every change of a user's email from unverified to verified SHALL record a `user.email.verified` event in
the same transaction, naming the user, the user as actor, and how it was verified: `signup`, `reset`,
`code` or `link`. The event SHALL NOT contain a code, token or link.

#### Scenario: Verified by code
- **WHEN** bob enters the correct code at `/login/email`
- **THEN** a `user.email.verified` event targets bob with detail `{"via":"code"}`

#### Scenario: Already verified
- **WHEN** alice, whose email is verified, sets a password through a reset link
- **THEN** no `user.email.verified` event is recorded
