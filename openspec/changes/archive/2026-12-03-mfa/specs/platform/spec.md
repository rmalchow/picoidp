## ADDED Requirements

### Requirement: Key encryption key
`IDP_KEY_ENCRYPTION_KEY` SHALL be required and SHALL be base64 decoding to exactly 32 bytes. Every secret
the binary stores and must read back SHALL be encrypted with AES-256-GCM under a key derived from it for
that purpose, bound to the record it belongs to, and SHALL name, without revealing it, the key it was
encrypted under. Decrypting under another key SHALL fail with an error naming the key's identifier. The
key SHALL NOT appear in messages or logs.

#### Scenario: Missing key
- **WHEN** the binary starts without `IDP_KEY_ENCRYPTION_KEY`
- **THEN** it refuses to start and the message names `IDP_KEY_ENCRYPTION_KEY`

#### Scenario: Short key
- **WHEN** `IDP_KEY_ENCRYPTION_KEY` decodes to 16 bytes
- **THEN** the binary refuses to start, naming the variable and not its value

#### Scenario: Moved ciphertext
- **WHEN** bob's encrypted TOTP secret is copied into alice's row
- **THEN** decrypting it for alice fails
