## Why

The backend review of 2026-12-05 (`findings/performance-visibility.html`, finding **P1**, medium,
confirmed and measured on all three databases; finding **P12**, low, measured on MariaDB) found that
the binary talks to its database with every knob of Go's connection pool at its default, and pays
for round trips it does not need.

Some vocabulary first, because the whole change is about it:

- A **connection pool** is the set of open network connections (or, for SQLite, open file handles)
  that Go's `database/sql` package keeps between the binary and the database. Every statement borrows
  a connection from the pool and hands it back afterwards. GORM, the library the stores use
  (`gorm.io/gorm`), sits on top of one such pool per process; `db.Open`
  (`backend/internal/db/db.go:116`) creates it and nothing ever tunes it.
- The pool's two limits are **max open** (how many connections may exist at once; default:
  unlimited) and **max idle** (how many of them are kept after use; default: **2**). A connection
  handed back while two others are already idle is closed.
- GORM's **default transaction**: unless `gorm.Config.SkipDefaultTransaction` is set, GORM wraps
  every single `Create`, `Update` or `Delete` in its own `BEGIN … COMMIT`, so one `UPDATE` becomes
  three round trips. The idp's multi-statement writes already open an explicit `gdb.Transaction(…)`
  (22 of them, in `internal/auth`, `internal/directory`, `internal/access`, `internal/stats`), so the
  implicit one protects nothing.
- MariaDB's **`interpolateParams`**: the MariaDB/MySQL driver (`github.com/go-sql-driver/mysql`)
  sends a statement with `?` parameters either as a server-side *prepare* followed by an *execute*
  (two round trips, the driver default) or, with `interpolateParams=true`, as one text statement in
  which the driver has escaped and inserted the values itself (one round trip).

What that costs, from the verifier's measurement (16 concurrent workers, one iteration shaped like a
token exchange at `POST /oauth2/token`, which is 11 to 12 statements):

| iterations/s | SQLite | PostgreSQL | MariaDB |
|---|---:|---:|---:|
| as shipped | 8,565 | 936 | 2,112 |
| pool 16 open / 16 idle | 8,550 | 4,785 | 2,877 |
| + no implicit transaction | 11,271 | 5,904 | 3,057 |
| + `interpolateParams` | – | – | 5,363 |

On PostgreSQL, with more than two requests in flight every connection beyond the second is closed
when it is handed back and reopened for the next statement: a TCP connect, a TLS handshake if the
URL asks for one, authentication and PostgreSQL's per-connection process start, per statement. That is the fivefold loss in the second column. And
because max open is unlimited, a burst opens one connection per concurrent statement: PostgreSQL's
default `max_connections` is 100, MariaDB's 151, and past that statements fail ("too many clients")
and the user sees a 500.

The owner decided on 2026-12-05: **16 connections per process**, documented as per process; MariaDB
gets `interpolateParams=true` **by default, overridable in the URL**.

## What Changes

- **`db.Open` sizes the pool**: 16 open, 16 idle, each connection replaced after 30 minutes. Fixed
  constants, no setting. With two replicas of the idp behind one database that is up to 32
  connections, which `docs/admin/operations.md` says in so many words.
- **`db.Open` turns GORM's implicit transaction off** (`SkipDefaultTransaction: true`), with a comment
  that a write of more than one statement must open its own `Transaction`. Every such write already
  does.
- **`db.Open` returns the error of `gdb.DB()`** (the call that hands out the underlying `*sql.DB`)
  instead of leaving that to the caller.
- **MariaDB: `interpolateParams=true` unless the URL says otherwise.** `mysqlConfig`
  (`backend/internal/db/db.go:90`) sets it only when the URL's query does not name
  `interpolateParams`; `mysql://idp:…@db/idp?interpolateParams=false` keeps the prepare/execute pair.
  The settings that correctness depends on (`parseTime`, `loc`, `charset`) stay forced as before.
- **Docs**: `docs/admin/operations.md` gains a short "Database connections" section: 16 per process,
  how to switch interpolation off, and that the driver refuses interpolation together with one of its
  "unsafe" multibyte collations (`collation=gbk_chinese_ci` and a few others). None of those belongs
  to the `utf8mb4` character set the idp forces, so such a URL already fails at start today and keeps
  failing with or without `interpolateParams=false` (design Decision 3 corrects the shaping
  proposal's wording here).

No new setting, endpoint, table, migration or dependency.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: new requirement "Database connections" (at most 16 per process). "Database selection"
  is unchanged: `interpolateParams` is a speed default the operator may override, not a refusal rule.

## Impact

- `backend/internal/db/db.go`: `poolSize` constant, `Open` (pool limits, `SkipDefaultTransaction`,
  `gdb.DB()` error), `mysqlConfig` (`interpolateParams` default).
- `backend/internal/db/db_test.go`: the three `mysql://` cases of `TestParse` expect
  `interpolateParams=true`, the third shows a URL's own `interpolateParams=false` winning; one small
  test that `Open` caps the pool at 16.
- Unchanged: `backend/internal/db/dbtest/dbtest.go` keeps its cap of 4 connections for the store
  tests; `backend/cmd/idp/main.go`, `backend/cmd/rp/main.go` and `backend/scripts/seed/main.go` call
  `db.Open` as before and get the same pool.
- Docs: `docs/admin/operations.md`.
- Operators: an existing deployment opens at most 16 connections per replica after the upgrade, and a
  MariaDB deployment sends statements with their values inlined (visible in MariaDB's own general or
  slow query log, which the idp does not configure).
- Not in scope: a warning when requests wait for a connection (the review's "noticed" note on
  `sql.DBStats.WaitCount`), and the number of statements per token exchange (finding P7); both are
  separate, later decisions.
