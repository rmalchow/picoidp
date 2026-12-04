## ADDED Requirements

### Requirement: Times in UTC
The binary SHALL store, compare, compute and serialise times only as instants in UTC, with the same
results whatever the host's time zone and on all three databases. The JSON APIs SHALL answer times as
RFC 3339 in UTC with `Z`, and SHALL accept a time only as RFC 3339 with an explicit offset, as the
instant it denotes; any other value SHALL be refused with 400 naming the field. Log timestamps SHALL be
in UTC. Pages and emails rendered by the binary SHALL state validity as durations and SHALL NOT show
dates or times; dates and local times SHALL be formed only in the browser apps, in the browser's time
zone.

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
