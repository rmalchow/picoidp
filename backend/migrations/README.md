# Migrations

[goose](https://github.com/pressly/goose) SQL files (and, rarely, Go migrations: below), embedded into
the binary and applied at start, before the listener opens (`internal/db.Migrate`). goose records the
applied versions in its table `goose_db_version`.

```
sqlite/00001_baseline.sql  postgres/00001_baseline.sql  mysql/00001_baseline.sql  the whole schema, the root folder, the admin client
sqlite/00002_….sql         postgres/00002_….sql         mysql/00002_….sql         the next change
```

- **One directory per dialect, same file names.** A migration is added to all three or to none.
  `go test ./migrations/` (part of `backend/scripts/check.sh`) fails when the three directories differ
  in their file names. Semantic drift (a column nullable in one dialect only) is caught by the store
  tests, which run on all three (`internal/db/dbtest`); reviewers diff the three files side by side.
- **Up only.** No `-- +goose Down` sections: rollback is "restore the backup and run the previous
  image". A down migration that is never run in anger is one that does not work.
- **Never edit a migration that has shipped.** Add a new one.
- **Newer schema refused.** A binary started against a database whose version is higher than its
  newest migration refuses to start (`database schema is at version 7, this binary knows up to 5`),
  because goose's `Up` would silently do nothing and the old binary would write rows the new schema no
  longer expects.
- **Locking.** On PostgreSQL (advisory session lock) and MariaDB (goose's lock table `goose_lock`) two
  replicas starting at once apply each migration once. SQLite is one file on one host and takes none.
- **The series restarted at 0.3.0.** `00001_baseline.sql` is the whole schema as of 0.3.0 (the common
  table `directory_objects` and the kind tables, object-query); the 29 migrations of 0.1–0.2.x are gone.
  A database created by 0.2.x or earlier is **refused** before goose runs, untouched, with a message
  saying to recreate it empty (`internal/db.Migrate`): it has applied versions in `goose_db_version`
  but no `directory_objects` table, which is the marker the check relies on. Never drop or rename
  `directory_objects` without moving that check.

## Go migrations

A migration may be a Go function instead of an SQL file, **only for a data move that portable SQL
cannot do**: generated ids (SQLite has no UUID function), per-dialect string functions (`||` against
`CONCAT()`), graph walks. Schema changes stay in SQL files, where the three dialects are reviewed
side by side.

- **There are none at present**, and so no hook for them: the first one adds a function in this
  package returning them and passes it where `internal/db.Migrate` passes `nil` to `migrate`, which
  registers them with goose itself (`goose.WithGoMigrations`), so no caller can run the SQL files
  without them. goose runs Go and SQL migrations in one version sequence, under the same lock and in
  the same `goose_db_version` table.
- **Version numbers are shared with the SQL files.** A Go migration's version has no file in any
  dialect directory; the next SQL file skips it.
- **Frozen like an SQL file once shipped.** It uses its own row structs (never the stores' models,
  which follow the current schema) and only `Raw`/`Exec` with explicit columns: no hooks,
  associations or `Save`, so a GORM upgrade does not change what it does. It runs in goose's
  transaction (`GoFunc.RunTx`) through a GORM session bound to it, so placeholders and time binding
  are GORM's per dialect.
- It must be a no-op on a fresh database and on a rerun.

**MariaDB files with several DDL statements must be re-runnable.** MariaDB commits every DDL
statement at once, so goose's transaction does not protect such a file: a failure halfway leaves the
statements before it applied and the version unrecorded, and the next start runs the file again. Write
it to survive that: `CREATE TABLE IF NOT EXISTS` with every index inline (or `CREATE INDEX IF NOT
EXISTS`), `ADD CONSTRAINT … FOREIGN KEY IF NOT EXISTS`, rows by `INSERT … SELECT … FROM DUAL WHERE NOT
EXISTS`, `DROP TABLE IF EXISTS` of every temporary table first, a rebuilt table swapped in with one
atomic `RENAME TABLE old TO old_x, new TO old`, and foreign keys named (`CONSTRAINT
<table>_<column>_fk`), since InnoDB's generated names are known to nobody and constraint names are
database-wide. `mysql/00001_baseline.sql` is the example: a rerun from any point ends in the same
schema.

## Conventions

Every migration and every store follows these, so the same Go code behaves the same on all three
databases.

| Concern | PostgreSQL | MariaDB | SQLite | Go side |
|---|---|---|---|---|
| Primary key | `UUID` | `CHAR(36)` | `TEXT` | `uuid.UUID`, generated in Go (UUIDv7, time-ordered, so indexes stay compact) |
| Timestamps | `TIMESTAMPTZ`, read in UTC (pgx `ScanLocation`, `internal/db`) | `DATETIME(6)`, read in UTC (`loc=UTC`) | `DATETIME` (text with `+00:00`, compared as text, so every value must be UTC), read in UTC by the driver | written *and bound as query parameters* as `t.UTC().Truncate(time.Microsecond)`; set by Go, never by `DEFAULT now()`; no SQL date functions (`now()`, `datetime('now')`); tests compare with `Equal`; the process runs in UTC (`time.Local`, `cmd/idp`) |
| Booleans | `BOOLEAN` | `BOOLEAN` | `INTEGER` | `bool` |
| Short text | `TEXT` | `VARCHAR(n)` (indexed columns need a length) | `TEXT` | `string` |
| Structured data | `TEXT` | `TEXT` | `TEXT` | JSON encoded in Go; no JSON operators in SQL |
| Case-insensitive uniqueness | a separate `*_key` column holding the normalised value, with a plain `UNIQUE` index | same | same | `db.Key(s)`: Unicode NFC, then full case folding, before every write and lookup |
| Generated columns | `GENERATED ALWAYS AS (…) STORED` | `AS (…) PERSISTENT` | `GENERATED ALWAYS AS (…) STORED` | never written by Go; used where a `UNIQUE` index must skip some rows (`directory_objects.name_unique`: `NULL` for folders) |
| Paths (`directory_objects.path`) | `TEXT COLLATE "C"` | `VARCHAR(640)` (the table's binary collation) | `TEXT` (binary by default) | compared in byte order: "at or below X" is `path >= X AND path < directory.PathEnd(X)`, served by the `UNIQUE (path)` index |
| Table collation (MariaDB) | – | `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin` on every table | – | comparisons are exact everywhere, trailing spaces included |
| Identifiers | no word reserved in *any* of the three dialects | e.g. `recursive`, `key`, `rank`, `order` are out | | |
| Consume once | `UPDATE … SET used_at = ? WHERE id = ? AND used_at IS NULL`, then require `RowsAffected == 1` | same | same | never SELECT-then-UPDATE |
| Queries | portable SQL or GORM's builder | | | no upserts, `ILIKE`, `\|\|`/`CONCAT`, `RETURNING`; where dialects differ, the work moves into Go (e.g. compute prefixes in Go and query `IN (…)` instead of `LIKE prefix \|\| '%'`). One exception: the statistics add to `event_counts` with GORM's `clause.OnConflict` (`count = event_counts.count + n`), which GORM renders per dialect; adding is what lets several instances count into one row (`internal/stats`) |

An example, the shape of a table (cut down from the baseline):

```sql
-- postgres
CREATE TABLE objects (
  id          UUID PRIMARY KEY,
  path        TEXT COLLATE "C" NOT NULL UNIQUE,  -- compared in byte order
  name        TEXT NOT NULL,
  name_key    TEXT NOT NULL,                     -- db.Key(name)
  enabled     BOOLEAN,
  created_at  TIMESTAMPTZ NOT NULL
);

-- mysql
CREATE TABLE IF NOT EXISTS objects (
  id          CHAR(36) PRIMARY KEY,
  path        VARCHAR(640) NOT NULL UNIQUE,      -- binary through the table's collation
  name        VARCHAR(255) NOT NULL,
  name_key    VARCHAR(255) NOT NULL,
  enabled     BOOLEAN,
  created_at  DATETIME(6) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin;

-- sqlite
CREATE TABLE objects (
  id          TEXT PRIMARY KEY,
  path        TEXT NOT NULL UNIQUE,
  name        TEXT NOT NULL,
  name_key    TEXT NOT NULL,
  enabled     INTEGER,
  created_at  DATETIME NOT NULL
);
```

## Why

- **`*_key` columns.** Each database has its own case-insensitive feature and they disagree:
  PostgreSQL would index `lower(username)`; MariaDB's default `utf8mb4_unicode_ci` is also
  accent-insensitive, so `rené` and `rene` collide; SQLite's `COLLATE NOCASE` folds ASCII only, so `Ä`
  and `ä` do not. Storing the normalised key gives the same answer on all three. `db.Key` is case
  *folding*, not `strings.ToLower`: folding unifies pairs lowering misses (`ß`/`ẞ` → `ss`, `ς`/`σ`).
- **`utf8mb4_nopad_bin`, not `utf8mb4_bin`.** The latter is a PAD SPACE collation: `'abc'` and
  `'abc '` collide in a `UNIQUE` index on MariaDB but not on PostgreSQL or SQLite. `nopad_bin` compares
  byte for byte. (The connection gets no `collation=`: the driver only knows collations from a built-in
  table and refuses this one; the column collation outranks the connection's anyway.)
- **Timestamps.** SQLite has no date type; the driver stores `time.Time` as text including its zone
  offset, and text compares as text: `12:00:00+01:00` (= 11:00Z) sorts after `11:30:00Z` although it is
  earlier, so `WHERE expires_at < ?` goes wrong. Precision differs too: SQLite keeps nanoseconds,
  PostgreSQL rounds to microseconds, MariaDB `DATETIME(6)` truncates. UTC microseconds everywhere make
  all three store, compare and return the same. GORM's own `NowFunc` is set to the same.
- **Consume once.** The databases disagree on default isolation (PostgreSQL READ COMMITTED, MariaDB
  REPEATABLE READ, SQLite serialised writers), so read-check-write behaves differently on each. One
  conditional `UPDATE` is atomic on all three: of two concurrent consumers exactly one sees
  `RowsAffected == 1`. (MariaDB reports *changed* rows, which is right here: setting `used_at` always
  changes the row.)
- **Identifiers.** MariaDB reserves words the others do not (`recursive`); GORM quotes identifiers,
  hand-written migration SQL does not.
- **SQLite connection settings** (forced by `internal/db`, which is why `sqlite:` URLs take no query
  parameters): `busy_timeout(5000)` waits for a lock instead of failing at once; `foreign_keys(1)`
  enforces foreign keys as the servers do; `journal_mode(WAL)` lets readers and the writer proceed
  together; `_txlock=immediate` starts every transaction with the write lock, so two transactions that
  read and then write cannot fail with `SQLITE_BUSY_SNAPSHOT` (which `busy_timeout` cannot help), and
  "consume once" is safe even though the SQLite dialect drops `FOR UPDATE`.
