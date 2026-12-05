# authentication Specification

## Purpose
How users prove their identity to the idp: password storage and verification, server-rendered sign-in, sign-out and password-reset pages, sessions, throttling, password resets and the mail that carries them.
## Requirements
### Requirement: Password storage
A user SHALL have at most one password, stored only as an Argon2id hash (m=19456 KiB, t=2, p=1) of
HMAC-SHA256 of the password keyed with the pepper, in PHC string format naming the pepper by an id
derived from it. A user without a stored hash SHALL NOT be able to sign in with a password. A new
password SHALL be at least 6 and at most 1024 characters long, with no composition rules. When a
sign-in succeeds against a hash made with other parameters or another pepper than the current ones, the
hash SHALL be replaced by one made with the current ones, unless the stored hash changed in the meantime.

#### Scenario: Short password
- **WHEN** a user sets the password `horse` (5 characters)
- **THEN** it is refused, naming the minimum length

#### Scenario: Stored form
- **WHEN** a user sets a password
- **THEN** the stored value starts with `$argon2id$v=19$m=19456,t=2,p=1,` and does not contain the password

#### Scenario: Rehash after pepper rotation
- **WHEN** a user signs in whose hash was made with the pepper now set as `IDP_PASSWORD_PEPPER_PREVIOUS`
- **THEN** the sign-in succeeds and the stored hash afterwards names the current pepper

### Requirement: Pepper
`IDP_PASSWORD_PEPPER` SHALL be required and SHALL be base64 decoding to at least 32 bytes.
`IDP_PASSWORD_PEPPER_PREVIOUS` SHALL be optional, follow the same rule, and serve only to verify hashes
made with it. A hash naming neither pepper SHALL fail verification, in time comparable to any other
failure, and be logged as an error naming the user, not the hash.

#### Scenario: Missing pepper
- **WHEN** the binary starts without `IDP_PASSWORD_PEPPER`
- **THEN** it refuses to start and the message names `IDP_PASSWORD_PEPPER`

#### Scenario: Short pepper
- **WHEN** `IDP_PASSWORD_PEPPER` decodes to 16 bytes
- **THEN** the binary refuses to start, naming the variable and not its value

### Requirement: Sign-in
`GET /login` SHALL show a form taking a username or email and a password, and the passkey sign-in.
`POST /login` SHALL succeed only for an active user whose password matches. Every failure (unknown name,
wrong password, inactive user, no password set) SHALL produce the same response and SHALL take comparable
time, except that a user awaiting approval who is enabled and not expired and whose password matches
SHALL be answered with 403 and a page saying that the account awaits approval, and SHALL get no session. A name
or password over its maximum under the form request limits SHALL be such a failure, decided without
looking the name up. A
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

#### Scenario: Over-long name
- **WHEN** a name of 300 characters and any password are posted to `/login`
- **THEN** the response is the same as for an unknown username, in comparable time, the name field of the page is empty, and no user is looked up

#### Scenario: Over-long password
- **WHEN** alice's username and a password of 1025 characters are posted to `/login`
- **THEN** the response is the same as for a wrong password, the attempt counts against `alice` like a wrong password, and no session is created

### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods and, for the user's own overview,
the client address and user agent. A session SHALL end when it has been idle longer than
`IDP_SESSION_IDLE_TIMEOUT` (default 8h), when `IDP_SESSION_MAX_AGE` (default 168h) has passed since
authentication, when its user is no longer active, or when its user is deleted; a session ended this way
SHALL NOT become valid again when the user is re-enabled. A session found ended on use SHALL be deleted;
the others SHALL be deleted by a periodic purge.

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

### Requirement: Return target
The page a sign-in returns to SHALL be taken from the `return` parameter only when it is a path on the
idp's own origin: starting with a single `/`, without scheme or host, and containing no backslash, no dot
segment and no control character, whether raw or percent-decoded. Any other value SHALL be replaced by
`/profile/`. The redirect SHALL carry the accepted value unchanged.

#### Scenario: Foreign target
- **WHEN** `/login?return=//evil.example/` is signed in through
- **THEN** the response redirects to `/profile/`

#### Scenario: Backslash behind a dot segment
- **WHEN** `/login?return=/./%5Cevil.example` is signed in through
- **THEN** the response redirects to `/profile/`

#### Scenario: Own path with a query
- **WHEN** `/login?return=/oauth2/authorize?client_id=wiki` is signed in through
- **THEN** the response redirects to `/oauth2/authorize?client_id=wiki`

### Requirement: Root page
`GET /` SHALL redirect to `/profile/` when the request carries a valid session and to `/login`
otherwise.

#### Scenario: Not signed in
- **WHEN** `GET /` arrives without a session cookie
- **THEN** the response redirects to `/login`

#### Scenario: Signed in
- **WHEN** `GET /` arrives with a valid session cookie
- **THEN** the response redirects to `/profile/`

