## Context

The repository is empty apart from `AGENTS.md`, the shaping proposal `docs/proposals/idp-core/` and the
OpenSpec scaffold. The proposal settles the big shape: **one binary** that serves the OIDC endpoints, the
server-rendered login pages, the admin API and the embedded admin app, on **SQLite, PostgreSQL or
MariaDB**, configured by **environment variables only**. This change builds the empty shell of that: the
binary with nothing but health endpoints, the database layer, and the development and CI loop.

The dev stack and project layout follow the sibling project `../katalog`: a `development/dev` script as
the single entry point, docker compose with [air](https://github.com/air-verse/air) (a file watcher that
rebuilds and restarts a Go binary on save) for hot reload, Traefik in front with one Let's Encrypt wildcard
certificate, and CI that runs the very same `backend/scripts/*.sh` the developer runs locally. Where this
design says "as in katalog" it means: copy the mechanism, rename `katalog`/`KATALOG_` to `idp`/`IDP_`,
drop what idp does not need.

What idp adds over katalog is the second and third database. katalog is PostgreSQL-only; idp promises
three dialects, so most of the decisions below are about keeping that promise cheap and enforced.

## Goals / Non-Goals

**Goals:**

- `go build ./cmd/idp` with `CGO_ENABLED=0` yields one executable that runs on any of the three databases.
- A later change adds a table by writing one migration in three dialect files and one store test; the
  harness runs that test against all three without further setup.
- `development/dev up` gives a hot-reloading binary behind `https://www.idp.acmealias.org` on the database
  chosen in `development/.env`; `dev test` and `dev check` run exactly what CI runs.
- CI checks, tests against PostgreSQL and MariaDB service containers (and SQLite in-process), and publishes
  `harbor.rand0m.me/public/idp`.

**Non-Goals:**

- Any table, page or endpoint beyond `/livez` and `/readyz`. This change ships only the no-op migration
  `00001_init.sql`; the first table comes with `directory` (`00002`).
- Secrets handling (`IDP_KEY_ENCRYPTION_KEY`, `IDP_PASSWORD_PEPPER`): introduced by the changes that use
  them (`login`, `mfa`, `oidc`), so this change does not define settings nobody reads.
- Mailpit and SMTP: arrive with `login`, the first change that sends mail.
- The Angular workspace and the `admin-ui` dev service: arrive with `admin-ui`.
- Trusted-proxy handling (which `X-Forwarded-For` hop is the client): `login` needs the client IP for its
  throttle and decides it there.
- Production deployment beyond an image and a minimal example compose file.

## Decisions

### 1. Layout: one module, one binary, small internal packages

```
backend/
  go.mod                         module gitlab.rand0m.me/share/idp/backend
  cmd/idp/main.go                wiring only: config → logger → db → migrate → server → wait for signal
  internal/config/               Load() from the environment, validation, the unknown-variable warning
  internal/db/                   Open(url) → *gorm.DB, dialect detection, DSN translation, Migrate()
  internal/db/dbtest/            Each(t, fn): run fn once per available dialect on a fresh database
  internal/server/               http.Server, mux, middleware (request id, access log), health handlers
  migrations/
    migrations.go                //go:embed sqlite postgres mysql  → FS() fs.FS per dialect
    sqlite/  postgres/  mysql/   goose SQL files, same names in each; this change ships 00001_init.sql
  scripts/check.sh  test.sh      what CI runs; `development/dev check|test` run them too
```

Later changes add their own packages next to these (`internal/directory`, `internal/acl`, `internal/authn`,
`internal/oidc`, `internal/api`, `internal/web`). `cmd/idp/main.go` stays a list of constructor calls; no
dependency-injection framework, no global state.

*Rejected:* katalog's one-binary-per-`cmd/` split. idp has exactly one deployable by design (proposal § 1),
and a second `cmd/` would only exist to be deleted.

### 2. Configuration: `IDP_*` environment variables, nothing else

This change defines these settings; later changes add theirs to the same `internal/config` struct:

