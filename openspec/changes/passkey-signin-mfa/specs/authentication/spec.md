## ADDED Requirements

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

## MODIFIED Requirements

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