### Requirement: Sign-out
`GET /logout` SHALL show a confirmation form; `POST /logout` SHALL end the request's session, clear the
cookie and redirect to `/login`.

#### Scenario: Sign-out
- **WHEN** a signed-in user posts the sign-out form
- **THEN** the session no longer exists and the cookie is cleared

### Requirement: Password reset
`/password/forgot` SHALL take a username or email and SHALL answer identically whether or not it names an
active user, and whether or not that user's email is verified, in content and in timing. For an active
user whose email is verified it SHALL email a link to `/password/reset` carrying a 256-bit token stored
only as its SHA-256 hash, valid for 30 minutes, usable once and only while the user is active; for any
other it SHALL send nothing. A user SHALL have at most one valid token: a new one replaces the old. A
token SHALL be usable only while the user's email is the address it was sent to, and a change of the
user's email address SHALL invalidate the pending token. At most one reset email per user
SHALL be sent per minute, whoever requests it. Setting a password through the link SHALL end every
session of the user and every application sign-in of the user made with `offline_access`, and SHALL mark
the user's email verified. The same email SHALL be sendable on behalf of an administrator, whether or not the user's email is verified, who never sees the token or the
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

#### Scenario: Reset ends offline sign-ins
- **WHEN** alice signed in to `wiki` with `offline_access` and then sets a password through a reset link
- **THEN** `wiki`'s next refresh is refused with `invalid_grant`

### Requirement: Password writes audited
Every write of a password hash (change, reset, rehash, sign-up) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password.

#### Scenario: Reset recorded
- **WHEN** alice sets a password through a reset link
- **THEN** a `user.password.set` event targets alice with detail `{"via":"reset"}`

#### Scenario: Sign-up recorded
- **WHEN** nina's account is created from her sign-up link
- **THEN** a `user.password.set` event targets nina with detail `{"via":"signup"}`

### Requirement: Bootstrap administrator's password
When the bootstrap creates the first administrator, the binary SHALL email that user a set-password link
with the properties of a reset link. The link SHALL NOT be logged. A failure to send SHALL be logged and
SHALL NOT stop the binary.

#### Scenario: First start
- **WHEN** the binary starts against an empty database with the bootstrap settings
- **THEN** an email to the bootstrap address carries a `/password/reset` link and the log does not contain its token

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, email verification codes per user and per client
address, passkey answers per client address, the
current-password checks of a password change per user and per client address, sign-up requests per
email address as entered and per client address, and the password checks of a sign-up confirmation per
token identifier and per client address, the client-address counts of sign-up and its confirmation being
kept apart from those of sign-in; password-reset requests SHALL be counted per client address. An empty
account name or sign-up email address, or one over its maximum under the form request limits, SHALL be
counted per client address only. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass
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

#### Scenario: Over-long names are not keys
- **WHEN** fifty sign-ins with fifty different names of 300 characters arrive from one client address
- **THEN** those admitted are counted on that address only, and no account name count holds any of the names

### Requirement: Client address
The client address SHALL be the connection's peer address, unless the peer is in `IDP_TRUSTED_PROXIES`
(a comma-separated list of addresses and CIDR prefixes, default empty): then it SHALL be the rightmost
`X-Forwarded-For` entry that is not itself a trusted proxy, read from the right and never past an entry
that cannot be parsed; when there is none, the rightmost entry, or the peer without a usable header.
IPv4-mapped IPv6 addresses SHALL be treated as IPv4; other IPv6 addresses SHALL be counted by their /64
prefix in the throttle. The client address SHALL NOT be used to build URLs. When `IDP_TRUSTED_PROXIES` is
empty and a request carries `X-Forwarded-For`, the binary SHALL log a warning naming the setting, once per
process.

#### Scenario: Forged header from an untrusted peer
- **WHEN** a request from `203.0.113.7` carries `X-Forwarded-For: 10.0.0.1` and `IDP_TRUSTED_PROXIES` is empty
- **THEN** the client address is `203.0.113.7`

#### Scenario: Behind a trusted proxy
- **WHEN** a request from `172.18.0.2` carries `X-Forwarded-For: 198.51.100.9, 172.18.0.2` and `IDP_TRUSTED_PROXIES` is `172.16.0.0/12`
- **THEN** the client address is `198.51.100.9`

#### Scenario: Every entry trusted
- **WHEN** a request from `172.18.0.2` carries `X-Forwarded-For: 10.9.9.9, 192.168.1.50` and `IDP_TRUSTED_PROXIES` covers both
- **THEN** the client address is `192.168.1.50`

#### Scenario: Proxy not configured
- **WHEN** requests carrying `X-Forwarded-For` arrive and `IDP_TRUSTED_PROXIES` is empty
- **THEN** one warning naming `IDP_TRUSTED_PROXIES` is logged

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

