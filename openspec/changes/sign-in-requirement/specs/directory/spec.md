## ADDED Requirements

### Requirement: Client sign-in requirement
A client SHALL carry its sign-in requirement: `require_second_factor`, `require_user_verification`,
`refuse_passkey_alone` and `refuse_mail_fallback`, each false unless set, and
`second_factor_methods`, a set of `totp` and `passkey`, empty for the server's methods. A write SHALL
refuse, naming `second_factor_methods`, a method named twice, a method other than `totp` and
`passkey`, and a method not among the server's effective `second_factor_methods` at the time of the
write; a stored method the server no longer allows SHALL be kept. Changes SHALL be recorded in the
client's `client.update` event like its other settings. The built-in admin client SHALL carry none of
these: its requirement is part of the sign-in setting.

#### Scenario: New client
- **WHEN** the client `crm` is created without naming its requirement
- **THEN** it requires no second factor, has `second_factor_methods` empty, and refuses nothing

#### Scenario: Method the server does not allow
- **WHEN** `second_factor_methods` is `[totp]` and GitLab is updated with `second_factor_methods` `[passkey]`
- **THEN** the update is refused naming `second_factor_methods` and GitLab is unchanged

#### Scenario: Requirement audited
- **WHEN** Harbor's `require_second_factor` is switched on
- **THEN** a `client.update` event records `require_second_factor` from false to true

#### Scenario: Server narrows later
- **WHEN** Harbor's `second_factor_methods` is `[passkey]` and the server's is then set to `[totp]`
- **THEN** Harbor still stores `[passkey]`