| Variable | Default | Meaning |
|---|---|---|
| `IDP_PUBLIC_URL` | required | The issuer, e.g. `https://www.idp.acmealias.org`. Absolute, scheme and host only: no path, query or fragment, no trailing slash; `https` unless the host is `localhost`/loopback. Every absolute URL the binary emits is built from it, never from the request's `Host`. |
| `IDP_DATABASE_URL` | required | See Decision 3. |
| `IDP_LISTEN_ADDR` | `:8080` | Address of the one HTTP listener. |
| `IDP_LOG_FORMAT` | `json` | `json` or `text`. The dev stack sets `text`. |
| `IDP_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error`. |
| `IDP_SHUTDOWN_GRACE` | `10s` | How long in-flight requests get after SIGTERM (Go duration). |

**Why no path.** Every route is mounted at the root (`/oauth2/…`, `/login`, `/admin/`). Serving under a
prefix such as `https://example.com/idp` would mean prefixing every route, every template link and every
cookie path, for a deployment shape a subdomain serves better. So a path is refused rather than half
supported.

Validation collects *all* problems and reports them together, so a broken deployment is fixed in one round
trip rather than one variable per restart. A message may quote the offending value only for settings that
cannot carry a secret; `IDP_DATABASE_URL` is never echoed, and later secret settings never are:

```
$ IDP_PUBLIC_URL=http://idp.example.com/ idp
idp: invalid configuration:
  IDP_PUBLIC_URL: plain http is only allowed for localhost (got "http://idp.example.com/")
  IDP_PUBLIC_URL: must not end with "/"
  IDP_DATABASE_URL: required
```

**The unknown-variable warning.** At start `config.Load` collects every `IDP_*` name it does not know and
returns them; `main` logs them once the logger exists (the logger's format is itself configuration, so
`config` cannot log): `level=WARN msg="unknown setting, ignored" name=IDP_LISTEN_ADRR`. The name is logged, never
the value (it might be a secret pasted into the wrong variable). This catches the typo class of mistakes
that env-only configuration is otherwise prone to.

*Rejected:*
- *Config files, layered YAML* (picoidp's design): a second configuration language, merge rules to
  document, and a mount to manage. Everything idp needs fits in a dozen variables; what changes at runtime
  lives in the database.
- *Command-line flags as an alternative source:* two sources means precedence rules. The one exception is
  a subcommand later if one is needed (e.g. a health probe), which takes no settings.
- *A config library (viper, envconfig):* the struct is small; `os.LookupEnv` plus a validation function is
  shorter than the library's configuration.

### 3. `IDP_DATABASE_URL`: the scheme picks the dialect

One variable, URL-shaped for all three, so the operator never learns three DSN syntaxes. `internal/db`
translates it into what each driver wants:

| Given | Dialect | Driver input (what `internal/db` hands to GORM) |
|---|---|---|
| `sqlite:/var/lib/idp/idp.db` (also `sqlite:///var/lib/idp/idp.db`) | SQLite | `/var/lib/idp/idp.db?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_txlock=immediate` (pragmas run in this order on every new connection; `busy_timeout` first, so a connection switching to WAL while another holds a lock waits instead of failing with `SQLITE_BUSY`) |
| `sqlite:data/idp.db` | SQLite | the same, path relative to the working directory |
| `postgres://idp:s3cret@db:5432/idp?sslmode=disable` | PostgreSQL | passed through unchanged to pgx (`postgresql://` likewise) |
| `mysql://idp:s3cret@db:3306/idp?tls=true` | MariaDB | a `mysql.Config` with `Net=tcp`, `Addr=db:3306`, `DBName=idp`, `ParseTime=true`, `Loc=UTC`, charset `utf8mb4`, `tls=true` (handed to GORM as `mysql.Config{DSNConfig: …}`, i.e. `idp:s3cret@tcp(db:3306)/idp?parseTime=true&loc=UTC&charset=utf8mb4&tls=true`) |

The SQLite path is everything after `sqlite:`, with a leading `//` removed, so the shaping proposal's
`sqlite:///abs` and the shorter `sqlite:/abs` are the same thing (string handling, not `net/url`, which
splits the two forms into different fields). **Query parameters on a `sqlite:` URL are refused**: they would
let `?_pragma=foreign_keys(0)`, `_txlock=deferred` or `mode=memory` undo the forced settings below.
`sqlite::memory:` is refused too: with a connection pool every connection would get its own empty database.
Tests use temporary files instead (Decision 6).

For MySQL, the URL is parsed into the driver's own `mysql.Config` (`mysql.NewConfig()`), its query
parameters copied in, and then the parameters correctness depends on are set *last*, so they win over
anything the operator passed: `parseTime=true` (so `DATETIME` scans into `time.Time`), `loc=UTC`,
`charset=utf8mb4`. Building the struct instead of templating a string means a password containing `@`, `/`
or `?` survives. No `collation=` is forced: go-sql-driver only knows collations from its built-in table and
refuses `utf8mb4_nopad_bin`, and the column collation (Decision 5) outranks the connection's anyway.

**Logging the URL.** The start-up line is `msg="database" dialect=mysql host=db:3306 name=idp`: built from
the parsed URL, never the raw string, so the password cannot reach the log (spec: No secrets in logs).

The supported MariaDB is 10.11 or newer (the current LTS line, what `mariadb:11` and distribution packages
ship). MySQL 8 speaks the same protocol and will very likely work, but nothing tests it, so nothing claims
it.

*Rejected:*
- *Separate `IDP_DB_DRIVER` + `IDP_DB_DSN`:* two variables that can contradict each other, and the
  operator has to know each driver's DSN dialect (`tcp(host:port)` for MySQL is nobody's intuition).
