## MODIFIED Requirements

### Requirement: Passkeys
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as discoverable credentials,
with no attestation checked. `IDP_PASSKEY_LEVEL` (`none`, `second-factor` or `sign-in`; default
`second-factor`) SHALL set the level of a passkey answer without user verification: 0, 1 or 2 in that
order; an answer with user verification SHALL count one level higher. Registration and the second-factor
step SHALL need level 1, passwordless sign-in level 2. The idp SHALL take an answer's user verification
from that answer's signed authenticator data and its level from the setting in force when the answer
arrives, and SHALL refuse an answer below its ceremony's need before recording any use of the passkey,
resetting any failure count or creating a session. A ceremony that no answer can reach SHALL NOT be
offered; otherwise the user verification requested of the authenticator SHALL be `required` where only an
answer with user verification reaches the need, `discouraged` at the second-factor step otherwise, and
`preferred` otherwise. The idp SHALL store per passkey a name of 1 to 64 characters, the credential id,
the public key, the signature counter and the backup flags, and SHALL NOT store any private key. A user
SHALL have at most 20 passkeys. A credential id SHALL be registered at most once. An answer whose
signature counter does not exceed a non-zero stored counter SHALL be refused, and a passkey's last use
SHALL be recorded.

#### Scenario: Security key without a PIN
- **WHEN** `IDP_PASSKEY_LEVEL` is unset and alice registers a security key that answers without user verification
- **THEN** the passkey is registered, the second-factor step requests `discouraged` and accepts it, and passwordless sign-in refuses it

#### Scenario: Strict level
- **WHEN** `IDP_PASSKEY_LEVEL` is `none` and a registration answer lacks user verification
- **THEN** it is refused

#### Scenario: Strict level at the second-factor step
- **WHEN** `IDP_PASSKEY_LEVEL` is `none` and alice answers the second-factor step with a security key without user verification
- **THEN** the answer is refused and no session is created

#### Scenario: Level lowered after the challenge
- **WHEN** a passwordless challenge was issued while `IDP_PASSKEY_LEVEL` was `sign-in`, the idp restarts with `second-factor`, and a security key answers it without user verification
- **THEN** no session is created, the response is the same as for an unknown passkey, and the passkey's last use is not recorded

#### Scenario: Invalid level
- **WHEN** the binary starts with `IDP_PASSKEY_LEVEL=pin`
- **THEN** it exits non-zero and the message names `IDP_PASSKEY_LEVEL`

#### Scenario: Cloned authenticator
- **WHEN** a passkey whose stored counter is 41 answers with counter 41
- **THEN** the answer is refused

#### Scenario: Twenty-first passkey
- **WHEN** alice, who has 20 passkeys, starts registering another
- **THEN** it is refused

### Requirement: Passkey sign-in
`/login` SHALL offer signing in with a passkey without a username or password. The idp SHALL accept the
passkey's answer only for a challenge it issued within the last five minutes, for its own relying party ID
and origin, at level 2, from a passkey registered to an active user. Acceptance SHALL create a session as
sign-in does, without the password and without the second-factor step, and redirect to the return target
the sign-in page was opened with. Every failure SHALL produce the same response and create no session.

#### Scenario: Passwordless
- **WHEN** `IDP_PASSKEY_LEVEL` is unset, alice chooses "Sign in with a passkey" on `/login` and her device signs the challenge with user verification
- **THEN** a session is created whose methods are `hwk mfa`

#### Scenario: Passwordless without user verification
- **WHEN** `IDP_PASSKEY_LEVEL` is `sign-in` and alice's security key signs the challenge without user verification
- **THEN** a session is created whose methods are `hwk` and whose level is `pwd`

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

### Requirement: Authentication methods
A session SHALL record the methods its user signed in with: `pwd` for a password alone; `pwd otp mfa` for
a password and a TOTP or recovery code; `pwd hwk mfa` for a password and a passkey; `hwk mfa` for a passkey
alone whose answer carried user verification; `hwk` for a passkey alone whose answer did not. The session's
authentication level SHALL be `mfa` when its methods contain `mfa`, and `pwd` otherwise.

#### Scenario: Password only
- **WHEN** a user without a second factor signs in with the password
- **THEN** the session's methods are `pwd` and its level is `pwd`

#### Scenario: Recovery code
- **WHEN** alice completes the second-factor step with a recovery code
- **THEN** the session's methods are `pwd otp mfa` and its level is `mfa`