### Requirement: Email delivery
Email SHALL be sent over SMTP to the server named by the required `IDP_SMTP_URL`: `smtps://` for implicit
TLS, `smtp://` for STARTTLS, which SHALL be required unless the URL carries `?tls=none`; `tls=none`
together with credentials SHALL be refused at start. The sender SHALL be `IDP_MAIL_FROM`, by default
`noreply@` followed by the host name of `IDP_BASE_URL` without port. Messages SHALL be plain text from templates embedded
in the binary. Sending SHALL NOT delay the response to the request that caused it. Messages and errors
SHALL be logged without tokens, links carrying them, or SMTP credentials.

#### Scenario: Plain text with credentials
- **WHEN** `IDP_SMTP_URL` is `smtp://idp:s3cret@mail.example.org:587?tls=none`
- **THEN** the binary refuses to start, naming `IDP_SMTP_URL` and not `s3cret`

#### Scenario: Server down
- **WHEN** a reset email cannot be delivered
- **THEN** the forgot-password page answers as usual and the error is logged without the link

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheets,
images and fonts, no inline style and no framing. It SHALL allow no scripts, except that the sign-in page
and the second-factor page SHALL allow scripts from the idp itself, and no inline script. Without scripts,
every sign-in method except passkeys SHALL work.

#### Scenario: Reset page
- **WHEN** `/password/reset?token=…` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy allows no script

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

