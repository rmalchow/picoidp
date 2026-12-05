## Context

### How the binary reaches its database today

`IDP_DATABASE_URL` is parsed once at start by `db.Parse` (`backend/internal/db/db.go:45`) into a
`db.Target`; `db.Open` (`db.go:116`) picks the GORM dialector for SQLite, PostgreSQL or MariaDB and
ends in

```go
// backend/internal/db/db.go:142
return gorm.Open(d, &gorm.Config{
    Logger:         gormLogger{log},
    NowFunc:        func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
    TranslateError: true,
})
```

`gorm.Open` creates a `*sql.DB`: Go's `database/sql` handle, which is not one connection but a
**connection pool**, a set of open connections that statements borrow and return. Nothing in the
binary ever tunes it. The only call to `SetMaxOpenConns` in the module is in the store-test helper
(`backend/internal/db/dbtest/dbtest.go:155`, a cap of 4 so that three dialects' test databases are
not flooded). Production therefore runs with `database/sql`'s defaults:

| pool knob | default | what it means here |
|---|---|---|
| `MaxOpenConns` | 0 = unlimited | a burst of 200 concurrent statements opens 200 connections |
| `MaxIdleConns` | 2 | a connection returned while 2 are idle is **closed** |
| `ConnMaxLifetime` | 0 = forever | a connection cut by a firewall or a database failover is found dead on first use |
| `ConnMaxIdleTime` | 0 = forever | (same) |

The hot paths borrow often. A token exchange at `POST /oauth2/token` (`backend/internal/oidc`) is 11
to 12 statements, each checking a connection out and back in (findings P1 and P7). With three or more
requests in flight, every return beyond the second idle connection closes it and the next statement
opens a fresh one: on PostgreSQL a TCP connect, the TLS handshake if `sslmode` asks for it, the
authentication exchange and the start of a server process, per statement.

### GORM's default transaction

Unless `SkipDefaultTransaction` is set, GORM wraps each standalone `Create`, `Update`, `Updates`,
`Delete` in its own transaction: `BEGIN; UPDATE sessions SET last_seen_at = … ; COMMIT` is three round
trips for one statement that is atomic by itself. A two-client walkthrough of why it is pointless
here: user alice's browser refreshes `/profile` while her phone's app refreshes a token. Each request
runs `UPDATE sessions …` respectively `UPDATE grants …`; each single `UPDATE` is already atomic in all
three databases, with or without `BEGIN`. Where the idp needs several statements to land together, it
says so: there are 22 explicit `gdb.Transaction(func(tx *gorm.DB) error { … })` blocks, in
`internal/auth` (`service.go` `ChangePassword`, `resets.go`, `recovery.go`, `totp.go`,
`passkeys.go`, `verify.go`, `events.go`), `internal/directory/service.go`, `internal/access/grant.go`
and `internal/stats/stats.go`. A `grep` over the module for the GORM calls that issue several
statements on their own (`Save`, `FirstOrCreate`, `CreateInBatches`, `Association(…)`) and for GORM
hooks (`BeforeCreate`, `AfterCreate`, `BeforeSave`, `BeforeUpdate`, …) finds none outside tests.

### MariaDB's prepare/execute pair

`mysqlConfig` (`db.go:90`) builds the MariaDB driver's `gomysql.Config` from the URL and then forces
the settings correctness depends on: `ParseTime = true`, `Loc = time.UTC`, charset `utf8mb4`. It
leaves `InterpolateParams` at the driver default, `false`. The driver
(`github.com/go-sql-driver/mysql` v1.10.1) then sends every statement that has `?` parameters as
`COM_STMT_PREPARE`, `COM_STMT_EXECUTE` and `COM_STMT_CLOSE`: two round trips that wait for an answer
instead of one. With `interpolateParams=true` the driver escapes each value itself and sends one
`COM_QUERY` with the values in place. PostgreSQL (pgx caches prepared statements per connection) and
SQLite (in-process) do not have this cost.

### What the verifier measured

16 concurrent workers, one iteration shaped like a token exchange, on the development stack's three
databases (`findings/performance-visibility.html`):

| iterations/s | SQLite | PostgreSQL | MariaDB |
|---|---:|---:|---:|
| as shipped | 8,565 | 936 | 2,112 |
| pool 16 open / 16 idle | 8,550 | 4,785 | 2,877 |
| + `SkipDefaultTransaction` | 11,271 | 5,904 | 3,057 |
| + `interpolateParams` | – | – | 5,363 |

