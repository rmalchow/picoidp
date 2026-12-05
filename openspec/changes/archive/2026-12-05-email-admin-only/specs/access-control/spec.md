## MODIFIED Requirements

### Requirement: Self-service profile
A user SHALL be allowed to change their own display name, given name, family name and avatar without
any ACL entry. Any other change to a user, the user's own username and email included, SHALL require
`write` on that user. A user's email SHALL be changed only through the admin API; the self-service API
SHALL NOT change it, whatever the user holds. Being the user SHALL confer no other right.

#### Scenario: Own display name
- **WHEN** `alice`, holding no entry, changes her own display name
- **THEN** the change is allowed

#### Scenario: Own email
- **WHEN** `alice`, holding no entry, changes her own display name and email in one update
- **THEN** the update is refused

#### Scenario: Own email through self-service
- **WHEN** `alice`, holding `write` on herself, changes her own email through the self-service API
- **THEN** the update is refused

#### Scenario: Own email through the admin API
- **WHEN** `alice`, holding `write` on herself, changes her own email through the admin API
- **THEN** the change is allowed

#### Scenario: Another user's display name
- **WHEN** `alice`, holding no entry on `bob`, changes `bob`'s display name
- **THEN** the change is refused
