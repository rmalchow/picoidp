## ADDED Requirements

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
where no offered kind reaches the need without user verification, `discouraged` at the second-factor
step and the step-up where every offered passkey reaches it without, and `preferred` otherwise.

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
SHALL say what the application requires, and SHALL offer signing in again through `/login` and, where
only a passkey is offered, a link to `/profile/security`. `POST /login/mfa` SHALL decide the demand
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

## MODIFIED Requirements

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
the return target it is posted with is sign-in. Acceptance SHALL complete the sign-in as sign-in does,
without the password and without the second-factor step, with the return target the sign-in page was
opened with. Every failure SHALL produce the same response and create no session.

#### Scenario: Passwordless
- **WHEN** no sign-in policy sets a passkey use, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa`

#### Scenario: Passwordless without user verification
- **WHEN** crm's effective `passkey_key` is `sign-in` and alice's security key signs the challenge of `/login?return=/oauth2/authorize?client_id=crm…` without user verification
- **THEN** a session is created whose methods are `hwk`, whose passkey kinds are `key`, and whose level is `pwd`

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
