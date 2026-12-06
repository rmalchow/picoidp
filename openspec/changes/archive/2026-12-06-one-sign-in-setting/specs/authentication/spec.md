## MODIFIED Requirements

### Requirement: Sign-in
Signing in SHALL ask for the name first. `GET /login` SHALL show a form taking only a username or email,
and, while passkeys can sign in on their own, the passkey sign-in. `POST /login` with a name and no password SHALL do the same work for every name,
without looking the name up, SHALL be counted on the first page's own limit of the sign-in throttle, and
SHALL answer every name alike: a sealed, host-only, Secure, HttpOnly cookie of one size whatever the
name, holding the name for 15 minutes, and a redirect to `/login/password` carrying the return target.
`GET /login/password` SHALL show the same page for every name but for the name itself: the name with a
link back to the first page ("Not you?"), a hidden field holding the name with
`autocomplete="username"`, a password field, the passkey sign-in on the same condition, and "Forgot your password?". Without a
valid name cookie, `/login/password` SHALL redirect to `/login` with the return target. `POST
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
create no session and SHALL continue with the second-factor step. Every success SHALL clear the name
cookie. Completing a sign-in SHALL, for a user whose email is verified, create a new session, end the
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

#### Scenario: Name first
- **WHEN** `alice` alone is posted to `/login` with the return target `/profile/`
- **THEN** a name cookie is set, the response redirects to `/login/password?return=%2Fprofile%2F`, and no user is looked up

#### Scenario: Same answer for every name
- **WHEN** `alice`, `nobody` and a name of 254 characters are each posted alone to `/login`
- **THEN** the three responses have the same status and redirect, and their name cookies have the same length

#### Scenario: Password page
- **WHEN** the password page is served for `alice` and for `nobody`
- **THEN** both pages are the same but for the name, and each holds the name in a hidden field with `autocomplete="username"` and offers "Not you?"

#### Scenario: Password on the second page
- **WHEN** alice, who has no second factor and a verified email, posts her password to `/login/password` with her name cookie
- **THEN** a new session cookie is set, the name cookie is cleared and the response redirects to the return target

#### Scenario: Wrong password on the second page
- **WHEN** a wrong password is posted to `/login/password` for `alice`, and any password for `nobody`
- **THEN** both are answered with the password page and the same message, with status 401

#### Scenario: No name
- **WHEN** `/login/password?return=%2Fprofile%2F` is requested without a name cookie, or with an expired one
- **THEN** the response redirects to `/login?return=%2Fprofile%2F`

#### Scenario: Account without a password
- **WHEN** `carl`, who has no password, and any password are posted together to `/login`
- **THEN** the response is the same as for a wrong password and no email is sent


### Requirement: Sessions
A session SHALL be identified by a cookie `__Host-idp_session` (host-only, `Path=/`, Secure, HttpOnly,
SameSite=Lax) holding 256 random bits; the database SHALL store only its SHA-256 hash. A session SHALL
record the user, the authentication time, the authentication methods, the level of the sign-in under
the `oidc` sign-in policy and, for the user's own overview, the client address and user agent. A session
SHALL end when it has been idle longer than `IDP_SESSION_IDLE_TIMEOUT` (default 8h), when
`IDP_SESSION_MAX_AGE` (default 168h) has passed since authentication, when its user is no longer active,
when its user is deleted, or when it was made without a password and passkeys may no longer sign in on
their own; a session ended this way SHALL NOT become valid again when the user is re-enabled. A session
found ended on use SHALL be deleted; the others SHALL be deleted by a periodic purge.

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

#### Scenario: Level recorded
- **WHEN** alice signs in with her password and the current code of her authenticator app
- **THEN** her session records the level `second-factor`

### Requirement: Authentication methods
A session SHALL record the methods its user signed in with: `pwd` for a password alone; `pwd otp mfa` for
a password and a TOTP or recovery code; `pwd hwk mfa` for a password and a passkey; `hwk mfa` for a passkey
alone, which signs in only with user verification; after a step-up, the methods of the session stepped up
and of the factor added, with `mfa`, in the order `pwd`, `otp`, `hwk`, `mfa`. The methods SHALL be shown
and put into tokens, and SHALL decide nothing but which sessions and grants were made without a password.
A completed sign-in's audit event SHALL name the methods, the level and, for a passkey answer, its kind:
`key-uv`, `key`, `synced-uv` or `synced`, a security key being a passkey whose stored backup-eligible
flag is off and a synced passkey one whose flag is on.

#### Scenario: Password only
- **WHEN** a user without a second factor signs in with the password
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

### Requirement: Second-factor step
A user SHALL have a second factor when they have a TOTP secret or at least one passkey. After a successful
password check of such a user, the response SHALL set a pending sign-in cookie `__Host-idp_mfa`
(host-only, `Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/mfa`. The cookie SHALL be
encrypted and authenticated under the key encryption key, SHALL name the user, the password hash that was
verified, the return target and whether only a passkey completes it, and SHALL expire five minutes after
the password check; no session or other server-side state SHALL exist for it. Only a passkey SHALL
complete it when, at the password check, the return target needs the level `passkey` and the user has a
passkey; the level a return target needs SHALL be, for an authorization request, that of the `oidc`
sign-in policy; for a path of the admin app on the same host, the bar; and for any other, none.
`/login/mfa` SHALL offer exactly the factors the user has: a TOTP code, every passkey, a recovery code
while any remains; where only a passkey completes the sign-in, it SHALL offer only the passkeys, say
that the application requires one (the administration, for a path of the admin app), refuse any other
factor as wrong, and offer a way out that ends the pending sign-in and leads to `/login` with
`/profile/security` as return target. A correct factor SHALL clear the pending cookie and complete the
sign-in as sign-in does, at the level `second-factor` for a TOTP or recovery code and `passkey` for a
passkey. A wrong factor SHALL be answered with 401 and no session. A pending sign-in that is missing,
expired or altered, whose user is no longer active, or whose user's password changed since SHALL create
no session; `GET /login/mfa` without a valid pending sign-in SHALL serve the step-up where it applies, and
SHALL otherwise redirect to `/login`.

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
- **THEN** the pending cookie is cleared and the response redirects to `/login?return=/profile/security`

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
- **THEN** no session is created and the response redirects to `/login/email`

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

### Requirement: Passkeys
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as
discoverable credentials, with no attestation checked. Registration SHALL accept every answer, with or
without user verification. The user verification requested of the authenticator SHALL be `required` for
the passkey sign-in, `discouraged` at the second-factor step and the step-up, and `preferred` at
registration. The idp SHALL store per passkey a name of 1 to 64 characters, the credential id, the public
key, the signature counter and the backup flags, and SHALL NOT store any private key. A user SHALL have
at most 20 passkeys. A credential id SHALL be registered at most once. An answer whose backup-eligible
flag differs from the stored one, or whose signature counter does not exceed a non-zero stored counter,
SHALL be refused, and a passkey's last use SHALL be recorded.

#### Scenario: Security key without a PIN
- **WHEN** alice registers a security key that answers without user verification
- **THEN** the passkey is registered, the second-factor step requests `discouraged` and accepts it, and the passkey sign-in refuses it

#### Scenario: User verification requested
- **WHEN** `passkey_sign_in` is on and `/login` is served
- **THEN** its passkey sign-in requests user verification as `required`

#### Scenario: Kind changed
- **WHEN** a passkey stored as a security key answers with the backup-eligible flag set
- **THEN** the answer is refused

#### Scenario: Cloned authenticator
- **WHEN** a passkey whose stored counter is 41 answers with counter 41
- **THEN** the answer is refused

#### Scenario: Twenty-first passkey
- **WHEN** alice, who has 20 passkeys, starts registering another
- **THEN** it is refused

### Requirement: Email verification step
The email verification step SHALL set a pending verification cookie `__Host-idp_verify` (host-only,
`Path=/`, Secure, HttpOnly, SameSite=Lax) and redirect to `/login/email`. The cookie SHALL be encrypted
and authenticated under the key encryption key, SHALL name the user, the password hash that was verified
if a password was, the authentication methods, the passkey kind and the level of the sign-in and the
return target, and SHALL expire 30 minutes after it was set; no session SHALL exist for it. Entering the
step SHALL send the user a verification email under the verification rules. `/login/email` SHALL say that
a message was sent to the user's address, shown masked, and SHALL offer entering the code from it,
following its link instead, and sending a new message. A correct code SHALL mark the email verified,
clear the pending cookie and create the session as sign-in does, with the methods and level the cookie
names and, as its authentication time, the time the sign-in's last factor was checked, then redirect to
the return target; a pending verification whose user's email is already verified SHALL be completed that
way without a code. A wrong code SHALL be answered with 401 and no session; continuing without a code
while the email is unverified SHALL be answered likewise and SHALL NOT count as a code attempt. A pending
verification that is missing, expired or altered, whose user is no longer active, whose user's password
changed since a verified password, that names no level, or that was made without a password while
passkeys may not sign in on their own SHALL create no session; `GET /login/email` without a valid pending
verification SHALL redirect to `/login`. The step SHALL work without scripts.

#### Scenario: Code accepted
- **WHEN** bob, after his password, posts the code from his verification email to `/login/email`
- **THEN** his email is verified, a session with the methods `pwd` and the level `password` is created, the pending cookie is cleared and the response redirects to the return target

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

#### Scenario: Passkey sign-in kept
- **WHEN** `passkey_sign_in` is on, and carl, whose email is not verified, signs in with his synced passkey with user verification and then posts the code from his verification email
- **THEN** the session's methods are `hwk mfa` and its level `passkey`

#### Scenario: Passkey sign-in switched off meanwhile
- **WHEN** carl signed in with his passkey alone while `passkey_sign_in` was on, it is then switched off, and he posts the code from his verification email
- **THEN** no session is created and he is sent to `/login`

### Requirement: Step-up
`GET /login/mfa` with a valid session, a `return` target and no valid pending sign-in SHALL serve the
step-up for that target, taken under the return target rules. The level the target needs SHALL be the one
the second-factor step names. Where the target needs none or the session's stored level meets it, the
response SHALL redirect to the target. Otherwise the page SHALL offer exactly the user's factors that
would raise the session there: the passkeys where `passkey` is needed; else a TOTP code, a recovery code
while any remains, and the passkeys; where the user has none, the response SHALL redirect to the target.
It SHALL say what the application requires, naming the administration for the admin app's target on
either host, and SHALL offer signing in again through `/login` and, where only passkeys are offered, a
link to `/profile/security`. `POST /login/mfa` SHALL decide the level needed again in the same way. A
correct factor SHALL complete the step-up by a new session of the same user with the old session's
authentication time, its methods those of the old session together with the factor's, and its level the
higher of the old session's and the factor's (`second-factor` for a TOTP or recovery code, `passkey` for
a passkey), replacing the old session as a sign-in does, and SHALL redirect to the target. A passkey
answer SHALL be accepted only for a challenge the step-up issued to that session. A wrong factor SHALL be
answered with 401 and change nothing. The step-up SHALL be throttled, counted and audited as the
second-factor step; a completed step-up SHALL be counted and audited as a completed sign-in, its event
marked as a step-up.

#### Scenario: Second factor added
- **WHEN** the bar is `second-factor`, alice's session's level is `password`, and she posts the current code of her authenticator app to the step-up for crm's authorization request
- **THEN** her session is replaced by one with the methods `pwd otp mfa`, the level `second-factor` and the same authentication time, and the response redirects to the authorization request

#### Scenario: Only passkeys for the passkey bar
- **WHEN** the bar is `passkey`, and alice, holding a session at the level `second-factor` and having a TOTP secret and a security key, opens the step-up for crm
- **THEN** the page offers only her security key, and a posted TOTP code is answered with 401

#### Scenario: Wrong code
- **WHEN** alice posts a wrong code to the step-up
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Nothing to step up
- **WHEN** alice's session's level meets the bar and she opens `/login/mfa?return=/oauth2/authorize?client_id=crm…`
- **THEN** the response redirects to the authorization request

#### Scenario: Administration on the admin host
- **WHEN** `IDP_ADMIN_URL` is set, the bar is `second-factor`, and alice, holding a session at the level `password` and having a TOTP secret, opens the step-up for the built-in admin client's authorization request
- **THEN** the page says that the administration requires two-step sign-in

#### Scenario: Sign-ins kept
- **WHEN** alice holds a code-flow sign-in of wiki made in her session and completes a step-up for crm
- **THEN** wiki's next refresh succeeds

#### Scenario: Passkey challenge of another session
- **WHEN** alice posts to the step-up in one browser a passkey answer to a challenge the step-up issued to her session in another browser
- **THEN** the response is 401 and her session is unchanged

#### Scenario: Step-up audited
- **WHEN** alice completes a step-up with her passkey
- **THEN** one `signin.success` event targets alice, records the methods and level of the new session and the passkey kind, and marks it as a step-up

## REMOVED Requirements

### Requirement: Passkey use
**Reason**: The four per-kind passkey uses are replaced by one switch, `passkey_sign_in`, and the bar `passkey` (`oidc` "Sign-in policy"); a passkey with user verification signs in on its own while the switch is on, any passkey completes the second factor.
**Migration**: Migration 00023 drops `passkey_key_uv`, `passkey_key`, `passkey_synced_uv` and `passkey_synced`; `IDP_SETTING_PASSKEY_KEY_UV`, `…_KEY`, `…_SYNCED_UV`, `…_SYNCED` and the settings-file keys of the same names become unknown settings, which refuse the start. Set `IDP_SETTING_PASSKEY_SIGN_IN` or "Passkeys can sign in on their own" instead.

### Requirement: Former passkey level setting
**Reason**: The passkey uses it migrated into are gone; `IDP_PASSKEY_LEVEL` configures nothing.
**Migration**: `IDP_PASSKEY_LEVEL` is warned about as an unknown variable and ignored; remove it and set `IDP_SETTING_PASSKEY_SIGN_IN` where passwordless sign-in is wanted.

### Requirement: Sign-in page for a session that falls short
**Reason**: Every session now holds a stored level, and every level below the highest holds the password, so a session below the bar always goes to the step-up; no session is sent to `/login` for falling short.
**Migration**: None; the text is no longer shown.
