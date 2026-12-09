## ADDED Requirements

### Requirement: Client consent setting
A client SHALL carry `implicit_consent`, whether its users are never asked for consent, false unless
set; the schema migration that adds it SHALL set it on every client existing at that time. It SHALL
be recorded in the client's `client.create` event and its changes in `client.update`, like its other
settings. The built-in admin
client SHALL carry none: it never asks.

#### Scenario: New client
- **WHEN** the client `notes` is created without naming `implicit_consent`
- **THEN** its `implicit_consent` is off

#### Scenario: Existing clients on upgrade
- **WHEN** a database holding the clients `gitlab` and `harbor` is migrated to the schema that adds `implicit_consent`
- **THEN** both have `implicit_consent` on, and a client created afterwards without naming it has it off

#### Scenario: Recorded on creation
- **WHEN** the client `notes` is created with `implicit_consent` on
- **THEN** its `client.create` event records `implicit_consent` true

#### Scenario: Switch audited
- **WHEN** `gitlab`'s `implicit_consent` is switched off
- **THEN** a `client.update` event records `implicit_consent` from true to false

### Requirement: Stored consents
The directory SHALL store at most one consent per user and client: the consented scopes and when that
set last grew. Storing a consent SHALL keep every scope stored before; stores and withdrawals for one user SHALL
take effect one after the other, so that concurrent stores keep the union of all of them. A store that adds a scope SHALL be recorded
as a `consent.grant` event with the scopes after and the scopes added; one that adds none SHALL change
nothing and record nothing. Withdrawing a consent SHALL delete it and SHALL be recorded as a
`consent.revoke` event with the scopes withdrawn. Both events SHALL name the user as actor and target
and the client as related object. A consent SHALL end with its user and with its client, recording no
event of its own.

#### Scenario: Union kept
- **WHEN** alice's consent to `notes` is `email openid` and `openid profile` is stored for her and `notes`
- **THEN** her consent is `email openid profile`, and one `consent.grant` event records `profile` as added

#### Scenario: Nothing added
- **WHEN** alice's consent to `notes` is `email openid` and `openid email` is stored again
- **THEN** her consent and its time are unchanged and no event is recorded

#### Scenario: Concurrent stores
- **WHEN** `openid email` and `openid profile` are stored for alice and `notes` at the same time, with no consent stored before
- **THEN** her consent is `email openid profile`

#### Scenario: Revoke found from the client
- **WHEN** alice withdraws her consent to `notes`
- **THEN** one `consent.revoke` event targets alice, names `notes` as related object and records the scopes withdrawn

#### Scenario: Client deleted
- **WHEN** the client `notes` is deleted while alice holds a consent to it
- **THEN** that consent no longer exists and no `consent.revoke` event is recorded