The verifier also applied the three edits to a scratch copy with the store-test pool at **one**
connection: every package passed on SQLite, except the three `mysql://` cases of `TestParse`, whose
expected DSN strings lack `interpolateParams=true` (as predicted). So no tested code path asks for a
second connection while it holds one in a transaction. Argon2id hashing, the slow part of
`ChangePassword`, `ResetPassword` and the rehash on sign-in, runs before their transactions open, so
no connection is held during it.

## Goals / Non-Goals

**Goals:**

- A bounded pool, the same on all three databases, sized so PostgreSQL stops reconnecting under
  concurrency and a burst cannot exhaust the server's connection limit.
- No round trips that buy nothing: no implicit transaction, no prepare/execute pair on MariaDB.
- An operator can work out how many connections the idp opens from one sentence of the docs.

**Non-Goals:**

- A setting for the pool size.
- Fewer statements per token exchange (finding P7: measure after this change, then decide).
- A warning when requests wait for a free connection (`sql.DBStats.WaitCount`, the review's "noticed"
  list); worth considering once the pool has a limit, but a separate decision.

## Decisions

### 1. Sixteen connections per process, open and idle alike, as a constant

```go
// backend/internal/db/db.go
// poolSize is the most database connections one process holds. Per process: two replicas behind
// one database hold up to twice as many. Open and idle are equal, so a connection is never
// closed for being an idle surplus.
const poolSize = 16
```

and after `gorm.Open`:

```go
sqlDB, err := gdb.DB()
if err != nil {
    return nil, err
}
sqlDB.SetMaxOpenConns(poolSize)
sqlDB.SetMaxIdleConns(poolSize)
sqlDB.SetConnMaxLifetime(30 * time.Minute)
return gdb, nil
```

- **16** is the owner's number. It is far below every default server limit (PostgreSQL
  `max_connections` 100, MariaDB 151), so two or three replicas plus an operator's `psql` fit, and it
  matches the concurrency the verifier measured at (16 workers), where it removed the reconnects.
- **Idle = open**: a returned connection is always kept. Keeping 16 idle connections costs the server
  little (one PostgreSQL backend process each, one MariaDB thread each) and is exactly what removes the
  reconnect-per-statement pattern.
- **30-minute lifetime**: connections are replaced in the background now and then, so a connection a
  firewall or load balancer silently dropped, or one still pointing at a failed-over primary, does
  not live forever. 30 minutes is well under MariaDB's default `wait_timeout` (8 hours), after which
  the server itself closes idle connections. No `ConnMaxIdleTime`: with idle = open it would only
  shrink the pool in quiet periods and reopen it at the next burst.
- **`gdb.DB()`'s error is returned** by `Open`. Today `cmd/idp/main.go:71` calls `gdb.DB()` again
  after `Open` and handles the error there; that call stays (it needs the handle for `Close`), it just
  cannot fail any more in practice.
- **All three callers get the same pool**: `cmd/idp`, `cmd/rp` (the development relying party, which
  shares the database) and `scripts/seed`. The store tests keep their own cap: `dbtest.go` calls
  `SetMaxOpenConns(4)` after `Open`, and `database/sql` lowers max idle to max open when max open is
  smaller, so the tests run with 4/4 as before.
- **SQLite gets 16 too.** The file is opened in WAL mode with `_txlock=immediate` and a 5-second
  `busy_timeout` (`sqlitePragmas`, `db.go:31`): readers run in parallel, writers queue on the file
  lock. The measurement shows no loss at 16 (8,565 vs 8,550) and a gain once the implicit transaction
  is gone.

Rejected:

- **A setting (`IDP_DATABASE_MAX_CONNECTIONS`).** Nobody asked for one; 16 fits every default server
  limit, and a setting is one more line in `docs/admin/configuration.md` and one more thing to get
  wrong. If a deployment ever needs another number, adding the setting then is a small change.
- **`4 × GOMAXPROCS`** (a size that follows the CPUs, a common rule of thumb). It moves with the
  container's CPU quota, so the same image opens a different number of connections on different
  hosts, and an operator who sizes `max_connections` wants one number to multiply by replicas.
- **Max idle below max open** (say 16 open, 4 idle). That reintroduces the closing and reopening
  under sustained load, the very thing being fixed.

### 2. No implicit transaction

```go
gdb, err := gorm.Open(d, &gorm.Config{
    …
    // A single statement is atomic by itself; every write of more than one statement opens an
    // explicit Transaction. A new multi-statement write must do the same: GORM no longer wraps
    // Create, Update and Delete in a transaction of its own.
    SkipDefaultTransaction: true,
})
```

