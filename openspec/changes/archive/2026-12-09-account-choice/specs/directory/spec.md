## ADDED Requirements

### Requirement: Client account choice
A client SHALL carry `ask_every_time`, whether every authorization request for it asks for the
account, false unless set. Changes SHALL be recorded in the client's `client.update` event like its
other settings. The built-in admin client SHALL carry none: its requests ask only with
`prompt=select_account`.

#### Scenario: New client
- **WHEN** the client `crm` is created without naming `ask_every_time`
- **THEN** it does not ask every time

#### Scenario: Switch audited
- **WHEN** Harbor's `ask_every_time` is switched on
- **THEN** a `client.update` event records `ask_every_time` from false to true
