## MODIFIED Requirements

### Requirement: Sign-in
`GET /login` SHALL show a form taking a username or email and a password. `POST /login` SHALL succeed
only for an active user whose password matches. Every failure (unknown name, wrong password, inactive
user, no password set) SHALL produce the same response and SHALL take comparable time. A successful
sign-in SHALL create a new session, end the session the request carried if any, and redirect to the
return target.

#### Scenario: Sign-in by email
- **WHEN** alice posts `Alice@Example.org` and her password to `/login`
- **THEN** a new session cookie is set and the response redirects to `/profile/`

#### Scenario: Disabled user
- **WHEN** a disabled user posts the correct password
- **THEN** the response is the same as for an unknown username and no session is created

#### Scenario: Session rotated
- **WHEN** a request carrying a valid session cookie signs in again
- **THEN** the old session no longer exists and the response sets a different cookie value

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

### Requirement: Password reset
`/password/forgot` SHALL take a username or email and SHALL answer identically whether or not it names an
active user, in content and in timing. For an active user it SHALL email a link to `/password/reset`
carrying a 256-bit token stored only as its SHA-256 hash, valid for 30 minutes, usable once and only while
the user is active. A user SHALL have at most one valid token: a new one replaces the old. A change of the
user's email address SHALL invalidate the pending token. At most one reset email per user SHALL be sent
per minute, whoever requests it. Setting a password through the link SHALL end every session of the user.
The same email SHALL be sendable on behalf of an administrator, who never sees the token or the password.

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

#### Scenario: Email changed
- **WHEN** alice's email is changed after she requested a reset and the link is then submitted
- **THEN** it is refused as an invalid or expired link

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, and the
current-password checks of a password change per user and per client address; password-reset requests SHALL be counted per client
address. An attempt SHALL be counted when it is admitted, so that concurrent attempts cannot pass together.
After five counted failures of a key, the next attempt on it SHALL be refused without checking the
password, with status 429, until a delay has passed since the last counted attempt: one second after the
fifth, doubling with each further one, up to one minute for an account and fifteen minutes for an address.
A success SHALL clear the account's count and SHALL NOT add to the address's. A count SHALL be forgotten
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

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on the session (sign-out) SHALL also carry a token bound to that session, and SHALL be refused with
403 without a matching one. The sign-in and password-reset forms SHALL be protected by the cross-origin
check only, whether or not the request carries a session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

## REMOVED Requirements

### Requirement: Account page
**Reason**: The server-rendered `/account` page is replaced by the profile app (`/profile/`) and its
self-service API (`/api/me/…`); everything a signed-in user sees about themselves lives there.
**Migration**: Password change and the session overview move to the profile capability's "Password change"
and "Own sessions" requirements with the same rules; `GET /account` redirects to `/profile/`.
