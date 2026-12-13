## 1. Rule and guard

- [x] 1.1 `oldSeries`: refuse a database below `baselineVersion` before goose runs; keep the 0.2.x check
- [x] 1.2 Tests: refused before the baseline, upgraded from it, fresh

## 2. Fold for 0.8

- [x] 2.1 `00015_baseline.sql` per dialect from 00001–00015; 00016 on top
- [x] 2.2 Verified with `TestBaselineFold` on SQLite, PostgreSQL and MariaDB
- [x] 2.3 Folded migration tests removed; schema checks kept in `schema_test.go`

## 3. Docs

- [x] 3.1 `backend/migrations/README.md` fold procedure, `docs/development.md` release section, CHANGELOG
- [x] 3.2 Suites (run at the end of the series)