- *Accepting raw driver DSNs as a fallback:* a second syntax to support forever, for no case the URL form
  cannot express.

### 4. GORM over three drivers; SQLite in pure Go, configured for concurrent use

GORM is the owner's ORM in katalog and it has maintained dialects for all three databases:
`gorm.io/driver/postgres` (pgx), `gorm.io/driver/mysql` (go-sql-driver/mysql) and `github.com/glebarez/sqlite`.
The last one is a GORM dialect on top of `modernc.org/sqlite`, a translation of SQLite's C source to Go, so
the binary needs no C compiler and stays a single static executable (spec: Static build). The usual
`gorm.io/driver/sqlite` wraps `mattn/go-sqlite3`, which needs cgo; that would make `CGO_ENABLED=0` builds
fail and cross-compiling painful.

GORM is opened with `NowFunc: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }`.
GORM's default is local time, so with `TZ` set (the image ships `tzdata`) auto-filled timestamps would carry
an offset; see the time conventions in Decision 5 for why that matters.

Queries use GORM's builder or plain portable SQL. Anything dialect-specific (upserts, `ILIKE`, string
concatenation, `RETURNING`) is avoided; where a dialect difference matters, the work moves into Go. The
proposal's ACL check is the model case: instead of `target_path LIKE prefix || '%'` (concatenation is `||`
in PostgreSQL and SQLite but `CONCAT()` in MariaDB), Go computes the prefixes and the query uses `IN (…)`.

**The SQLite settings, and why each is there.** SQLite is one file; concurrency is managed by file locks.
Without care, two concurrent requests can make each other fail. The DSN in Decision 3 sets:

- `journal_mode(WAL)`: write-ahead logging. Readers no longer block the writer and vice versa; only
  writers exclude each other. Without it, a long admin listing would stall every login.
- `busy_timeout(5000)`: when the database is locked, wait up to 5 s for it instead of failing at once with
  `SQLITE_BUSY`.
- `_txlock=immediate`: every transaction begins with `BEGIN IMMEDIATE`, i.e. takes the write lock at its
  start. This avoids a failure `busy_timeout` cannot fix. A walkthrough with the default, `BEGIN DEFERRED`,
  which starts as a reader on a snapshot and only asks for the write lock at its first write:

  1. Request A begins a transaction and reads user `alice`; A now reads from a snapshot of the database.
  2. Request B begins a transaction and reads `alice` too, from the same snapshot.
  3. A writes (records a login). The write lock is free, A takes it, writes and commits. The database has
     moved on; B's snapshot is now stale.
  4. B writes as well. It gets the write lock only to discover that its snapshot is older than the latest
     commit, and SQLite fails it *at once* with `SQLITE_BUSY_SNAPSHOT`. Waiting cannot help, because B
     already read data that is out of date, so `busy_timeout` does not apply.

  With `BEGIN IMMEDIATE`, B asks for the write lock at step 2, waits (within `busy_timeout`) until A
  commits, and then reads fresh data. Transactions are short in idp, so serialising writers costs nothing
  noticeable. The same property makes "consume once" updates safe on SQLite (Decision 5, conventions);
  the SQLite GORM dialect silently drops `FOR UPDATE`, which is harmless only because of this setting.
