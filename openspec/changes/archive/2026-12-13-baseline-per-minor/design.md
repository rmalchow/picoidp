## Decision 1: the baseline carries the version of the last migration it folds

The folded file is `00015_baseline.sql`, not a new `00001_baseline.sql`. goose records applied
versions in `goose_db_version`, and on start applies every embedded file whose version is not
recorded. Two databases meet the new binary:

| Database | Applied versions | Embedded files | goose applies |
|---|---|---|---|
| upgraded from 0.7.1 | 1, 2, …, 15 | 15 (baseline), 16 | 16 only: 15 is recorded |
| empty | none | 15 (baseline), 16 | 15, then 16 |

Both end at version 16 with the same schema. Had the baseline been numbered 1, the 0.7.1 database
would skip it too (1 is recorded), but an empty database would record `1, 16`, and the guard below
could not tell it from a 0.3.0 database that stopped at 1.

Rejected: **a new numbering per minor** (resetting to 00001 with a marker table, as 0.3.0 did with
`directory_objects`). That needs a marker per release; the version number already is one.

## Decision 2: refuse before goose runs

`oldSeries` in `internal/db/migrate.go` reads `MAX(version_id)` of the applied rows before goose
starts. Below `baselineVersion` (15) it refuses:

```
database schema is at version 14, older than the last 0.7.x (version 15): upgrade to the newest
0.7.x first, start it once, then start this version
```

Without the check, goose would find the baseline's 15 unrecorded on a 0.6 database (versions 1–12)
and run it over the old tables: `CREATE TABLE IF NOT EXISTS` on MariaDB leaves the old
tables as they are, the rest of the file adds what is missing, and the result is a schema that matches
neither release. On MariaDB each DDL statement commits on its own, so there is no rollback either. The
check runs first and changes nothing. The 0.2.x check (applied versions but no `directory_objects`)
stays, with its own message ("recreate the database").

## Decision 3: verified by comparing schemas, kept as an opt-in test

`TestBaselineFold` (in `internal/db/fold_test.go`) migrates one empty database with the old files up to
the baseline's version and one with the baseline, on SQLite, PostgreSQL and MariaDB, and compares:
columns with type, nullability and default; indexes with their columns and uniqueness; foreign keys
with their delete rule; check constraints; MariaDB's engine and collation; the seeded rows (root
folder, admin client with `implicit_consent` true, as 00008 left it). It then upgrades the old
database with the new binary. For this fold all three compared equal. It runs only with
`IDP_FOLD_OLD` set to a copy of the old directories, so it costs nothing in the normal suite and is
there at the next minor release.

The tests of the folded migrations go: each tested a data move that no database will run again.
The checks of the schema itself in them (remembered sign-ins and their challenges cascade, empty
factors are refused, consents go with user and client) move to `schema_test.go`.
