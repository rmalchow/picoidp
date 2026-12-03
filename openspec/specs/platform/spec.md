# platform Specification

## Purpose
The runtime foundation of the single idp binary: configuration, public URLs, database selection and migrations, health, logging, embedded web apps and key encryption.
## Requirements
### Requirement: Configuration from the environment
The binary SHALL read its configuration only from environment variables prefixed `IDP_`. It SHALL validate
every setting before serving and, when settings are missing or invalid, SHALL exit with a non-zero status
and one message that names every offending variable. Validation messages SHALL NOT echo the value of a
setting that can carry a credential. An `IDP_` variable the binary does not know SHALL be logged as a
warning at start. Settings with a default SHALL work without being set.

#### Scenario: Missing required setting
- **WHEN** the binary starts without `IDP_DATABASE_URL`
- **THEN** it exits non-zero and the message names `IDP_DATABASE_URL`

#### Scenario: Invalid database URL with a password
- **WHEN** `IDP_DATABASE_URL` is `oracle://idp:s3cret@db/idp`
- **THEN** the message names `IDP_DATABASE_URL` and does not contain `s3cret`

#### Scenario: Misspelt setting
- **WHEN** the binary starts with `IDP_LISTEN_ADRR=:9000` set
- **THEN** it logs a warning naming `IDP_LISTEN_ADRR` and starts with the default listen address

### Requirement: Public URL
`IDP_PUBLIC_URL` SHALL be required and SHALL be an absolute URL consisting of scheme and host (with an
optional port) only: no path, query, fragment or trailing slash. Its scheme SHALL be `https`, except that `http` SHALL be accepted when the host is `localhost` or a
loopback address.

#### Scenario: Plain http on a public host
- **WHEN** `IDP_PUBLIC_URL` is `http://idp.example.com`
- **THEN** the binary refuses to start and names `IDP_PUBLIC_URL`

#### Scenario: Public URL with a path
- **WHEN** `IDP_PUBLIC_URL` is `https://example.com/idp`
- **THEN** the binary refuses to start and names `IDP_PUBLIC_URL`

#### Scenario: Plain http on localhost
- **WHEN** `IDP_PUBLIC_URL` is `http://localhost:8380`
- **THEN** the binary starts

### Requirement: Database selection
`IDP_DATABASE_URL` SHALL select the database by its scheme: `sqlite:` followed by a file path for
SQLite, `postgres://` or `postgresql://` for PostgreSQL, and `mysql://` for MariaDB. Any other scheme, an
in-memory SQLite database, and query parameters on a `sqlite:` URL SHALL be refused at start. Every
migration and every store test SHALL pass on all three databases.

#### Scenario: SQLite file
- **WHEN** `IDP_DATABASE_URL` is `sqlite:/var/lib/idp/idp.db` and the file does not exist
- **THEN** the binary creates the database file, migrates it and starts

#### Scenario: SQLite settings overridden in the URL
- **WHEN** `IDP_DATABASE_URL` is `sqlite:/var/lib/idp/idp.db?_pragma=foreign_keys(0)`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

#### Scenario: Unsupported scheme
- **WHEN** `IDP_DATABASE_URL` is `sqlserver://db/idp`
- **THEN** the binary refuses to start and names `IDP_DATABASE_URL`

### Requirement: Schema migrations
The binary SHALL bring the database schema to its own version at start, before serving, with migrations
embedded in the binary. Every migration SHALL exist for all three databases under the same version
number and name. Concurrent starts against one database SHALL NOT apply a migration twice. When the
database carries a schema version newer than the binary knows, the binary SHALL refuse to start.

#### Scenario: Fresh database
- **WHEN** the binary starts against an empty database
- **THEN** all migrations are applied before the first request is served

#### Scenario: Older binary against a newer schema
- **WHEN** the database's schema version is higher than the newest migration in the binary
- **THEN** the binary refuses to start and names both versions

#### Scenario: Migration missing for one database
- **WHEN** a migration exists for PostgreSQL but not for SQLite
- **THEN** the structural checks (`backend/scripts/check.sh`) fail

### Requirement: Health endpoints
The binary SHALL answer `GET /livez` with 200 while the process runs, and `GET /readyz` with 200 only
while the database answers; otherwise `/readyz` SHALL answer 503. Neither endpoint SHALL require
authentication or reveal configuration.

