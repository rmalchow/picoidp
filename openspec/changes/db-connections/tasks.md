Paths are under `backend/` unless written out. Store tests run on SQLite, PostgreSQL and MariaDB
(`internal/db/dbtest`, `development/dev test`).

## 1. Pool and transactions (design Decisions 1, 2)

- [ ] 1.1 `internal/db/db.go`: `const poolSize = 16` with a comment that it is per process and that open equals idle
- [ ] 1.2 `Open`: `SkipDefaultTransaction: true` in the `gorm.Config`, with the comment that a single statement is atomic by itself and a write of more than one statement must open an explicit `Transaction`
- [ ] 1.3 `Open`: keep the `gorm.Open` result, return the error of `gdb.DB()`, then `SetMaxOpenConns(poolSize)`, `SetMaxIdleConns(poolSize)`, `SetConnMaxLifetime(30 * time.Minute)`; `cmd/idp/main.go`, `cmd/rp/main.go`, `scripts/seed/main.go` and `internal/db/dbtest/dbtest.go` (cap 4) unchanged
- [ ] 1.4 Confirm no multi-statement GORM call relies on the implicit transaction: no `Save`, `FirstOrCreate`, `CreateInBatches`, `Association(` or GORM hook method outside tests (grep; fix none expected)

## 2. MariaDB interpolation (Decision 3)

- [ ] 2.1 `mysqlConfig`: `if !u.Query().Has("interpolateParams") { cfg.InterpolateParams = true }` next to the forced settings, with the comment that it is a default the URL may override

## 3. Tests (Decision 5)

- [ ] 3.1 `internal/db/db_test.go` `TestParse`: the three `mysql://` cases expect `interpolateParams=true` in the formatted DSN; the third case's URL adds `interpolateParams=false` and its expected DSN keeps it off
- [ ] 3.2 `internal/db/db_test.go`: `Open` on a SQLite file in `t.TempDir()` reports `MaxOpenConnections` 16

## 4. Docs (Decision 6)

- [ ] 4.1 `docs/admin/operations.md`: a "Database connections" section after "Health": at most 16 connections per process (two replicas up to 32), connections renewed every 30 minutes; on MariaDB statements are sent with their values inlined, `interpolateParams=false` in the URL switches that off; one sentence that the driver refuses interpolation with its unsafe multibyte collations (`gbk_chinese_ci` and the like), none of which fits the `utf8mb4` the idp forces, so such a URL fails at start either way

## 5. Checks

- [ ] 5.1 `development/dev check` passes
- [ ] 5.2 `development/dev test` passes (store tests on all three databases)
- [ ] 5.3 `npx openspec validate db-connections --strict` passes
