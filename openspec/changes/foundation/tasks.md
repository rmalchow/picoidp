## 1. Module and configuration

- [x] 1.1 Create `backend/go.mod` (`gitlab.rand0m.me/share/idp/backend`, go 1.26) and `cmd/idp/main.go` with a `version` variable set by `-ldflags`
- [x] 1.2 `internal/config`: load `IDP_PUBLIC_URL`, `IDP_DATABASE_URL`, `IDP_LISTEN_ADDR`, `IDP_LOG_FORMAT`, `IDP_LOG_LEVEL`, `IDP_SHUTDOWN_GRACE` with defaults; collect all validation errors into one message naming each variable; never echo the database URL
- [x] 1.3 Public URL rules: scheme and host (optional port) only, no path/query/fragment/trailing slash, `https` unless host is `localhost` or loopback
- [x] 1.4 `Load` returns unknown `IDP_*` names; `main` logs them as a warning by name only (never value) once the logger exists
- [x] 1.5 Unit tests for config: missing required, every invalid case, http on localhost accepted, path refused, unknown names returned, database password absent from messages

## 2. Database layer

- [x] 2.1 `internal/db`: parse `IDP_DATABASE_URL`, detect dialect by scheme (`sqlite:`, `postgres://`, `postgresql://`, `mysql://`); SQLite path = rest after `sqlite:` minus a leading `//`; refuse other schemes, `sqlite::memory:` and any query parameter on `sqlite:`
- [x] 2.2 DSN translation: SQLite pragmas (`foreign_keys`, WAL, `busy_timeout`, `_txlock=immediate`); MySQL via `mysql.NewConfig()` with the URL's parameters, then forced `ParseTime`, `Loc=UTC`, charset `utf8mb4` (no `collation`), handed to GORM as `mysql.Config{DSNConfig: …}`; PostgreSQL unchanged
- [x] 2.3 Open with GORM (`glebarez/sqlite`, `gorm.io/driver/postgres`, `gorm.io/driver/mysql`) and `NowFunc` = UTC truncated to µs; log dialect, host and database name from the parsed URL, never the password; GORM's own logger routed to slog at debug without parameter values
- [x] 2.3a `db.Key(s)` (NFC + `cases.Fold`, `golang.org/x/text`) with tests (`ß`/`ẞ`, `Σ`/`ς`, composed vs decomposed `é`)
- [x] 2.4 Unit tests for URL parsing and DSN translation (table-driven: both SQLite forms, refused parameters, MySQL password with `@`/`/`/`?`, forced keys overriding user values, password redaction)
- [x] 2.5 `migrations/` with a no-op `00001_init.sql` (`-- +goose Up` / `SELECT 1;`) in `sqlite/`, `postgres/`, `mysql/`; `migrations.go` embedding them and returning the dialect's `fs.FS`; `migrations/README.md` with the conventions table and rationale from design.md Decision 5
- [x] 2.6 `db.Migrate(ctx, db, fsys)`: goose `Provider` with `lock.NewPostgresSessionLocker` / `lock.NewMySQLTableLocker` (none for SQLite); refuse when `GetDBVersion` exceeds the last `ListSources()` version, naming both
- [x] 2.7 Parity test: the three embedded directories contain exactly the same `.sql` file names
- [x] 2.8 `internal/db/dbtest`: `Each(t, fn)` with subtests `sqlite` (temp file), `postgres` (`IDP_TEST_POSTGRES_URL`), `mysql` (`IDP_TEST_MYSQL_URL`, root, databases created with `utf8mb4_nopad_bin`); fresh database per test, pool of 4, migrated; at cleanup close the pool, then drop (`WITH (FORCE)` on PostgreSQL); `IDP_TEST_REQUIRE` turns a missing URL into a failure
- [x] 2.9 Harness self-test on each dialect, through a temporary table: round-trip a UUID, a bool, a timestamp given in a non-UTC zone (stored and compared correctly in a range query), a `*_key` unique violation, `'abc'` vs `'abc '` both accepted; foreign keys enforced; two concurrent consume-once updates of one row yield exactly one `RowsAffected == 1`
- [x] 2.10 Tests with `fstest.MapFS`: newer-schema refusal (database ahead of the fixture); two concurrent `Migrate` calls on PostgreSQL/MariaDB apply each migration once

