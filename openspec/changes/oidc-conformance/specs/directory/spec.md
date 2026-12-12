## ADDED Requirements

### Requirement: Client PKCE setting
A client SHALL carry `require_pkce`, whether its authorization requests must carry a PKCE code
challenge, true unless set false. Only a confidential client SHALL be set false; setting it false on a
public client SHALL be refused naming `require_pkce`. The schema migration that adds it SHALL set it on
every client existing at that time. It SHALL be recorded in the client's `client.create` event and its
changes in `client.update`, like the client's other settings. The built-in admin client SHALL always
require PKCE.

#### Scenario: New client
- **WHEN** the client `crm` is created without naming `require_pkce`
- **THEN** it requires PKCE

#### Scenario: Existing clients on upgrade
- **WHEN** a database holding the clients `gitlab` and `spa` is migrated to the schema that adds `require_pkce`
- **THEN** both require PKCE

#### Scenario: Switched off for a confidential client
- **WHEN** the confidential client `legacy`'s `require_pkce` is switched off
- **THEN** it is saved, and a `client.update` event records `require_pkce` from true to false

#### Scenario: Public client
- **WHEN** the public client `spa` is created or updated with `require_pkce` off
- **THEN** it is refused naming `require_pkce`, and `spa` is unchanged
