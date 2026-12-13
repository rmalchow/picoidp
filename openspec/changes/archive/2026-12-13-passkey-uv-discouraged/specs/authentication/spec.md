## MODIFIED Requirements

### Requirement: Passkeys
Passkeys SHALL be registered for the issuer's host name, without port, as relying party ID, as
discoverable credentials, with no attestation checked. Registration SHALL accept every answer, with or
without user verification, except in a sign-in whose return target's effective requirement asks user
verification of a passkey, where an answer without it SHALL be refused and nothing registered. The user
verification requested of the authenticator SHALL be `required` for the passkey sign-in and, where the
return target's requirement asks a second factor with user verification, at the step-up and
registration, and `preferred` at the second-factor step; and otherwise `discouraged` at the
second-factor step and the step-up and `preferred` at registration. The idp SHALL store per passkey a name of 1 to 64 characters, the credential id, the public
key, the signature counter, the backup flags and whether it ever answered with user verification (at
registration or any later use; shown only, never judged), and SHALL NOT store any private key. A user SHALL have
at most 20 passkeys. A credential id SHALL be registered at most once. An answer whose backup-eligible
flag differs from the stored one, or whose signature counter does not exceed a non-zero stored counter,
SHALL be refused, and a passkey's last use SHALL be recorded.

#### Scenario: Security key without a PIN
- **WHEN** alice registers a security key that answers without user verification
- **THEN** the passkey is registered, the second-factor step requests `discouraged` and accepts it, and the passkey sign-in refuses it

#### Scenario: Security key with a PIN at the second factor
- **WHEN** alice, whose security key has a PIN, signs in with her password to an application whose requirement does not ask user verification
- **THEN** the second-factor step requests user verification as `discouraged`, so the key is touched without its PIN, and the session's factors are `password passkey`

#### Scenario: Second factor where user verification is asked
- **WHEN** GitLab requires a second factor and user verification, and alice signs in with her password for GitLab
- **THEN** the second-factor step requests user verification as `preferred`

#### Scenario: User verification requested
- **WHEN** `passkey_first_factor` is on and `/login` is served
- **THEN** its passkey sign-in requests user verification as `required`

#### Scenario: Registration where user verification is required
- **WHEN** GitLab requires a second factor and user verification, and bob, adding a passkey in a sign-in for GitLab, answers with a security key touched without a PIN
- **THEN** registration requested user verification as `required`, the answer is refused, and no passkey is registered

#### Scenario: Kind changed
- **WHEN** a passkey stored as a security key answers with the backup-eligible flag set
- **THEN** the answer is refused

#### Scenario: Cloned authenticator
- **WHEN** a passkey whose stored counter is 41 answers with counter 41
- **THEN** the answer is refused

#### Scenario: Twenty-first passkey
- **WHEN** alice, who has 20 passkeys, starts registering another
- **THEN** it is refused

#### Scenario: User verification remembered
- **WHEN** alice registers a security key that answers without user verification, and later signs in with it and its PIN alone while `passkey_first_factor` is on
- **THEN** the passkey is recorded as having answered with user verification