- `foreign_keys(1)`: SQLite ignores foreign keys unless told otherwise, per connection. PostgreSQL and
  MariaDB always enforce them; without this pragma the same code would behave differently on SQLite.

*Rejected:*
- *sqlc or hand-written SQL per dialect:* sqlc generates code per engine, so three generated query sets;
  hand-written SQL triples every query. The queries idp needs are simple CRUD plus a few joins.
- *GORM's `AutoMigrate` for the schema:* it only ever adds (no renames, no data migrations, no drops),
  its type choices differ per dialect in ways nobody reviewed, and the schema would exist nowhere as text.
  Migrations are explicit SQL (Decision 5); GORM only reads and writes rows.
- *`mattn/go-sqlite3`:* cgo, see above.

### 5. Migrations: goose, one directory per dialect, same file names, enforced

[goose](https://github.com/pressly/goose) applies numbered SQL files and records the applied version in its
table `goose_db_version`; katalog uses it. idp embeds three directories:

```
backend/migrations/
  sqlite/00001_init.sql      postgres/00001_init.sql      mysql/00001_init.sql      (this change: a no-op)
  sqlite/00002_directory.sql postgres/00002_directory.sql mysql/00002_directory.sql (directory change)
```

**Why a no-op first migration.** `go:embed` refuses a directory with no embeddable files (a `.gitkeep` is
skipped), and goose's provider returns `ErrNoMigrations` when it finds none. Rather than special-casing an
empty set, `00001_init.sql` is a migration whose `-- +goose Up` section is `SELECT 1;`. It makes the very
first start create goose's version table on every dialect, so the full path (embed, provider, version
table, newer-schema check) is exercised from day one.

`db.Migrate(ctx, db, fsys fs.FS)` runs goose's `Provider` API on the dialect's directory (an instance,
unlike goose's package-level functions, so tests can migrate several databases in parallel, and the
`fs.FS` parameter lets tests pass an `fstest.MapFS` fixture). It runs at start, before the listener opens
(spec: Schema migrations). On PostgreSQL and MariaDB it holds goose's migration lock
(`lock.NewPostgresSessionLocker`, `lock.NewMySQLTableLocker`) so that two replicas starting against a fresh
database do not both migrate; SQLite is one file on one host and needs none.

**Writing a migration three times** sounds heavy; in practice it is one file adapted twice. As an
illustration (not part of this change), the first table of `directory` would look like this:

```sql
-- postgres/00002_directory.sql
CREATE TABLE users (
  id            UUID PRIMARY KEY,
  username      TEXT NOT NULL,
  username_key  TEXT NOT NULL UNIQUE,     -- db.Key(username), see below
  enabled       BOOLEAN NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL
);

-- mysql/00002_directory.sql
CREATE TABLE users (
  id            CHAR(36) PRIMARY KEY,
  username      VARCHAR(255) NOT NULL,
  username_key  VARCHAR(255) NOT NULL UNIQUE,
  enabled       BOOLEAN NOT NULL,        -- TINYINT(1)
  created_at    DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- sqlite/00002_directory.sql
CREATE TABLE users (
  id            TEXT PRIMARY KEY,
  username      TEXT NOT NULL,
  username_key  TEXT NOT NULL UNIQUE,
  enabled       INTEGER NOT NULL,
  created_at    DATETIME NOT NULL
);
```

That example also shows the **conventions** every later migration follows. They are written down in
`backend/migrations/README.md` by this change:

