## ADDED Requirements

### Requirement: Times in UTC
The binary SHALL store, compare, compute and serialise times only as instants in UTC, with the same
results whatever the host's time zone and on all three databases. The admin and profile APIs SHALL
answer every time field as RFC 3339 in UTC with `Z`, and SHALL accept a time only as RFC 3339 with an
explicit offset, as the instant it denotes; any other value SHALL be refused with 400 naming the field.
Log timestamps SHALL be in UTC. Pages and emails rendered by the binary SHALL NOT show dates or times;
a validity SHALL be stated as a duration. Dates and local times SHALL be formed only in the browser
apps, in the browser's time zone.

#### Scenario: Offset given, UTC answered
- **WHEN** an administrator patches alice with `{"expires_at": "2027-01-31T23:59:59+02:00"}`
- **THEN** the response and every later read of alice give `"expires_at": "2027-01-31T21:59:59Z"`

#### Scenario: Host time zone ignored
- **WHEN** the binary runs on PostgreSQL with `TZ=Europe/Berlin` and alice's expiry is the instant `2027-01-31T21:59:59Z`
- **THEN** `GET /api/objects/{alice}` gives `"expires_at": "2027-01-31T21:59:59Z"`

#### Scenario: Date without time refused
- **WHEN** an administrator patches alice with `{"expires_at": "2027-01-31"}`
- **THEN** the response is 400 naming `expires_at`, and alice's expiry is unchanged

#### Scenario: Expiry boundary
- **WHEN** a membership expires at the instant T
- **THEN** it counts at T minus one microsecond and does not count at T, on every database

#### Scenario: Log timestamps
- **WHEN** the binary runs with `TZ=Europe/Berlin` and logs a line
- **THEN** the line's time is in UTC

## MODIFIED Requirements

### Requirement: Database selection
`IDP_DATABASE_URL` SHALL select the database by its scheme: `sqlite:` followed by a file path for
SQLite, `postgres://` or `postgresql://` for PostgreSQL, and `mysql://` for MariaDB. Any other scheme, an
in-memory SQLite database, query parameters on a `sqlite:` URL and a time zone parameter on a PostgreSQL
URL SHALL be refused at start. Every migration and every store test SHALL pass on all three databases.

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
