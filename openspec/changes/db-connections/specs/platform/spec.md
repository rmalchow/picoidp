## ADDED Requirements

### Requirement: Database connections
Each running process SHALL hold at most 16 connections to the database at a time.

#### Scenario: Burst of requests
- **WHEN** 50 requests that each query the database reach one process at the same time
- **THEN** at most 16 connections to the database are open, and the other requests wait for a free connection instead of opening more

## MODIFIED Requirements

### Requirement: Database selection
`IDP_DATABASE_URL` SHALL select the database by its scheme: `sqlite:` followed by a file path for
SQLite, `postgres://` or `postgresql://` for PostgreSQL, and `mysql://` for MariaDB. Any other scheme, an
in-memory SQLite database, query parameters on a `sqlite:` URL, a time zone parameter on a PostgreSQL
URL and a parameter on a MariaDB URL that sets a character set or collation variable of the connection
SHALL be refused at start. Every migration and every store test SHALL pass on all three databases.

#### Scenario: SQLite file
- **WHEN** `IDP_DATABASE_URL` is `sqlite:/var/lib/idp/idp.db` and the file does not exist
- **THEN** the binary creates the database file, migrates it and starts

#### Scenario: SQLite settings overridden in the URL
- **WHEN** `IDP_DATABASE_URL` is `sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: Unsupported scheme
- **WHEN** `IDP_DATABASE_URL` is `sqlserver://db/idp`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: PostgreSQL time zone
- **WHEN** `IDP_DATABASE_URL` is `postgres://idp:secret@db/idp?TimeZone=Europe/Berlin`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: MariaDB connection character set
- **WHEN** `IDP_DATABASE_URL` is `mysql://idp:secret@db/idp?character_set_client=gbk`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`