| Concern | PostgreSQL | MariaDB | SQLite | Go side |
|---|---|---|---|---|
| Primary key | `UUID` | `CHAR(36)` | `TEXT` | `uuid.UUID`, generated in Go (UUIDv7, time-ordered, so indexes stay compact) |
| Timestamps | `TIMESTAMPTZ` | `DATETIME(6)` | `DATETIME` | written *and bound as query parameters* as `t.UTC().Truncate(time.Microsecond)`; set by Go, never by `DEFAULT now()`; no SQL date functions (`now()`, `datetime('now')`); tests compare with `Equal` |
| Booleans | `BOOLEAN` | `BOOLEAN` | `INTEGER` | `bool` |
| Short text | `TEXT` | `VARCHAR(n)` (indexed columns need a length) | `TEXT` | `string` |
| Structured data | `TEXT` | `TEXT` | `TEXT` | JSON encoded in Go; no JSON operators in SQL |
| Case-insensitive uniqueness | a separate `*_key` column holding the normalised value, with a plain `UNIQUE` index | same | same | `db.Key(s)`: Unicode NFC, then full case folding (`golang.org/x/text/cases.Fold`), before every write and lookup |
| Table collation (MariaDB) | – | `COLLATE=utf8mb4_nopad_bin` on every table and database | – | comparisons are exact everywhere, trailing spaces included; case-folding is done explicitly via `*_key` |
| Identifiers | no word reserved in *any* of the three dialects | e.g. `recursive`, `key`, `rank`, `order` are out | | |
| Consume once | `UPDATE … SET used_at = ? WHERE id = ? AND used_at IS NULL`, then require `RowsAffected == 1` | same | same | never SELECT-then-UPDATE |

The `*_key` convention deserves a word, because each database has its own case-insensitive feature and
they disagree. PostgreSQL would use an index on `lower(username)`. MariaDB's default collation
`utf8mb4_unicode_ci` compares case-*and accent*-insensitively, so `rené` and `rene` collide. SQLite's
`COLLATE NOCASE` folds ASCII only, so `Ä` and `ä` do not. Storing the normalised key explicitly gives the
same answer on all three. The normalisation is one helper, `db.Key`, in this change, so `directory`,
`login` and `oidc` cannot each invent a slightly different one. It is NFC plus *case folding*, not
`strings.ToLower`: lowering is meant for display and misses pairs that folding unifies (German `ß` and
`ẞ`, Greek final `ς` and `σ`).

The MariaDB collation is `utf8mb4_nopad_bin`, not the better-known `utf8mb4_bin`: the latter is a
"PAD SPACE" collation, which ignores trailing spaces when comparing, so `'abc'` and `'abc '` collide in a
`UNIQUE` index there but not on PostgreSQL or SQLite. `nopad_bin` compares byte for byte.

**Why the time convention is this strict.** SQLite has no date type; the driver stores `time.Time` as text,
including the zone offset of the value it was given. Two instants written in different zones then compare
as *strings*: `12:00:00+01:00` (= 11:00Z) sorts after `11:30:00Z` although it is earlier, so
`WHERE expires_at < ?` gives wrong answers. Precision differs too: SQLite keeps nanoseconds, PostgreSQL
rounds to microseconds, MariaDB `DATETIME(6)` truncates to them. Normalising every value to UTC and
microseconds before it reaches SQL makes all three store, compare and return the same thing.

**Why the consume convention.** Login, mfa and oidc each need "use this exactly once": reset tokens,
recovery codes, a TOTP time step, authorization codes, refresh tokens (where a second use must be *detected*,
not just refused). The databases disagree on default isolation (PostgreSQL READ COMMITTED, MariaDB
REPEATABLE READ, SQLite serialised writers), so a read-check-write sequence behaves differently on each.
A single conditional `UPDATE` is atomic on all three: of two concurrent consumers exactly one sees
`RowsAffected == 1`. (MariaDB reports *changed* rows, which is what is wanted here, since setting `used_at`
always changes the row.)

**Why the identifier rule.** MariaDB reserves words the others do not. The shaping proposal's ACL table had a
column `recursive`, which MariaDB rejects in `CREATE TABLE` unless quoted; GORM quotes, hand-written
migration SQL does not. The column will be called `inherit`.

