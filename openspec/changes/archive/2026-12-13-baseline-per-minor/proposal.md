## Why

Every release so far added migrations and never removed one: 0.8 would carry 16 files per database
(48 in all, 00001_baseline from 0.3.0 plus fourteen changes and 00016), each a piece of history that
every fresh install replays. The data moves among them (00003 filling the sign-in fields from
`second_factors`, 00005 assigning sessions to applications, 00008 making old clients implicit) only
matter to a database that has not run them yet, and their tests (seven `*_migration_test.go` files,
about 1,000 lines) keep that history alive. A database that is two minor releases behind is the only
one that needs them.

## What Changes

- **Rule**: each minor release N.M.0 starts from one baseline per database, the complete schema of the
  last (N.M-1).x, numbered with the version of the last migration it folds; the N.M series' migrations
  go on top. Upgrading to N.M requires (N.M-1).x.
- **Refusal before migrating**: a database with applied versions below the baseline's is refused at
  start, before goose runs, untouched, with "upgrade to the newest 0.7.x first". MariaDB commits each
  DDL statement on its own, so a half-run upgrade there cannot be rolled back: the check has to come
  first.
- **Applied now for 0.8**: `00001`–`00015` become `00015_baseline.sql` per dialect; `00016`
  (client-lifetimes) stays on top. **BREAKING**: upgrading to 0.8 requires 0.7.x.
- The fold procedure is written down in `backend/migrations/README.md` and pointed to from
  `docs/development.md` ("Releasing a minor version"), with an opt-in test (`TestBaselineFold`) that
  verifies a fold on all three databases.

## Capabilities

### Modified Capabilities

- `platform`: "Schema migrations".

## Impact

`backend/migrations/{sqlite,postgres,mysql}/` (fifteen files each become one), `backend/internal/db/
migrate.go` (`oldSeries`), its tests (`migrate_test.go`, new `schema_test.go` and `fold_test.go`; seven
migration tests deleted), `migrations/parity_test.go`, `backend/migrations/README.md`,
`docs/development.md`, `docs/architecture/index.html`, CHANGELOG.
