## MODIFIED Requirements

### Requirement: Self-service profile
A user SHALL be allowed to change their own display name, given name, family name and avatar without
any ACL entry. Any other change to a user, the user's email excepted, SHALL require `write` on that user, and a change of a
user's username SHALL require `admin` on that user, the user's own included; a change of another user's email SHALL require `credentials` on that user as
well. A user's email SHALL be changed only through the admin API; the self-service API SHALL NOT change
it, whatever the user holds. Being the user SHALL confer no other right.

#### Scenario: Own display name
- **WHEN** `alice`, holding no entry, changes her own display name
- **THEN** the change is allowed

#### Scenario: Own email
- **WHEN** `alice`, holding no entry, changes her own display name and email in one update
- **THEN** the update is refused

#### Scenario: Own username with write only
- **WHEN** `alice`, holding `write` on herself and no `admin`, changes her own username
- **THEN** the update is refused

#### Scenario: Own username with admin
- **WHEN** `alice`, holding `admin` on herself, changes her own username
- **THEN** the change is allowed

#### Scenario: Own email through self-service
- **WHEN** `alice`, holding `write` on herself, changes her own email through the self-service API
- **THEN** the update is refused

#### Scenario: Own email through the admin API
- **WHEN** `alice`, holding `write` on herself, changes her own email through the admin API
- **THEN** the change is allowed

#### Scenario: Another user's display name
- **WHEN** `alice`, holding no entry on `bob`, changes `bob`'s display name
- **THEN** the change is refused

#### Scenario: Another user's email with write only
- **WHEN** `dora`, holding `write` but not `credentials` on `dave`, changes `dave`'s email
- **THEN** the change is refused and `dave`'s email is unchanged

#### Scenario: Another user's email with credentials
- **WHEN** `carol`, holding `write` and `credentials` on `dave`, changes `dave`'s email
- **THEN** the change is allowed