**Enforcement.**
- *Parity test* (`go test ./migrations/`, no database needed): lists the three embedded directories and
  fails unless they contain exactly the same file names. `check.sh` runs it, so a migration added to one
  dialect and forgotten in another fails the structural checks before any database is touched (spec
  scenario "Migration missing for one database").
- *Behaviour:* every store test runs on all three (Decision 6), so a semantic difference, such as a
  column that is nullable in one dialect only, shows up as a failing test.
- *Newer schema refusal:* before migrating, `db.Migrate` compares goose's recorded database version
  (`GetDBVersion`) with the highest embedded version (the last entry of `ListSources()`). This check is
  necessary, not belt-and-braces: goose's `Up` silently does nothing when the database is ahead. If the database is ahead (an older binary was started after a newer one
  migrated), it refuses with `database schema is at version 7, this binary knows up to 5`. Running an
  old binary against a newer schema could silently write rows the new schema no longer expects.
- *No down migrations.* goose supports them; idp does not write them. Rollback is "restore the backup
  and run the previous image". A down migration that is never run in anger is a down migration that does
  not work.

*Rejected:*
- *One SQL file with dialect templating* (`{{uuid}}`, `{{timestamp}}`): a private mini-language that
  covers types but not the real differences (index lengths, `ENGINE=`), so it would leak anyway.
- *Only goose's version table as the parity check:* it says which versions are applied, not whether all
  three directories have them.

### 6. The test harness: every store test on every dialect

```go
func TestCreateUser(t *testing.T) {
    dbtest.Each(t, func(t *testing.T, db *gorm.DB) {
        // db is a fresh, fully migrated database of one dialect
    })
}
```

`dbtest.Each` runs its function as subtests named `sqlite`, `postgres` and `mysql`, so a failure reads
`TestCreateUser/mysql`. Where each database comes from:

- **sqlite**: always available. A file in `t.TempDir()`, migrated, removed with the directory.
- **postgres**: when `IDP_TEST_POSTGRES_URL` is set (a server URL with rights to create databases). Each
  test gets `CREATE DATABASE idp_t_<random>`, is migrated, and at cleanup the test's connection pool is
  closed and the database dropped with `DROP DATABASE … WITH (FORCE)` (PostgreSQL refuses to drop a
  database with open connections otherwise).
- **mysql**: when `IDP_TEST_MYSQL_URL` is set; the same procedure, with
  `CREATE DATABASE … CHARACTER SET utf8mb4 COLLATE utf8mb4_nopad_bin`. The URL must be a user allowed to
  create databases: the MariaDB image's `MARIADB_USER` only gets rights on its one database, so dev and CI
  use `root`.

Each test opens its own small pool (`MaxOpenConns` 4) and packages run in parallel, so both test servers
are started with a raised connection limit (`max_connections=500`), as katalog's CI already needed for
PostgreSQL. MariaDB's default is 151.

`IDP_TEST_REQUIRE=postgres,mysql` turns an unset URL into a test failure instead of a skip. `dev test`
and CI set it, so "all three" cannot silently become "SQLite only". A plain `go test ./...` without any
variables still runs every test on SQLite, which keeps quick local checks quick.

Migrating a fresh database per test is affordable because the schema is small (about 15 tables when
idp-core is complete). katalog clones a migrated template database instead, which PostgreSQL supports
(`CREATE DATABASE … TEMPLATE`) but MariaDB does not; if test time grows, the template trick can be added
for PostgreSQL alone without changing the API.

Both test servers are started with durability off (`fsync=off` for PostgreSQL, `innodb_flush_log_at_trx_commit=0`
and tmpfs for MariaDB): nothing in them outlives a run.

### 7. HTTP server: `net/http`, two middlewares, honest health

- The mux is `http.ServeMux` with Go's method-and-path patterns (`GET /livez`). No router library.
- **Request id**: each request gets a random id, set as `X-Request-Id` on the response and attached to
  every log line of that request. An incoming `X-Request-Id` is adopted only if it matches
  `^[A-Za-z0-9._-]{1,64}$`, so Traefik's ids flow through, but a client cannot inject log content.
