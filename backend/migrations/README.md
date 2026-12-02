# Migrations

[goose](https://github.com/pressly/goose) SQL files, embedded into the binary and applied at start,
before the listener opens (`internal/db.Migrate`). goose records the applied versions in its table
`goose_db_version`.

```
sqlite/00001_init.sql      postgres/00001_init.sql      mysql/00001_init.sql      no-op (SELECT 1)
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
- `00001_init.sql` does nothing on purpose: `go:embed` refuses an empty directory and goose's provider
  refuses an empty set, and with it the whole path (embed, provider, version table, newer-schema check)
  runs from the very first start.

## Conventions

Every migration and every store follows these, so the same Go code behaves the same on all three
databases.

| Concern | PostgreSQL | MariaDB | SQLite | Go side |
|---|---|---|---|---|
| Primary key | `UUID` | `CHAR(36)` | `TEXT` | `uuid.UUID`, generated in Go (UUIDv7, time-ordered, so indexes stay compact) |
| Timestamps | `TIMESTAMPTZ` | `DATETIME(6)` | `DATETIME` | written *and bound as query parameters* as `t.UTC().Truncate(time.Microsecond)`; set by Go, never by `DEFAULT now()`; no SQL date functions (`now()`, `datetime('now')`); tests compare with `Equal` |
| Booleans | `BOOLEAN` | `BOOLEAN` | `INTEGER` | `bool` |
| Short text | `TEXT` | `VARCHAR(n)` (indexed columns need a length) | `TEXT` | `string` |
| Structured data | `TEXT` | `TEXT` | `TEXT` | JSON encoded in Go; no JSON operators in SQL |
| Case-insensitive uniqueness | a separate `*_key` column holding the normalised value, with a plain `UNIQUE` index | same | same | `db.Key(s)`: Unicode NFC, then full case folding, before every write and lookup |
| Table collation (MariaDB) | – | `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin` on every table | – | comparisons are exact everywhere, trailing spaces included |
| Identifiers | no word reserved in *any* of the three dialects | e.g. `recursive`, `key`, `rank`, `order` are out | | |
| Consume once | `UPDATE … SET used_at = ? WHERE id = ? AND used_at IS NULL`, then require `RowsAffected == 1` | same | same | never SELECT-then-UPDATE |
| Queries | portable SQL or GORM's builder | | | no upserts, `ILIKE`, `\|\|`/`CONCAT`, `RETURNING`; where dialects differ, the work moves into Go (e.g. compute prefixes in Go and query `IN (…)` instead of `LIKE prefix \|\| '%'`) |

An example, the shape of a first table:

```sql
-- postgres/00002_directory.sql
CREATE TABLE users (
  id            UUID PRIMARY KEY,
  username      TEXT NOT NULL,
  username_key  TEXT NOT NULL UNIQUE,     -- db.Key(username)
  enabled       BOOLEAN NOT NULL,
  created_at    TIMESTAMPTZ NOT NULL
);

-- mysql/00002_directory.sql
CREATE TABLE users (
  id            CHAR(36) PRIMARY KEY,
  username      VARCHAR(255) NOT NULL,
  username_key  VARCHAR(255) NOT NULL UNIQUE,
  enabled       BOOLEAN NOT NULL,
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