#### Scenario: Themed sign-in page
- **WHEN** `/login` is served with a theme that sets an accent, a logo and a background
- **THEN** its Content-Security-Policy is the same as without a theme, `style-src 'self'` and `img-src 'self'` and no `'unsafe-inline'`

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check of such a user, the response SHALL set a pending sign-in cookie `__Host-idp_mfa`
(host-only, `Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/mfa`. The cookie SHALL be
encrypted and authenticated under the key encryption key, SHALL name the user, the password hash that was
verified, the return target and whether only a passkey completes it, and SHALL expire five minutes after
the password check; no session or other server-side state SHALL exist for it. Only a passkey SHALL
complete it when, at the password check, the sign-in policy that governs the return target requires a
passkey and the user has a passkey whose use under it reaches second factor; the policy that governs a
return target SHALL be, for an authorization request, the effective policy of the client it names, or
the default's when it names no directory client; for a path of the admin app on the same host, the
default's; and for any other, none. `/login/mfa` SHALL offer exactly the factors the user has: a TOTP
code, the passkeys the passkey uses let it offer, a recovery code while any remains; where that is none,
it SHALL say that none of the user's second factors is accepted there and offer only the way out to
`/login`; where only a passkey
completes the sign-in, it SHALL offer only those passkeys, say that the application requires one (the
administration, for a path of the admin app), refuse any other factor as wrong, and offer a way out that
ends the pending sign-in and leads to `/login` with `/profile/security` as return target. A correct
factor SHALL clear the pending cookie and complete the sign-in as sign-in does. A wrong factor SHALL be
answered with 401 and no session. A pending sign-in that is missing, expired or altered, whose user is no
longer active, or whose user's password changed since SHALL create no session; `GET /login/mfa` without
a valid pending sign-in SHALL serve the step-up where it applies, and SHALL otherwise redirect to
`/login`.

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

#### Scenario: Passkey not accepted by the client
- **WHEN** crm requires a passkey and accepts synced passkeys in no use, and dave, who has a synced passkey and a TOTP secret, posts his password to `/login?return=/oauth2/authorize?client_id=crm…`
- **THEN** `/login/mfa` offers his TOTP code and no passkey

#### Scenario: No factor accepted
- **WHEN** the default's `passkey_key_uv` and `passkey_key` are `none`, and bob, whose only second factor is a security key and who has no recovery code left, posts his password to `/login?return=/profile/`
- **THEN** `/login/mfa` offers no factor and says that none of his second factors is accepted

#### Scenario: Lost passkey
- **WHEN** alice's pending sign-in can be completed only by a passkey and she follows "Lost your passkey?" on `/login/mfa`
- **THEN** the pending cookie is cleared and the response redirects to `/login?return=/profile/security`

#### Scenario: Profile sign-in unaffected
- **WHEN** the default requires a passkey and alice, who has a passkey and a TOTP secret, posts her password to `/login?return=/profile/`
- **THEN** `/login/mfa` offers her TOTP code and her passkey

### Requirement: Passkey sign-in
`/login` SHALL offer signing in with a passkey without a username or password where the passkey uses
that govern its return target let some kind of answer sign in. The idp SHALL accept the passkey's answer
only for a challenge it issued within the last five minutes, for its own relying party ID and origin,
from a passkey registered to an active user, when the answer's use under the passkey uses that govern
the return target it is posted with is sign-in, and when the session it would create meets what that
return target demands, as the step-up decides it, by the sign-in policy in force when the answer
arrives; a target that no sign-in policy governs SHALL demand nothing beyond a first factor. Acceptance
SHALL complete the sign-in as sign-in does, without the password and without the second-factor step,
with the return target the sign-in page was opened with. Every failure for the same return target SHALL
produce the same response and create no session. Where the return target demands a second factor, that
response, and the page's message when the browser reports that no passkey answered, SHALL say in the
same words that two-step sign-in is required, that a passkey with user verification or the password
meets it, and that a security key without a PIN needs one set in the browser's or system's security
key settings, naming no vendor's tool.

#### Scenario: Passwordless
- **WHEN** no sign-in policy sets a passkey use, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa`

#### Scenario: Passwordless without user verification
- **WHEN** crm's effective `passkey_key` is `sign-in`, crm demands no second factor, and alice's security key signs the challenge of `/login?return=/oauth2/authorize?client_id=crm…` without user verification
- **THEN** a session is created whose methods are `hwk`, whose passkey kinds are `key`, and whose level is `pwd`

#### Scenario: Without user verification where a second factor is demanded
- **WHEN** wiki's effective policy requires a second factor and lets `key` sign in, and alice's security key signs the challenge of `/login?return=/oauth2/authorize?client_id=wiki…` without user verification
- **THEN** the response is 401, no session is created, the passkey's last use is not recorded, and the page says that the application requires two-step sign-in and that a passkey with its PIN or biometric or the password meets it and that a security key without a PIN needs one set

#### Scenario: Browser refuses a security key without a PIN
- **WHEN** wiki's effective policy requires a second factor, and the browser reports on `/login?return=/oauth2/authorize?client_id=wiki…` that no passkey answered, as for a security key without a PIN asked for user verification
- **THEN** the page says that no passkey was used, followed by the text a refused answer for that return target gets after its first sentence

#### Scenario: With user verification where a second factor is demanded
- **WHEN** the same alice's security key signs that challenge with its PIN
- **THEN** a session is created whose methods are `hwk mfa` and whose passkey kinds are `key-uv`, and the response redirects to wiki's authorization request

#### Scenario: Second factor demanded after the challenge
- **WHEN** a passwordless challenge for wiki's request was issued while wiki demanded no second factor, wiki's policy then requires one, and alice's security key answers without user verification
- **THEN** no session is created and the passkey's last use is not recorded

#### Scenario: Profile demands only a first factor
- **WHEN** the default requires a second factor and lets `key` sign in, and alice's security key signs the challenge of `/login?return=/profile/` without user verification
- **THEN** a session is created whose methods are `hwk` and the response redirects to `/profile/`

#### Scenario: Passwordless, email not verified
- **WHEN** carl, whose email is not verified, signs in with his passkey
- **THEN** no session is created and the response redirects to `/login/email`

#### Scenario: Not offered
- **WHEN** the default sets every passkey use to `second-factor` or `none` and `/login` is served
- **THEN** it offers no passkey sign-in

#### Scenario: Posted while not offered
- **WHEN** the default sets every passkey use to `second-factor` or `none` and a passkey answer is posted to `/login/passkey`
- **THEN** the response is the same as for an unknown passkey and no session is created

#### Scenario: Return target kept
- **WHEN** alice signs in with a passkey on `/login?return=/profile/security`
- **THEN** the response redirects to `/profile/security`

#### Scenario: Disabled user's passkey
- **WHEN** a disabled user's passkey signs a valid challenge
- **THEN** no session is created and the response is the same as for an unknown passkey

### Requirement: Authentication methods
A session SHALL record the methods its user signed in with: `pwd` for a password alone; `pwd otp mfa` for
a password and a TOTP or recovery code; `pwd hwk mfa` for a password and a passkey; `hwk mfa` for a passkey
alone whose answer carried user verification; `hwk` for a passkey alone whose answer did not; after a
step-up, the methods of the session stepped up and of the factor added, with `mfa`, in the order `pwd`,
`otp`, `hwk`, `mfa`. A session SHALL also record the kind of each passkey answer it was signed in with:
`key-uv`, `key`, `synced-uv` or `synced`. The session's authentication level SHALL be `mfa` when its
methods contain `mfa`, and `pwd` otherwise. A completed sign-in's audit event SHALL name the methods and
the passkey kinds.

#### Scenario: Password only
- **WHEN** a user without a second factor signs in with the password
- **THEN** the session's methods are `pwd`, it records no passkey kind, and its level is `pwd`

#### Scenario: Recovery code
- **WHEN** alice completes the second-factor step with a recovery code
- **THEN** the session's methods are `pwd otp mfa` and its level is `mfa`

#### Scenario: Security key as second factor
- **WHEN** alice completes the second-factor step with her security key touched without user verification
- **THEN** the session's methods are `pwd hwk mfa` and its passkey kinds `key`

#### Scenario: Passkey added by a step-up
- **WHEN** alice's session's methods are `pwd otp mfa` and she completes a step-up with her synced passkey with user verification
- **THEN** the new session's methods are `pwd otp hwk mfa` and its passkey kinds `synced-uv`

### Requirement: TOTP
A user SHALL have at most one TOTP secret: 160 random bits, used with HMAC-SHA1, six digits and 30-second
steps (RFC 6238), stored only encrypted under the key encryption key and bound to its user. A secret SHALL
take effect only once a correct code for it has been entered. A code SHALL be accepted for the current
step and the one before and after, and only for a step later than the last one accepted for the user, so
that no code is accepted twice, also not by concurrent requests.

#### Scenario: Replay
- **WHEN** a code that was accepted at `/login/mfa` is entered again in the same 30 seconds
- **THEN** it is refused

#### Scenario: Clock drift
- **WHEN** alice enters the code of the previous 30-second step
- **THEN** it is accepted

#### Scenario: Stored form
- **WHEN** the `totp_secrets` table is read
- **THEN** no column holds the seed in plain text

### Requirement: Passkeys
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as
discoverable credentials, with no attestation checked. Registration SHALL accept an answer whose use
under the default's passkey uses is not none, and SHALL NOT be offered where the default's use of every
kind is none. The idp SHALL store per passkey a name of 1 to 64 characters, the credential id, the public
key, the signature counter and the backup flags, and SHALL NOT store any private key. A user SHALL have
at most 20 passkeys. A credential id SHALL be registered at most once. An answer whose backup-eligible
flag differs from the stored one, or whose signature counter does not exceed a non-zero stored counter,
SHALL be refused, and a passkey's last use SHALL be recorded.

#### Scenario: Security key without a PIN
- **WHEN** no sign-in policy sets a passkey use and alice registers a security key that answers without user verification
- **THEN** the passkey is registered, the second-factor step requests `discouraged` and accepts it, and passwordless sign-in refuses it

#### Scenario: Strict default
- **WHEN** the default's `passkey_key` is `none` and a security key's registration answer lacks user verification
- **THEN** it is refused

#### Scenario: Strict default at the second-factor step
- **WHEN** the default's `passkey_key` is `none` and alice answers the second-factor step of a sign-in to My profile with a security key without user verification
- **THEN** the answer is refused and no session is created

#### Scenario: Kind changed
- **WHEN** a passkey stored as a security key answers with the backup-eligible flag set
- **THEN** the answer is refused

#### Scenario: Cloned authenticator
- **WHEN** a passkey whose stored counter is 41 answers with counter 41
- **THEN** the answer is refused

#### Scenario: Twenty-first passkey
- **WHEN** alice, who has 20 passkeys, starts registering another
- **THEN** it is refused

### Requirement: Recovery codes
Recovery codes SHALL be issued in sets of ten, each of 50 random bits, stored only as an HMAC-SHA256 under
a key derived from the key encryption key, and shown only in the response that issued them. A set SHALL be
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

### Requirement: Second-factor changes audited
Every addition, renaming and removal of a TOTP secret or passkey and every issue of recovery codes SHALL
record an audit event in the same transaction, naming the user, and SHALL NOT include a seed, code, hash,
credential id or key.

#### Scenario: Passkey added
- **WHEN** alice registers a passkey named `MacBook`
- **THEN** a `user.mfa.passkey.add` event targets alice with the name `MacBook` and without key material

### Requirement: Email verification step
The email verification step SHALL set a pending verification cookie `__Host-idp_verify` (host-only,
`Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/email`. The cookie SHALL be encrypted
and authenticated under the key encryption key, SHALL name the user, the password hash that was verified
if a password was, the authentication methods and passkey kinds of the sign-in and the return target, and SHALL expire 30
minutes after it was set; no session SHALL exist for it. Entering the step SHALL send the user a
verification email under the verification rules. `/login/email` SHALL say that a message was sent to the
user's address, shown masked, and SHALL offer entering the code from it, following its link instead, and
sending a new message. A correct code SHALL mark the email verified, clear the pending cookie and create
the session as sign-in does, with the methods and passkey kinds the cookie names and, as its authentication time, the time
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

#### Scenario: Passkey kind kept
- **WHEN** carl, whose email is not verified, signs in with his synced passkey with user verification and then posts the code from his verification email
- **THEN** the session's methods are `hwk mfa` and its passkey kinds `synced-uv`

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

#### Scenario: Over-long reset token
- **WHEN** `/password/reset` is posted with a token of 1 000 characters and two different new passwords
- **THEN** the page says the link is invalid or has expired, does not contain the token, and no reset is looked up

#### Scenario: Over-long forgot-password name
- **WHEN** a name of 300 characters is posted to `/password/forgot`
- **THEN** the page is the same as for any other name and no user is looked up

#### Scenario: Largest passkey answer
- **WHEN** alice, who has 20 passkeys each with a credential id of 1023 bytes, answers the second-factor step with one of them
- **THEN** the answer is accepted

### Requirement: Sign-in events audited
The binary SHALL record an audit event for every completed sign-in (`signin.success`), every failed
password, passkey, second-factor or email verification code check of an attempt the throttle admitted
(`signin.failure`), every self-service password-reset request the throttle admitted
(`user.password.reset.request`), and a refusal by the throttle (`signin.throttled`) when one of the keys
refusing it has not been refused since its last admitted attempt. Input refused before the throttle is
asked SHALL record nothing. An event SHALL target the user when the entered name, the pending sign-in,
the passkey or the session resolves to one, and SHALL have no target otherwise. Its actor SHALL be the user for a completed sign-in and for a
signed-in user's own request, and anonymous otherwise. Its detail SHALL name the step and MAY name the
reason or the factor; it SHALL NOT contain the entered name, a password, code, token, link or cookie.
A completed sign-in's event SHALL be recorded in the transaction that creates the session; any other
event that cannot be recorded SHALL be logged and SHALL NOT change the response. Recording SHALL NOT
make the responses or their timing differ where the sign-in and reset rules require them to be the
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
- **WHEN** bob posts a wrong code to `/login/email`
- **THEN** a `signin.failure` event targets bob with the step `email_code`

#### Scenario: Throttle refusals recorded once
- **WHEN** ten sign-ins for `alice` are refused with 429 within the delay after her fifth failure
- **THEN** one `signin.throttled` event targets alice

#### Scenario: Self-service reset request
- **WHEN** `alice` is submitted to `/password/forgot`
- **THEN** a `user.password.reset.request` event targets alice with an anonymous actor and `{"via":"forgot"}`, and the page is the same as for an unknown name

#### Scenario: Refused before the throttle
- **WHEN** bob posts an empty code to `/login/email` twenty times
- **THEN** no `signin.failure` event is recorded for these posts

### Requirement: Passkey use
A passkey SHALL be a security key when its stored backup-eligible flag is off and a synced passkey when
it is on; the flag SHALL be the one the authenticator gave at registration, unchecked by attestation, so
that the kind is the authenticator's own claim. An answer of a passkey SHALL be of its passkey's kind,
with or without user verification by that answer's signed authenticator data. The sign-in policy's
passkey uses SHALL give each of the four kinds of answer a use: sign-in, second factor or none, in
descending order; an answer with user verification SHALL count at least as much as an answer of the
same passkey without. The passkey uses that govern a ceremony SHALL be those of the sign-in policy that
governs its return target, the default's where none governs it; registration SHALL be governed by the
default's. An answer SHALL be accepted only when its use reaches the ceremony's need: sign-in for
passwordless sign-in, second factor for the second-factor step and the step-up, and any use other than
none for registration; the idp SHALL decide by the passkey uses in force when the answer arrives,
before recording any use of the passkey, resetting any failure count or creating a session. A ceremony
SHALL offer only passkeys whose answer with user verification would reach its need, and SHALL NOT be
offered where none would. The user verification requested of the authenticator SHALL be `required`
where no offered kind reaches the need without user verification, and for passwordless sign-in where
its return target demands a second factor; `discouraged` at the second-factor step and the step-up
where every offered passkey reaches it without; and `preferred` otherwise.

#### Scenario: Built-in uses
- **WHEN** no sign-in policy sets a passkey use and alice's security key answers the passwordless sign-in without user verification
- **THEN** the answer is refused, and the same key's answer at the second-factor step is accepted

#### Scenario: Synced passkey only as second factor for a client
- **WHEN** hr's effective `passkey_synced_uv` is `second-factor`, and alice's synced passkey answers with user verification on `/login?return=/oauth2/authorize?client_id=hr…`
- **THEN** the answer is refused as for an unknown passkey, and no session is created

#### Scenario: Not offered where nothing qualifies
- **WHEN** wiki's effective `passkey_key_uv` and `passkey_key` are `none`, and bob, whose only passkey is a security key, reaches the second-factor step of a sign-in to wiki
- **THEN** the step offers no passkey

#### Scenario: Verification never counts less
- **WHEN** the default's `passkey_key` is `sign-in` and its `passkey_key_uv` is `second-factor`, and alice's security key answers the passwordless sign-in with user verification
- **THEN** the answer is accepted

#### Scenario: Use lowered after the challenge
- **WHEN** a passwordless challenge was issued while the default's `passkey_synced_uv` was `sign-in`, it is then set to `second-factor`, and alice's synced passkey answers with user verification
- **THEN** no session is created and the passkey's last use is not recorded

#### Scenario: Verification required where a second factor is demanded
- **WHEN** the default and wiki both require a second factor and let `key` and `key-uv` sign in
- **THEN** the passkey sign-in of `/login?return=/oauth2/authorize?client_id=wiki…` and of `/login?return=/admin/` requests user verification as `required`, and that of `/login?return=/profile/` as `preferred`

#### Scenario: Verification required by the request
- **WHEN** crm demands no second factor, its effective `passkey_key` is `sign-in`, and its authorization request carries `acr_values=mfa`
- **THEN** the passkey sign-in of `/login` with that request as return target requests user verification as `required`

#### Scenario: Touch only where enough
- **WHEN** the default sets no passkey use and alice, whose passkeys are a security key and a synced passkey, reaches the second-factor step of a sign-in to My profile
- **THEN** both passkeys are offered and user verification is requested as `discouraged`

#### Scenario: Configured use
- **WHEN** the binary starts with `IDP_SETTING_PASSKEY_SYNCED=none` and alice answers the second-factor step of a sign-in to My profile with her synced passkey without user verification
- **THEN** the answer is refused and no session is created

#### Scenario: Configured use refused
- **WHEN** the settings file sets `default.passkey_key: always`
- **THEN** the binary refuses to start and the message names `default.passkey_key`

### Requirement: Step-up
`GET /login/mfa` with a valid session, a `return` target and no valid pending sign-in SHALL serve the
step-up for that target, taken under the return target rules. What the target demands SHALL be what the sign-in policy that governs it
demands, with, for an authorization request carrying `acr_values=mfa`, a second factor. Where no policy
governs the target or the session meets the demand, the response SHALL redirect to the target; where the
session does not hold the password, to `/login` with the target as return target. Otherwise the page
SHALL offer exactly the user's factors that would meet the demand: a TOTP code and a recovery code while
any remains, except where a passkey is demanded, and the passkeys whose use reaches second factor; it
SHALL say what the application requires, naming the administration for the admin app's target on either
host, and SHALL offer signing in again through `/login` and, where only a passkey is offered, a link to
`/profile/security`. `POST /login/mfa` SHALL decide the demand
again in the same way. A correct factor SHALL complete the step-up by a new session of the same user
with the old session's authentication time, its methods and passkey kinds those of the old session
together with the factor's, replacing the old session as a sign-in does, and SHALL redirect to the
target. A passkey answer SHALL be accepted only for a challenge the step-up issued to that session. A
wrong factor SHALL be answered with 401 and change nothing. The step-up SHALL be throttled,
counted and audited as the second-factor step; a completed step-up SHALL be counted and audited as a
completed sign-in, its event marked as a step-up.

#### Scenario: Second factor added
- **WHEN** crm's effective policy requires a second factor, alice's session's methods are `pwd`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session is replaced by one with the methods `pwd otp mfa` and the same authentication time, and the response redirects to the authorization request

#### Scenario: Only qualifying passkeys
- **WHEN** hr requires a passkey and does not accept synced passkeys in any use, and alice, holding a session with the methods `pwd` and having a synced passkey and a security key, opens the step-up for hr
- **THEN** the page offers only her security key

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to the step-up
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Nothing to step up
- **WHEN** alice's session meets crm's policy and she opens `/login/mfa?return=/oauth2/authorize?client_id=crm…`
- **THEN** the response redirects to the authorization request

#### Scenario: Passkey alone cannot step up
- **WHEN** alice's session's methods are `hwk mfa` from a synced passkey that hr accepts only as second factor, and she opens the step-up for hr
- **THEN** the response redirects to `/login` with hr's authorization request as return target

#### Scenario: Passkey without user verification cannot step up
- **WHEN** wiki's effective policy requires a second factor and lets `key` sign in, and alice, holding a session with the methods `hwk` and the passkey kinds `key`, opens the step-up for wiki's request with `max_age=3600`
- **THEN** the response redirects to `/login` with that request as return target, and that page says that two-step sign-in is required and requests user verification as `required` for its passkey sign-in

#### Scenario: Administration on the admin host
- **WHEN** `IDP_ADMIN_URL` is set, the default requires a second factor, and alice, holding a session with the methods `pwd` and having a TOTP secret, opens the step-up for the built-in admin client's authorization request
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Sign-ins kept
- **WHEN** alice holds a code-flow sign-in of wiki made in her session and completes a step-up for crm
- **THEN** wiki's next refresh succeeds

#### Scenario: Passkey challenge of another session
- **WHEN** alice posts to the step-up in one browser a passkey answer to a challenge the step-up issued to her session in another browser
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Step-up audited
- **WHEN** alice completes a step-up with her passkey
- **THEN** one `signin.success` event targets alice, records the methods and passkey kinds of the new session and marks it as a step-up

### Requirement: Former passkey level setting
`IDP_PASSKEY_LEVEL` SHALL configure nothing but SHALL still be validated: a value other than `none`,
`second-factor` or `sign-in` SHALL refuse the start naming it. When it is set and neither the stored
default nor configuration sets any passkey use, the binary SHALL, at start and once, store in the default
the uses that value stands for — `none`: second factor with user verification and none without;
`second-factor`: sign-in with user verification and second factor without; `sign-in`: sign-in for all
four — recording one `policy.update` event by the system. Whenever it is set, the binary SHALL log a
warning naming `IDP_PASSKEY_LEVEL` and saying that it is no longer used, in place of the warning about
unknown variables.

#### Scenario: Migrated once
- **WHEN** the binary starts with `IDP_PASSKEY_LEVEL=none` and the stored default sets no passkey use
- **THEN** the default's `passkey_key_uv` and `passkey_synced_uv` are `second-factor` and its `passkey_key` and `passkey_synced` are `none`, one `policy.update` event records it, and a warning names `IDP_PASSKEY_LEVEL`

#### Scenario: Not migrated over a stored table
- **WHEN** the default's `passkey_synced` was set to `none` in the admin app and the binary restarts with `IDP_PASSKEY_LEVEL=sign-in`
- **THEN** the default's passkey uses are unchanged, no event is recorded, and a warning names `IDP_PASSKEY_LEVEL`

#### Scenario: Invalid former level
- **WHEN** the binary starts with `IDP_PASSKEY_LEVEL=pin`
- **THEN** it exits non-zero and the message names `IDP_PASSKEY_LEVEL`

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
- **WHEN** alice signs in from jellyfin's validated request and is sent to `/login/mfa`, bob is sent to `/login/email` from it, or carol's session is stepped up at `/login/mfa?return=` that request
- **THEN** that page shows the band for `Jellyfin`, read as "Signing in to Jellyfin"

#### Scenario: Sign-up pages
- **WHEN** nina opens `/signup` with jellyfin's validated request as return target, and later the link of the sign-up message she requested there
- **THEN** both pages show the band for `Jellyfin`, read as "Creating an account for Jellyfin"

#### Scenario: Pages without a band
- **WHEN** `/login` without a return target, `/login?return=/profile/`, `/password/forgot?return=/oauth2/authorize?client_id=jellyfin…`, the page an email verification link opens, or the sign-out confirmation for jellyfin is served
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

### Requirement: Sign-in page for a session that falls short
`GET /login` SHALL say above the form why a browser whose valid session does not hold the password is
asked to sign in, when that session does not meet what the return target demands, as the step-up
decides it, naming the administration for the admin app's target and the application otherwise: where a second factor is
demanded and a passkey of the session would sign in under the target's passkey uses with user
verification, that two-step sign-in is required, that a passkey with user verification or the password meets it, and that a security
key without a PIN needs one set; otherwise, that the
session's passkey is not accepted alone. A target that no sign-in policy governs, a session that meets
the demand and a session that holds the password SHALL get no such text. The session SHALL be kept.

#### Scenario: Passkey without user verification for a client requiring a second factor
- **WHEN** wiki's effective policy requires a second factor and lets `key` sign in, and alice, holding a session with the methods `hwk` and the passkey kinds `key`, opens `/login?return=/oauth2/authorize?client_id=wiki…`
- **THEN** the page says that the application requires two-step sign-in and that a passkey with its PIN or biometric or the password meets it, and her session remains valid

#### Scenario: Admin app after a profile sign-in without user verification
- **WHEN** `IDP_ADMIN_URL` is unset, the default requires a second factor and lets `key` sign in, and alice, signed in to My profile with her security key without user verification, is sent from `/admin/` to `/login?return=/admin/`
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Admin host
- **WHEN** `IDP_ADMIN_URL` is set, the default requires a second factor, and alice's session with the methods `hwk` and the passkey kinds `key` reaches `/login` with the built-in admin client's authorization request as return target
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Passkey accepted alone only with user verification
- **WHEN** wiki's effective policy requires a second factor, its `passkey_key` is `second-factor` and its `passkey_key_uv` is `sign-in`, and alice, holding a session with the methods `hwk` and the passkey kinds `key` from My profile, opens `/login` with wiki's authorization request as return target
- **THEN** the page says that the application requires two-step sign-in and that a passkey with its PIN or biometric or the password meets it

#### Scenario: Passkey not accepted alone
- **WHEN** hr's effective `passkey_synced_uv` is `second-factor` and alice, holding a session with the methods `hwk mfa` and the passkey kinds `synced-uv`, opens `/login` with hr's authorization request as return target
- **THEN** the page says that her passkey is not accepted alone by the application

#### Scenario: Forced sign-in without a shortfall
- **WHEN** alice's session with the methods `hwk mfa` and the passkey kinds `key-uv` meets wiki's policy and wiki's request carries `prompt=login`
- **THEN** `/login` shows no such text

#### Scenario: Profile
- **WHEN** alice, holding a session with the methods `hwk` and the passkey kinds `key`, opens `/login?return=/profile/`
- **THEN** the page shows no such text