- **Access log**: one line per request with method, path, status, duration and request id. **The query
  string is never logged**: OAuth puts authorization codes and state in it (`/callback?code=…`), and the
  password-reset link carries its token there. This is decided now so that no later change has to retrofit
  it.
- **Timeouts**: `ReadHeaderTimeout` 10 s, `IdleTimeout` 120 s. No global `WriteTimeout`: it would cut
  slow-but-legitimate responses; handlers that do work use their request context.
- **`/livez`** answers 200 `ok` whenever the process can answer at all.
- **`/readyz`** pings the database with a 2-second timeout: 200 `ok` or 503 `database unavailable`.
  Migrations run before the listener opens, so a listening process is always migrated; `/readyz` does not
  need to check that again.
- **Shutdown**: `signal.NotifyContext` for SIGINT/SIGTERM, then `server.Shutdown` with
  `IDP_SHUTDOWN_GRACE`, then the database is closed and the process exits 0. If the grace period runs out,
  the remaining connections are closed (`server.Close`), the database is closed, and the process exits 1, so
  an orchestrator can tell a clean stop from a cut-off one. air sends SIGINT and waits (`kill_delay`), so the dev
  loop exercises the same path as production.

### 8. The development stack

As in katalog, everything goes through `development/dev`:

```
development/dev up          start (first start builds the go-dev image and compiles)
development/dev status      services, health, URLs
development/dev logs idp -f
development/dev db          a shell on the current development database (psql / mariadb / sqlite3)
development/dev test        backend/scripts/test.sh with both test servers, IDP_TEST_REQUIRE set
development/dev check       backend/scripts/check.sh
development/dev down        stop, keep data;  reset: also delete the data of the current database
```

**Choosing the database.** `DEV_DB` in `development/.env` is `sqlite` (default), `postgres` or `mariadb`.
`dev` turns it into a compose profile and the matching `IDP_DATABASE_URL`, e.g.:

| `DEV_DB` | Compose profile | `IDP_DATABASE_URL` the idp service gets |
|---|---|---|
| `sqlite` | none | `sqlite:/app/development/data/sqlite/idp.db` |
| `postgres` | `postgres` | `postgres://idp:idp@postgres:5432/idp?sslmode=disable` |
| `mariadb` | `mariadb` | `mysql://idp:idp@mariadb:3306/idp` (the database created with `utf8mb4_nopad_bin` by an init script) |

Switching `DEV_DB` switches to a different, separate data set; nothing is copied between databases. SQLite
is the default because it needs no extra container and is what most small deployments will run.

**Services** (`development/docker-compose.yml`, project name `idp`):

| Service | Port on 127.0.0.1 | What |
|---|---|---|
| `idp` | 8380 | `backend/cmd/idp` under air (`development/air/idp.toml`, watching `cmd`, `internal`, `migrations`) |
| `postgres` | 5462 | profile `postgres`, named volume |
| `mariadb` | 3316 | profile `mariadb`, named volume |
| `postgres-test`, `mariadb-test` | 5463, 3317 | profile `tools`, tmpfs, durability off; started by `dev test` only |
| `tools` | – | profile `tools`: one-off runs of `scripts/*.sh` on the go-dev image |
| `traefik` | :443, dashboard 8395 | `harbor.rand0m.me/public/traefik:v3.6` |

The Go services share katalog's `x-go-service` anchor: they run as the developer's uid, the repository is
mounted at `/app`, and the Go module and build caches live in `~/.cache/idp/`. The go-dev image
(`development/go-dev/Dockerfile`) is `golang:1.26-alpine` plus air, `gcc`/`musl-dev` for `go test -race`,
and `sqlite` for `dev db`. There is no git-daemon, which katalog needed for its git server.

**Traefik** is configured as in katalog (`development/traefik/traefik.yml`, copied, with its comments): one
certificate for `idp.acmealias.org` + `*.idp.acmealias.org` via DNS-01 and lego's `httpreq` provider,
requested by the default TLS store; credentials in the untracked `development/traefik.env` (already filled
by the owner). Routers in this change:

