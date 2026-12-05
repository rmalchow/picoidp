Paths are under `backend/` unless written out. Store tests run on SQLite, PostgreSQL and MariaDB
(`internal/db/dbtest`, `development/dev test`).

## 1. Pool and transactions (design Decisions 1, 2)

- [x] 1.1 `internal/db/db.go`: `const poolSize = 16` with a comment that it is per process and that open equals idle
- [x] 1.2 `Open`: `SkipDefaultTransaction: true` in the `gorm.Config`, with the comment that a single statement is atomic by itself and a write of more than one statement must open an explicit `Transaction`
- [x] 1.3 `Open`: keep the `gorm.Open` result, return the error of `gdb.DB()`, then `SetMaxOpenConns(poolSize)`, `SetMaxIdleConns(poolSize)`, `SetConnMaxLifetime(30 * time.Minute)`; `cmd/idp/main.go`, `cmd/rp/main.go`, `scripts/seed/main.go` and `internal/db/dbtest/dbtest.go` (cap 4) unchanged
- [x] 1.4 Confirm no multi-statement GORM call relies on the implicit transaction: no `Save`, `FirstOrCreate`, `CreateInBatches`, `Association(`, association fields on a model or GORM hook method outside tests (grep; fix none expected)

## 2. MariaDB (Decisions 3, 4)

- [x] 2.1 `mysqlConfig`: `if !u.Query().Has("interpolateParams") { cfg.InterpolateParams = true }` next to the forced settings, with the comment that it is a default the URL may override
- [x] 2.2 `mysqlConfig`, after `ParseDSN`: refuse any entry of `cfg.Params` whose key or value, letters only and lower-cased, contains `characterset`, `charset`, `collation` or `names`, with an error that quotes neither key nor value; comment why (the `SET` bypasses the forced `utf8mb4` and, with interpolation, the driver's escaping)

## 3. Tests (Decision 6)

- [x] 3.1 `internal/db/db_test.go` `TestParse`: the three `mysql://` cases expect `interpolateParams=true` in the formatted DSN; the third case's URL adds `interpolateParams=false`, its expected DSN keeps it off, and its comment says that the forced settings win while `interpolateParams` is the URL's to switch off
- [x] 3.2 `internal/db/db_test.go`: `Open` on a SQLite file in `t.TempDir()` reports `MaxOpenConnections` 16
- [x] 3.3 `internal/db/db_test.go` `TestParseRefuses`: add `mysql://idp:s3cret@db/idp?character_set_client=gbk`, and the value-borne `?autocommit=1,character_set_client=gbk` and `?autocommit=1,NAMES%20gbk`

## 4. Docs (Decision 7)

- [x] 4.1 `docs/admin/operations.md`: a "Database connections" section after "Health": at most 16 connections per process (two replicas up to 32), connections renewed every 30 minutes; on MariaDB statements are sent with their values inlined, `interpolateParams=false` in the URL switches that off; one sentence that the driver refuses interpolation with its unsafe multibyte collations (`gbk_chinese_ci` and the like), none of which fits the `utf8mb4` the idp forces, so such a URL fails at start either way
- [x] 4.2 `docs/admin/operations.md` "Upgrade notes": one row "Database connections", migration none: at most 16 connections per replica (check `max_connections`), a MariaDB URL with a character set or collation variable is refused at start (remove it)
- [x] 4.3 `docs/admin/configuration.md`: "Not configurable" gains `Database connections | at most 16 per process`; the `IDP_DATABASE_URL` row adds that a `mysql://` URL sets no character set or collation variable
- [x] 4.4 `docs/admin/installation.md`, MariaDB paragraph: name the exceptions to "other driver parameters can be given in the query string" (no character set or collation variable) and that `interpolateParams` is on unless the URL says otherwise

## 5. Checks

- [x] 5.1 `development/dev check` passes
- [x] 5.2 `development/dev test` passes (store tests on all three databases)
- [x] 5.3 `development/dev ui-check` passes (it builds the embedded documentation site from `docs/admin/`, checking links and frontmatter; no `frontend/` code changes)
- [x] 5.4 `npx openspec validate db-connections --strict` passes