Before/after for the session touch on every signed-in page, as the database sees it:

```
before:  BEGIN                                 after:  UPDATE sessions SET last_seen_at=? WHERE id=?
         UPDATE sessions SET last_seen_at=? …
         COMMIT
```

Rejected:

- **Keeping the default and accepting the cost.** It buys atomicity only for GORM calls that issue
  several statements behind one method call; the module has none (see Context), and the 22 explicit
  transactions are unaffected because `Transaction` opens its own `BEGIN` regardless of this flag.

### 3. MariaDB: interpolation on by default, the URL may switch it off

```go
// backend/internal/db/db.go, mysqlConfig, next to the forced settings
// A default, not forced: one round trip per statement instead of prepare + execute. The URL may
// still say interpolateParams=false.
if !u.Query().Has("interpolateParams") {
    cfg.InterpolateParams = true
}
```

Three URLs and what the driver gets:

| `IDP_DATABASE_URL` | `InterpolateParams` |
|---|---|
| `mysql://idp:…@db:3306/idp` | `true` (the new default) |
| `mysql://idp:…@db:3306/idp?interpolateParams=false` | `false` (the operator's choice) |
| `mysql://idp:…@db:3306/idp?interpolateParams=true` | `true` |

Safety: interpolation means the driver, not the server, escapes the values. That is safe as long as
the connection's character set cannot hide a backslash inside a multibyte character; the driver keeps
a list of collations where it can (`gbk_chinese_ci`, `big5_chinese_ci`, `sjis_japanese_ci`,
`cp932_*`, `gb18030_*`, …, `unsafeCollations` in its `collations.go`) and refuses to connect when
interpolation meets one of them ("interpolateParams can not be used with unsafe collations"). The
idp forces the character set `utf8mb4`, and none of those collations belongs to `utf8mb4`. So a URL
naming one of them already fails today, at the first connection, because the driver sends
`SET NAMES utf8mb4 COLLATE gbk_chinese_ci` and MariaDB answers
`ERROR 1253: COLLATION 'gbk_chinese_ci' is not valid for CHARACTER SET 'utf8mb4'` (checked against
the development stack's `mariadb:11`). With this change such a URL fails with the driver's message
instead, and `interpolateParams=false` would not rescue it. The docs say this in one sentence; the
shaping proposal's wording ("refused unless it also says `interpolateParams=false`") would have
promised a way out that does not exist. The driver's check covers only its own `collation`
parameter; the other way to change the connection's character set, a system variable in the URL,
is closed by Decision 4.

The URL key is matched as written, like the driver matches it: `interpolateparams=false` is not
the driver's parameter but an unknown one, which the driver sends to the server as
`SET interpolateparams = false`, and MariaDB refuses that at the first connection. So a misspelt
override fails loudly instead of silently leaving interpolation on.

Interpolated values reach MariaDB as part of the statement text, so they show in MariaDB's own
general or slow query log if an operator turns those on (ids, hashes and timestamps; the idp never
sends a password, only its Argon2id hash). The binary's own SQL log is unchanged: `gormLogger`
drops parameter values before GORM renders a statement (`ParamsFilter`, `db.go:196`), and GORM
renders from its own placeholders, not from the driver's interpolated text.

Rejected:

- **GORM's `PrepareStmt: true`** (a cache of prepared statements per connection). It keeps a
  server-side statement per distinct SQL text per connection; the idp's `IN (?,?,…)` lists of varying
  length make many distinct texts, so the cache grows with use and holds server memory. Interpolation
  gets the same single round trip with no state.
- **Forcing `interpolateParams` like `parseTime`.** `parseTime`, `loc` and `charset` are forced because
  the idp is wrong without them; interpolation is only speed, so the operator's URL wins (owner
  decision).
- **Refusing an unsafe collation in `db.Parse`**, so the error would name `IDP_DATABASE_URL` at
  configuration time. The driver's list is unexported, copying it would drift, and such a URL never
  worked anyway (see above).
- **Turning it on for PostgreSQL** (pgx's `default_query_exec_mode=simple_protocol`): pgx already
  caches its prepared statements per connection, so there is no second round trip to save.

### 4. MariaDB: refuse URL parameters that change the connection's character set

Found in review. Interpolation is safe only while the driver and the server agree on the bytes of
the connection's character set (Decision 3). The idp forces `utf8mb4` through the driver's own
`charset` parameter, and the driver checks its own `collation` parameter against its unsafe list.
But every query parameter the driver does not know is passed through as a **system variable**: after
connecting it runs `SET <name> = <value>` with the URL's key and value (`handleParams` in the
driver's `connection.go`). Nothing checks those. A walkthrough with
`IDP_DATABASE_URL=mysql://idp:…@db/idp?character_set_client=gbk`:

1. Each new connection runs `SET NAMES utf8mb4` and then `SET character_set_client = gbk`. The driver
   still believes it talks `utf8mb4`; the server now decodes incoming statement text as GBK.
2. Someone types the login name `€' OR 1=1 -- ` on `/login`. `€` is valid UTF-8, the bytes
   `e2 82 ac`.
3. The driver interpolates and escapes the quote: `… WHERE login_key = '€\' OR 1=1 -- '`, on the
   wire `… 27 e2 82 ac 5c 27 20 4f 52 …`.
4. The server reads GBK: `e2 82` is one character, `ac 5c` is **another** (GBK's second byte may be
   `0x5c`), and the following `27` is a bare quote that ends the string. `OR 1=1` is now SQL.

Reproduced during review against the development stack's `mariadb:11` (the store-test container):
with `?character_set_client=gbk` and interpolation on, `SELECT ? AS v, 0 AS x` with the value
`€' AS v, 1 AS x -- ` returned `x = 1`; without the parameter it returned the value intact and
`x = 0`.

With prepared statements (the old default) the value never passes through the SQL text, so step 4
cannot happen; the URL "only" garbled every non-ASCII value stored. Making interpolation the default
turns a misconfiguration into an injection, so this change closes it.

```go
// backend/internal/db/db.go, mysqlConfig, after ParseDSN
for k, v := range cfg.Params {
    if setsCharset(k) || setsCharset(v) {
        return nil, errors.New("mysql: the character set is not configurable; idp uses utf8mb4")
    }
}

// setsCharset: only the letters of s, lower-cased, contain "characterset", "charset",
// "collation" or "names".
```

The value is checked as well as the name (found in verification). The driver writes both into the
statement verbatim, comma-joined, so a value can carry a second assignment: with
`?autocommit=1,character_set_client=gbk` the key is `autocommit` and the value
`1,character_set_client=gbk`, and the driver runs `SET autocommit = 1,character_set_client=gbk`,
which MariaDB accepts as two assignments. `?autocommit=1,NAMES%20gbk` does the same through
`SET autocommit = 1,NAMES gbk`. A key-only check let both through. Comparing only the letters
(`character_set_client` becomes `charactersetclient`, `CHARACTER SET` becomes `characterset`) keeps
case, underscores, spaces and `@@session.` from hiding a match; the price is that a legitimate value
spelling one of the four words is refused too, and no system variable the idp could want has one.

| URL parameter | where it goes | result |
|---|---|---|
| `charset=latin1` | the driver's own field | overridden to `utf8mb4` (as today) |
| `collation=utf8mb4_bin` | the driver's own field | used (as today) |
| `collation=gbk_chinese_ci` | the driver's own field | fails at the first connection (Decision 3) |
| `character_set_client=gbk`, `@@session.collation_connection=…`, `names=gbk`, `autocommit=1,NAMES%20gbk` | `cfg.Params`, a `SET` | **refused** by `db.Parse`, naming `IDP_DATABASE_URL` |
| `sql_mode=…`, `wait_timeout=600` | `cfg.Params`, a `SET` | allowed (as today); `NO_BACKSLASH_ESCAPES` is safe, the driver reads it from the server's status flags |

The check matches on substrings, case-insensitively, because MariaDB's variable names are
case-insensitive and may carry `@@`, `@@session.` or `session.` in front. The error names neither key
nor value (the `Parse` rule: its errors never quote the URL).

Rejected:

- **Documenting it only.** Leaves an injection one URL parameter away, on by default.
- **Refusing every value with a comma**, the separator a second assignment needs. Also refuses a
  legitimate list such as `sql_mode='STRICT_ALL_TABLES,NO_ZERO_DATE'`.
- **Switching interpolation off when such a parameter is present.** Silently changes behaviour and
  still stores garbled text; the parameter has no working use with the idp.
- **An allowlist of system variables**, or refusing every unknown parameter. Refuses more than the
  hole needs and breaks URLs that work today (`sql_mode`, timeouts); the existing rule is "refuse
  what breaks the idp", as with PostgreSQL's `TimeZone`.
- **Leaving it for a later change.** The hole is created by Decision 3, so it is closed with it.

### 5. The spec states the bound, not the knobs

The new `platform` requirement "Database connections" says only that a process holds at most 16
connections, with one scenario. Lifetime, idle count, `SkipDefaultTransaction` and interpolation are
performance choices with no externally visible contract beyond speed; putting them in the spec would
freeze tuning decisions. The bound is in the spec because an operator sizes `max_connections` on it.
"Database selection" lists what the URL may not say; it gains the refusal of Decision 4 as one
clause and one scenario, and `interpolateParams` remains allowed.

### 6. Tests: the minimum

- `backend/internal/db/db_test.go` `TestParse`: the three `mysql://` cases expect
  `interpolateParams=true` in the formatted DSN; the third case (the one that already shows forced
  settings winning over the operator's) adds `interpolateParams=false` to its URL and expects it to be
  kept, pinning "the URL may override".
  The case's comment says both things it now shows: the forced settings win, and
  `interpolateParams` is a default the URL may switch off.
- One small test that `Open` on a SQLite file in `t.TempDir()` reports
  `sqlDB.Stats().MaxOpenConnections == 16`: the core behaviour the spec states.
- One entry in `TestParseRefuses`: `mysql://idp:s3cret@db/idp?character_set_client=gbk` (a
  security-relevant refusal, which the test policy asks to pin).

Rejected: a concurrency test that fires 50 goroutines and counts connections (it would test
`database/sql`, not the idp), and a test per pool knob or for `SkipDefaultTransaction` (behaviour
preserved; the full suite on three databases is the check, and the verifier already ran it at a pool
of one).

### 7. Where the docs go

A short section "Database connections" in `docs/admin/operations.md`, after "Health": 16 per process
(two replicas: up to 32, plus whatever else connects), the `interpolateParams=false` override for
MariaDB, and the unsafe-collation sentence. Rejected: explaining the pool in the `IDP_DATABASE_URL`
row of `docs/admin/configuration.md`; that row is already long and lists what the URL must not say,
while this is operating information.

Found in review, the other pages that state a fact this change alters:

- `docs/admin/configuration.md`, "Not configurable": a table of values "fixed in the binary … so you
  don't look for a variable", which already lists a per-process cap (the sign-up mail cap). One row:
  `Database connections | at most 16 per process`. The `IDP_DATABASE_URL` row, which lists what the
  URL must not say, gains "a `mysql://` URL sets no character set or collation variable".
- `docs/admin/operations.md`, "Upgrade notes" ("behaviour changes an operator must act on"): one
  row, "Database connections | none | at most 16 connections per replica: check `max_connections`
  covers replicas × 16; a MariaDB URL with a `character_set_*` or `collation_*` parameter is refused
  at start: remove it." The `TimeZone=` row is the precedent.
- `docs/admin/installation.md`, MariaDB paragraph: "other driver parameters can be given in the
  query string" gains the exception and the `interpolateParams` default.

These files are built into the embedded documentation site, whose build checks frontmatter and
links; it runs in `development/dev ui-check`, so that runs once although `frontend/` is unchanged.

## Risks / Trade-offs

- **A bounded pool can deadlock** if code inside a transaction asks the pool for a second connection
  (for example by calling a store method on the outer `gdb` instead of `tx`): with 16 such requests at
  once, all 16 hold a connection and wait for a 17th. The suite passes at a pool of one, so no tested
  path does this today; a future one would show up as requests hanging until their context ends.
  Mitigation: the comment at `SkipDefaultTransaction` and the existing habit of passing `tx` down.
- **A future multi-statement GORM call is no longer atomic by accident.** Mitigation: the comment in
  `Open`; none exists today.
- **Queueing instead of failing.** Under a burst beyond 16 concurrent statements, requests now wait
  for a connection instead of opening one. That is the point (the database is protected), but slow
  queries now also slow requests that wait; the slow-statement warning (over 200 ms) still shows them.
- **MariaDB query logs carry values.** Only if the operator enables them on the server; no secret is
  among them.
- **A refused URL that worked before.** A MariaDB deployment whose URL sets `character_set_client`
  or the like stops at start after the upgrade. Intended (Decision 4); the upgrade note says what to
  remove.

## Migration Plan

None: no schema change. After the upgrade each replica opens at most 16 connections; on MariaDB,
statements arrive interpolated, and a URL with a character set or collation variable is refused. To return to the old MariaDB behaviour, add `interpolateParams=false`
to the URL.

## Open Questions

None. Decided by the owner on 2026-12-05: 16 connections, per process; MariaDB interpolation on by
default, the URL may switch it off.
