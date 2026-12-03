## MODIFIED Requirements

### Requirement: Sign-in
`GET /login` SHALL show a form taking a username or email and a password, and the passkey sign-in.
`POST /login` SHALL succeed only for an active user whose password matches. Every failure (unknown name,
wrong password, inactive user, no password set) SHALL produce the same response and SHALL take comparable
time. A successful sign-in of a user without a second factor SHALL create a new session, end the session
the request carried if any, and redirect to the return target. A successful password check of a user with
a second factor SHALL create no session and SHALL continue with the second-factor step.

#### Scenario: Sign-in by email
- **WHEN** alice, who has no second factor, posts `Alice@Example.org` and her password to `/login`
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

### Requirement: Sign-in throttle
Sign-in attempts SHALL be counted in memory per account name as entered and per client address, TOTP and
recovery-code attempts per user and per client address, passkey answers per client address, and the
current-password checks of a password change per user and per client address; password-reset requests
SHALL be counted per client address. An attempt SHALL be counted when it is admitted, so that concurrent
attempts cannot pass together. After five counted failures of a key, the next attempt on it SHALL be
refused without checking the password, code or passkey, with status 429, until a delay has passed since
the last counted attempt: one second after the fifth, doubling with each further one, up to one minute for
an account name or a password change, and fifteen minutes for a user's second-factor count and for an
address. A success SHALL clear the count of the key it succeeded on and SHALL NOT add to the address's; a
correct password SHALL NOT clear the user's second-factor count. A user's second-factor count SHALL be
forgotten only on a success or 24 hours after its last counted attempt; any other count SHALL be forgotten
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

#### Scenario: Second-factor guesses
- **WHEN** a sixth TOTP code for alice arrives at `/login/mfa` within one second of the fifth wrong one
- **THEN** it is refused with 429 without the code being checked

#### Scenario: Second-factor count kept
- **WHEN** an hour after ten wrong TOTP codes for alice another wrong code arrives, and then another at once
- **THEN** the second is refused with 429

### Requirement: Cross-site request forgery
Every request with a method other than GET, HEAD or OPTIONS to the pages SHALL be refused with 403 when
the browser marks it as cross-origin (`Sec-Fetch-Site`, or `Origin` not matching the host). The form that
acts on the session (sign-out) SHALL also carry a token bound to that session, and SHALL be refused with
403 without a matching one. The sign-in, second-factor, passkey sign-in and password-reset forms SHALL be
protected by the cross-origin check only, whether or not the request carries a session.

#### Scenario: Cross-site post
- **WHEN** `POST /login` arrives with `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403

#### Scenario: Cross-site second factor
- **WHEN** `POST /login/mfa` arrives with a valid pending sign-in and `Sec-Fetch-Site: cross-site`
- **THEN** it is refused with 403 and no session is created

#### Scenario: Missing form token
- **WHEN** a signed-in user's `POST /logout` carries no CSRF token
- **THEN** it is refused with 403 and the session still exists

### Requirement: Page responses
Every server-rendered page SHALL be sent with `Cache-Control: no-store`, `Referrer-Policy: no-referrer`,
`X-Content-Type-Options: nosniff` and a Content-Security-Policy allowing only the idp's own stylesheet and
no framing. It SHALL allow no scripts, except that the sign-in page and the second-factor page SHALL allow
scripts from the idp itself, and no inline script. Without scripts, every sign-in method except passkeys
SHALL work.

#### Scenario: Reset page
- **WHEN** `/password/reset?token=…` is served
- **THEN** the response carries `Referrer-Policy: no-referrer` and `Cache-Control: no-store`, and its Content-Security-Policy allows no script

#### Scenario: Sign-in page
- **WHEN** `/login` is served
- **THEN** its Content-Security-Policy contains `script-src 'self'` and no `'unsafe-inline'`

## ADDED Requirements

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check of such a user, the response SHALL set a pending sign-in cookie `__Host-idp_mfa`
(host-only, `Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/mfa`. The cookie SHALL be
encrypted and authenticated under the key encryption key, SHALL name the user, the password hash that was
verified and the return target, and SHALL expire five minutes after the password check; no session or
other server-side state SHALL exist for it. `/login/mfa` SHALL offer exactly the factors the user has: a
TOTP code, a passkey, a recovery code while any remains. A correct factor SHALL create the session as
sign-in does, clear the pending cookie and redirect to the return target. A wrong factor SHALL be answered
with 401 and no session. A pending sign-in that is missing, expired or altered, whose user is no longer
active, or whose user's password changed since SHALL create no session; `GET /login/mfa` without a valid
pending sign-in SHALL redirect to `/login`.

#### Scenario: TOTP accepted
- **WHEN** alice, after her password, posts the current code of her authenticator app to `/login/mfa`
- **THEN** a session is created, the pending cookie is cleared and the response redirects to the return target

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to `/login/mfa`
- **THEN** the response is 401 and no session is created

#### Scenario: Expired
- **WHEN** alice posts a correct code six minutes after her password
- **THEN** no session is created and she is sent to `/login`

#### Scenario: Password reset meanwhile
- **WHEN** alice's password is reset between her password step and her correct code
- **THEN** no session is created

### Requirement: Passkey sign-in
`/login` SHALL offer signing in with a passkey without a username or password. The idp SHALL accept the
passkey's answer only for a challenge it issued within the last five minutes, for its own relying party ID
and origin, with user verification, from a passkey registered to an active user. Acceptance SHALL create a
session as sign-in does, without the password and without the second-factor step, and redirect to the
return target the sign-in page was opened with. Every failure SHALL produce the same response and create no
session.

#### Scenario: Passwordless
- **WHEN** alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge
- **THEN** a session is created whose methods are `hwk mfa`

#### Scenario: Return target kept
- **WHEN** alice signs in with a passkey on `/login?return=/profile/security`
- **THEN** the response redirects to `/profile/security`

#### Scenario: Disabled user's passkey
- **WHEN** a disabled user's passkey signs a valid challenge
- **THEN** no session is created and the response is the same as for an unknown passkey

### Requirement: Authentication methods
A session SHALL record the methods its user signed in with: `pwd` for a password alone; `pwd otp mfa` for
a password and a TOTP or recovery code; `pwd hwk mfa` for a password and a passkey; `hwk mfa` for a passkey
alone. The session's authentication level SHALL be `mfa` when its methods contain `mfa`, and `pwd`
otherwise.

#### Scenario: Password only
- **WHEN** a user without a second factor signs in with the password
- **THEN** the session's methods are `pwd` and its level is `pwd`

#### Scenario: Recovery code
- **WHEN** alice completes the second-factor step with a recovery code
- **THEN** the session's methods are `pwd otp mfa` and its level is `mfa`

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
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as discoverable credentials,
with user verification required and no attestation checked. The idp SHALL store per passkey a name of 1 to
64 characters, the credential id, the public key, the signature counter and the backup flags, and SHALL
NOT store any private key. A user SHALL have at most 20 passkeys. A credential id SHALL be registered at
most once. An answer whose signature counter does not exceed a non-zero stored counter SHALL be refused,
and a passkey's last use SHALL be recorded.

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