## 3. HTTP server and lifecycle

- [x] 3.1 `internal/server`: `http.Server` with `ReadHeaderTimeout` 10s, `IdleTimeout` 120s, `ServeMux` patterns
- [x] 3.2 Request-id middleware (adopt incoming `X-Request-Id` only if it matches `^[A-Za-z0-9._-]{1,64}$`) and access-log middleware (method, path without query, status, duration, request id)
- [x] 3.3 `GET /livez` (200) and `GET /readyz` (DB ping with 2s timeout, 200 or 503)
- [x] 3.4 `cmd/idp`: config → logger → open DB → migrate → listen; SIGINT/SIGTERM → `Shutdown` within `IDP_SHUTDOWN_GRACE` → close DB → exit 0; config or migration failure → exit non-zero
- [x] 3.5 Tests: health handlers with a closed DB (503), query string absent from access log, request-id adoption and rejection, graceful shutdown lets an in-flight request finish, grace exceeded → connections closed and exit status 1

## 4. Scripts

- [x] 4.1 `backend/scripts/check.sh`: fail on any `gofmt -l .` output, `go vet ./...`, `CGO_ENABLED=0 go build ./cmd/idp`, `go test ./migrations/` (parity), `go mod tidy -diff`
- [x] 4.2 `backend/scripts/test.sh`: `go test -race -count=1 ./... "$@"`

## 5. Development stack

- [x] 5.1 `development/go-dev/Dockerfile` (golang:1.26-alpine, air, gcc, musl-dev, sqlite) and `development/air/idp.toml`
- [x] 5.2 `development/.env.example` (`BASE_DOMAIN=idp.acmealias.org`, `DEV_DB=sqlite`, db credentials, ports, log settings) and `.gitignore` entries already present
- [x] 5.3 `development/docker-compose.yml`: `idp`, `postgres`/`mariadb` (profiles; mariadb with an init script creating the database `utf8mb4_nopad_bin`), `postgres-test`/`mariadb-test` (tmpfs, durability off, `max_connections=500`) and `tools` (profile `tools`, test URLs with the mariadb root account), `traefik` with the default-store certificate labels; routers for `www.$BASE_DOMAIN` and `www.idp.localhost`
- [x] 5.4 `development/traefik/traefik.yml` adapted from katalog (dashboard on 8395)
- [x] 5.5 `development/dev`: `up`, `down`, `reset`, `status`, `logs`, `db`, `test`, `check`, `help`; `DEV_DB` → compose profile and `IDP_DATABASE_URL`; `.env` creation and key back-fill as in katalog; data directories created as the user
- [x] 5.6 `docs/development.md`: commands, services and ports, choosing the database, hot reload, Traefik and the certificate
- [x] 5.7 Smoke: `dev up` with each `DEV_DB` value, `curl https://www.idp.acmealias.org/readyz` answers `ok`; `dev test` runs every dialect; `dev check` passes

## 6. Production and CI

- [x] 6.1 `deployment/Dockerfile` (gobuild with `CGO_ENABLED=0`, alpine runtime, uid 1000, `/var/lib/idp` created and chowned before `VOLUME`, `ENV IDP_LISTEN_ADDR=:8080`, healthcheck), `deployment/Dockerfile.dockerignore`
- [x] 6.2 `deployment/build.sh` (`REGISTRY`, `TAG`, `PUSH`, `LATEST`; refuses to push from a dirty tree)
- [x] 6.3 `deployment/docker-compose.example.yml` (SQLite with a volume) and `deployment/README.md`
- [x] 6.4 `.gitlab-ci.yml`: `backend:check`, `backend:test` (postgres:17-alpine and mariadb:11 services, both with `max_connections=500`, MariaDB via root; `IDP_TEST_REQUIRE=postgres,mysql`), `openspec:validate`, `images`
- [x] 6.5 `npx openspec validate --strict` passes
