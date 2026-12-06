## MODIFIED Requirements

### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods, the factor kinds of the sign-in
under the `oidc` sign-in policy, when the sign-in or its last step-up last proved or enrolled a factor
the user holds (for a user holding no second factor, the time of the sign-in's last factor) and, for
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
- **WHEN** bob, who holds no second factor, signs in with his password
- **THEN** his session records when the password was checked

### Requirement: Sign-out
`GET /logout` SHALL show a confirmation form; `POST /logout` SHALL end the request's session, and with
it every admin session made from it, clear the session cookie and the admin session cookie of the base
host, and redirect to `/login`.

#### Scenario: Sign-out
- **WHEN** a signed-in user posts the sign-out form
- **THEN** the session no longer exists and the cookie is cleared