#### Scenario: Database unreachable
- **WHEN** the database stops answering
- **THEN** `/readyz` answers 503 and `/livez` still answers 200

### Requirement: Graceful shutdown
On SIGINT or SIGTERM the binary SHALL stop accepting connections, let requests in flight finish within
`IDP_SHUTDOWN_GRACE`, then close the database and exit zero. Requests still running when the grace period
ends SHALL be cut off, and the binary SHALL then exit non-zero.

#### Scenario: Request in flight
- **WHEN** SIGTERM arrives while a request is being served
- **THEN** that request completes and the process then exits zero

#### Scenario: Grace period exceeded
- **WHEN** a request is still running when `IDP_SHUTDOWN_GRACE` ends
- **THEN** its connection is closed and the process exits non-zero

### Requirement: Request logging
The binary SHALL log one line per request with method, path, status, duration and a request id, and SHALL
NOT log query strings. It SHALL return the request id in `X-Request-Id`, adopting an incoming
`X-Request-Id` only when it consists of 1 to 64 characters from `A-Z a-z 0-9 . _ -`, and generating one
otherwise.

#### Scenario: Query string with a code
- **WHEN** `GET /callback?code=abc123` is served
- **THEN** the access log line contains `/callback` and does not contain `abc123`

#### Scenario: Malformed incoming request id
- **WHEN** a request carries `X-Request-Id: evil\nlevel=ERROR`
- **THEN** the response carries a newly generated request id and the log does not contain the incoming value

### Requirement: Absolute URLs from configuration
Every absolute URL the binary emits SHALL be built from `IDP_PUBLIC_URL`, never from the request's `Host`
or forwarding headers.

#### Scenario: Foreign Host header
- **WHEN** a request arrives with `Host: evil.example`
- **THEN** no URL in the response refers to `evil.example`

### Requirement: No secrets in logs
The binary SHALL NOT write passwords, tokens, keys or credentials to its logs. Logged connection URLs
SHALL have their password removed.

#### Scenario: Database URL at start
- **WHEN** the binary logs the database it connects to
- **THEN** the log line shows dialect, host and database name but not the password

### Requirement: Static build
The binary SHALL build with cgo disabled, for all three databases, into one executable.

#### Scenario: Structural check
- **WHEN** the structural checks run
- **THEN** `backend/scripts/check.sh` builds `cmd/idp` with `CGO_ENABLED=0` and fails if that build fails

### Requirement: Embedded web apps
The binary SHALL carry the production build of every web app embedded in it and serve the apps without
files on disk. A binary built without an app's build SHALL still compile, and SHALL answer that app's
paths with 503 and a message naming the missing build. The release image SHALL be built with every app's
build and SHALL fail to build when an app does not build.

#### Scenario: Build without the frontend
- **WHEN** `backend/scripts/check.sh` builds `cmd/idp` on a checkout where no app has been built
- **THEN** the build succeeds, and the binary answers `GET /profile/` with 503

#### Scenario: Release image
- **WHEN** the release image runs and a signed-in user requests `/profile/`
- **THEN** the response is the profile app's entry page, served from the binary

### Requirement: Key encryption key
`IDP_KEY_ENCRYPTION_KEY` SHALL be required and SHALL be base64 decoding to exactly 32 bytes. Every secret
the binary stores and must read back SHALL be encrypted with AES-256-GCM under a key derived from it for
that purpose, bound to the record it belongs to, and SHALL name, without revealing it, the key it was
encrypted under. Decrypting under another key SHALL fail with an error naming the key's identifier. The
key SHALL NOT appear in messages or logs.

#### Scenario: Missing key
- **WHEN** the binary starts without `IDP_KEY_ENCRYPTION_KEY`
- **THEN** it refuses to start and the message names `IDP_KEY_ENCRYPTION_KEY`

#### Scenario: Short key
- **WHEN** `IDP_KEY_ENCRYPTION_KEY` decodes to 16 bytes
- **THEN** the binary refuses to start, naming the variable and not its value

#### Scenario: Moved ciphertext
- **WHEN** bob's encrypted TOTP secret is copied into alice's row
- **THEN** decrypting it for alice fails