| Host | Service |
|---|---|
| `www.$BASE_DOMAIN` | idp (everything; `admin-ui` later adds `/admin` → `ng serve`) |
| `www.idp.localhost` | idp (for browser automation, which resolves `*.localhost` without DNS, as in katalog) |

The apex `idp.acmealias.org` has no DNS record (checked 2026-12-02), so unlike katalog there is no apex
redirect.

### 9. Production image and CI

`deployment/Dockerfile`:
- *gobuild* stage on `golang:1.26-alpine`: `CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$VERSION"`.
- *idp* stage on `alpine:3.22`: `ca-certificates`, `tzdata`, user `idp` (uid 1000); `/var/lib/idp` created
  and owned by uid 1000 *before* the `VOLUME` line (otherwise a fresh named volume is root-owned and SQLite
  cannot create its file); `ENV IDP_LISTEN_ADDR=:8080`, `EXPOSE 8080`, and `HEALTHCHECK` via busybox
  `wget -qO- http://127.0.0.1:8080/livez`. The image fixes the listen address; changing it means changing
  the healthcheck too, which the deployment README says.

`deployment/build.sh` builds and optionally pushes, taking `REGISTRY`, `TAG`, `PUSH` and `LATEST` as in
katalog. `deployment/docker-compose.example.yml` shows the smallest real deployment: the image on SQLite
with a volume, behind whatever reverse proxy the operator has.

`.gitlab-ci.yml` copies katalog's structure: pipelines for MRs, main and `v*` tags; stage `check`
(`backend:check`, `backend:test` with `postgres:17-alpine` and `mariadb:11` services and `IDP_TEST_REQUIRE`,
`openspec:validate`); stage `publish` (`images`, pushing `harbor.rand0m.me/public/idp` only on main and
tags).

`backend/scripts/check.sh` (the "structural checks" of the spec): fail if `gofmt -l .` prints anything (it
exits 0 either way), `go vet ./...`, `CGO_ENABLED=0 go build ./cmd/idp` (spec: Static build), the migration
parity test `go test ./migrations/`, `go mod tidy -diff`. `backend/scripts/test.sh`: `go test -race -count=1 ./...` (the race detector needs cgo,
which the test image has; the *build* is checked without it).

## Risks / Trade-offs

- [The three migration files drift in meaning while keeping the same names] → the parity test catches
  missing files only; semantic drift is caught by store tests running on all three. A change that adds a
  column without a test touching it could still drift. The convention table makes the adaptation
  mechanical, and reviewers diff the three files side by side.
- [SQLite serialises writers] → idp's writes are small and short (sessions, logins, admin edits); the
  target is one instance for a few thousand users. Deployments that need more run PostgreSQL. Stated in
  `docs/development.md` and later in the deployment README.
- [modernc SQLite is slower than the C library] → by roughly 2× on heavy workloads, irrelevant at idp's
  query volume, and the price of a static binary.
- [`glebarez/sqlite` has had no release since 2024] → it is a thin GORM dialect over `modernc.org/sqlite`,
  which is maintained; the review verified it compiles and works against the modernc version goose pulls in.
  If it rots, forking ~500 lines of dialect code is the fallback.
- [MariaDB, not MySQL, is what is tested] → the scheme is `mysql://` because that is the protocol and
  driver; documentation says "MariaDB 10.11+" and nothing promises MySQL.
- [Per-test database creation slows the suite on PostgreSQL/MariaDB] → acceptable while the schema is
  small; PostgreSQL's template databases are the escape hatch (Decision 6).
- [`IDP_LOG_FORMAT` defaults to JSON, which is unpleasant to read when run by hand] → the dev stack sets
  `text`; production log pipelines want JSON. Defaulting to the production need is the safer error.

## Migration Plan

Nothing exists to migrate from. The change lands as the first commit of the repository's history (after the
shaping documents). The DNS and the Traefik credentials are already in place.

## Open Questions

None. Trusted proxies (`login`), SMTP (`login`) and secrets (`login`, `mfa`, `oidc`) are deliberately
left to the changes that need them.
