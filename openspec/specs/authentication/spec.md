# authentication Specification

## Purpose
How users prove their identity to the idp: password storage and verification, server-rendered login and account pages, sessions, throttling, password resets and the mail that carries them.
## Requirements
### Requirement: Password storage
A user SHALL have at most one password, stored only as an Argon2id hash (m=19456 KiB, t=2, p=1) of
HMAC-SHA256 of the password keyed with the pepper, in PHC string format naming the pepper by an id
derived from it. A user without a stored hash SHALL NOT be able to sign in with a password. A new
password SHALL be at least 12 and at most 1024 characters long, with no composition rules. When a
sign-in succeeds against a hash made with other parameters or another pepper than the current ones, the
hash SHALL be replaced by one made with the current ones, unless the stored hash changed in the meantime.

#### Scenario: Short password
- **WHEN** a user sets the password `correct-hor` (11 characters)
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
`GET /login` SHALL show a form taking a username or email and a password. `POST /login` SHALL succeed
only for an active user whose password matches. Every failure (unknown name, wrong password, inactive
user, no password set) SHALL produce the same response and SHALL take comparable time. A successful
sign-in SHALL create a new session, end the session the request carried if any, and redirect to the
return target.

#### Scenario: Sign-in by email
- **WHEN** alice posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/account`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** a request carrying a valid session cookie signs in again
- **THEN** the old session no longer exists and the response sets a different cookie value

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
`/account`. The redirect SHALL carry the accepted value unchanged.

#### Scenario: Foreign target
- **WHEN** `/login?return=//evil.example/` is signed in through
- **THEN** the response redirects to `/account`

#### Scenario: Backslash behind a dot segment
- **WHEN** `/login?return=/./%5Cevil.example` is signed in through
- **THEN** the response redirects to `/account`

#### Scenario: Own path with a query
- **WHEN** `/login?return=/oauth2/authorize?client_id=wiki` is signed in through
- **THEN** the response redirects to `/oauth2/authorize?client_id=wiki`

### Requirement: Root page
`GET /` SHALL redirect to `/account` when the request carries a valid session and to `/login`
otherwise.

#### Scenario: Not signed in
- **WHEN** `GET /` arrives without a session cookie
- **THEN** the response redirects to `/login`

### Requirement: Sign-out
`GET /logout` SHALL show a confirmation form; `POST /logout` SHALL end the request's session, clear the
cookie and redirect to `/login`.

#### Scenario: Sign-out
- **WHEN** a signed-in user posts the sign-out form
- **THEN** the session no longer exists and the cookie is cleared

### Requirement: Account page
`/account` SHALL require a session and redirect to `/login?return=/account` without one. It SHALL let the
user change their password, which SHALL require the current password and SHALL end every other session
of the user and invalidate any pending reset link. It SHALL list the user's sessions with authentication time, last use, client address and
user agent, marking the current one, and SHALL let the user end any of them; ending another user's
session SHALL NOT be possible.

#### Scenario: Wrong current password
- **WHEN** alice submits a password change with a wrong current password
- **THEN** the change is refused and her password and sessions are unchanged

#### Scenario: Password changed
- **WHEN** alice changes her password while she has two other sessions
- **THEN** the other two sessions end and the current one stays

#### Scenario: Foreign session id
- **WHEN** alice posts the id of bob's session to the end-session form
- **THEN** bob's session is unchanged

### Requirement: Password reset
`/password/forgot` SHALL take a username or email and SHALL answer identically whether or not it names an
active user, in content and in timing. For an active user it SHALL email a link to `/password/reset`
carrying a 256-bit token stored only as its SHA-256 hash, valid for 30 minutes, usable once and only while
the user is active. A user SHALL have at most one valid token: a new one replaces the old. At most one
reset email per user SHALL be sent per minute, whoever requests it. Setting a password through the link
SHALL end every session of the user. The same email SHALL be sendable on behalf of an administrator, who
never sees the token or the password.

#### Scenario: Unknown address
- **WHEN** `nobody@example.org` is submitted to `/password/forgot`
- **THEN** the page is the same as for a known address and no email is sent

#### Scenario: Token used twice
- **WHEN** a reset link sets a password and is then submitted again
- **THEN** the second submission is refused as an invalid or expired link

#### Scenario: Disabled user's link
- **WHEN** alice is disabled after requesting a reset and the link is then submitted
- **THEN** it is refused as an invalid or expired link

#### Scenario: Replaced token
- **WHEN** alice requests two resets two minutes apart
- **THEN** only the link in the second email works

### Requirement: Password writes audited
Every write of a password hash (change, reset, rehash) SHALL record an audit event in the same
transaction, naming the user and how the password was set, and SHALL NOT include the hash or the
password.

#### Scenario: Reset recorded
- **WHEN** alice sets a password through a reset link
- **THEN** a `user.password.set` event targets alice with detail `{"via":"reset"}`

### Requirement: Bootstrap administrator's password
When the bootstrap creates the first administrator, the binary SHALL email that user a set-password link
with the properties of a reset link. The link SHALL NOT be logged. A failure to send SHALL be logged and
SHALL NOT stop the binary.

#### Scenario: First start
- **WHEN** the binary starts against an empty database with the bootstrap settings
- **THEN** an email to the bootstrap address carries a `/password/reset` link and the log does not contain its token

### Requirement: Sign-in throttle
Sign-in attempts and current-password checks on the account page SHALL be counted in memory per account
name as entered and per client address; password-reset requests SHALL be counted per client address. An
attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass together. After
five counted failures of a key, the next attempt on it SHALL be refused without checking the password,
with status 429, until a delay has passed since the last counted attempt: one second after the fifth,
doubling with each further one, up to one minute for an account and fifteen minutes for an address. A
success SHALL clear the account's count and SHALL NOT add to the address's. A count SHALL be forgotten
fifteen minutes after its delay has run out. Accounts SHALL NOT be locked.

#### Scenario: Sixth attempt too soon
- **WHEN** a sixth sign-in for `alice` arrives within one second of the fifth failure
- **THEN** it is refused with 429 without the password being checked

#### Scenario: Parallel attempts
- **WHEN** ten sign-ins for `alice` arrive at once after five failures and the delay has passed
- **THEN** one password is checked and the others are refused with 429

#### Scenario: After the delay
- **WHEN** the correct password for `alice` arrives after the delay has passed
- **THEN** the sign-in succeeds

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
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The forms
that act on the session (sign-out and the account page) SHALL also carry a token bound to that session,
and SHALL be refused with 403 without a matching one. The sign-in and password-reset forms SHALL be
protected by the cross-origin check only, whether or not the request carries a session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /account/password` carries no CSRF token
- **THEN** it is refused with 403 and nothing changes

### Requirement: Email delivery
Email SHALL be sent over SMTP to the server named by the required `IDP_SMTP_URL`: `smtps://` for implicit
TLS, `smtp://` for STARTTLS, which SHALL be required unless the URL carries `?tls=none`; `tls=none`
together with credentials SHALL be refused at start. The sender SHALL be `IDP_MAIL_FROM`, by default
`noreply@` followed by the host name of `IDP_PUBLIC_URL` without port. Messages SHALL be plain text from templates embedded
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
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheet,
no scripts and no framing.

#### Scenario: Reset page
- **WHEN** `/password/reset?token=…` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`

