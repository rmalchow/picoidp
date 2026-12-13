## MODIFIED Requirements

### Requirement: Schema migrations
The binary SHALL bring the database schema to its own version at start, before serving, with migrations
embedded in the binary. Every migration SHALL exist for all three databases under the same version
number and name. Each minor release N.M.0 SHALL start from one baseline per database holding the complete
schema of the last (N.M-1).x, under the version of the last migration it replaces, with the N.M series'
migrations on top. Concurrent starts against one database SHALL NOT apply a migration twice. When the
database carries a schema version newer than the binary knows, the binary SHALL refuse to start. When the
database carries a schema created by a migration series older than the binary's first migration, the
binary SHALL refuse to start and SHALL state that the database must be recreated empty. When the
database carries a schema older than the baseline's, the binary SHALL refuse to start and SHALL state
that the newest release of the previous minor version must be started on it first. In both cases the
binary SHALL refuse before any migration runs and SHALL NOT change the database.

#### Scenario: Fresh database
- **WHEN** the binary starts against an empty database
- **THEN** all migrations are applied before the first request is served

#### Scenario: Older binary against a newer schema
- **WHEN** the database's schema version is higher than the newest migration in the binary
- **THEN** the binary refuses to start and names both versions

#### Scenario: Database from an earlier migration series
- **WHEN** the binary starts against a database created by PicoIDP 0.2.1, whatever its schema version
- **THEN** the binary refuses to start, states that the database must be recreated empty, and leaves the database unchanged

#### Scenario: Upgrade from the previous minor release
- **WHEN** a binary of 0.8 starts against a database last used by 0.7.1
- **THEN** only the 0.8 series' migrations are applied

#### Scenario: Upgrade skipping a minor release
- **WHEN** a binary of 0.8 starts against a database last used by 0.6.2
- **THEN** the binary refuses to start, states that 0.7.x must be started on it first, and leaves the database unchanged

#### Scenario: Migration missing for one database
- **WHEN** a migration exists for PostgreSQL but not for SQLite
- **THEN** the structural checks (`backend/scripts/check.sh`) fail
