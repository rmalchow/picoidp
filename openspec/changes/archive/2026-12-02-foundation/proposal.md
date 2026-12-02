## Why

Every later change of the idp-core proposal (`docs/proposals/idp-core/`) needs the same ground to stand
on: a Go binary that starts, reads its configuration, talks to a database in each of the three supported
dialects, and a local stack plus CI that build and test it the same way. None of that exists yet: the
repository holds only `AGENTS.md`, the proposal and an empty `openspec/`. Building this first, with no
features in it, means the directory, login and OIDC changes each start from a working loop instead of
inventing their own plumbing.

The decisive constraint is the promise of **three databases** (SQLite, PostgreSQL, MariaDB). It is cheap
to keep only if it is enforced from the first line of persistence code: every migration exists in all
three dialects, and every store test runs against all three. Retrofitting that later, after the first
Postgres-only query has slipped in, is how "supports MySQL too" quietly becomes untrue.

## What Changes

- New Go module `backend/` (`gitlab.rand0m.me/share/idp/backend`) with the one binary `cmd/idp`:
  - configuration from `IDP_*` environment variables only, validated at start (invalid → exit non-zero
    with a message naming the variable);
  - structured logging (`log/slog`, text or JSON), graceful shutdown on SIGINT/SIGTERM;
  - an HTTP server on `net/http`'s pattern mux with request logging, and the health endpoints
    `/livez` (process up) and `/readyz` (database reachable; migrations always ran before the listener
    opened).
- Database layer `internal/db`:
  - `IDP_DATABASE_URL` selects the dialect by URL scheme: `sqlite:`, `postgres://` / `postgresql://`,
    `mysql://` (MariaDB); query parameters on `sqlite:` URLs are refused;
  - GORM on all three; SQLite through a pure-Go driver, so the binary builds with `CGO_ENABLED=0`;
  - goose migrations embedded from `migrations/{sqlite,postgres,mysql}/`, applied at start under a
    migration lock, refusing a database whose schema is newer than the binary;
  - conventions every later migration and store follows: UTC microsecond timestamps, a shared `db.Key`
    normalisation for case-insensitive uniqueness, single-statement "consume once" updates, no identifiers
    reserved in any dialect;
  - a test harness `internal/db/dbtest` that runs a test once per dialect on a fresh database, and a
    parity test that fails when the three migration directories differ in their file names.
- Local stack `development/`: the `dev` script (`up`, `down`, `reset`, `status`, `logs`, `db`, `test`,
  `check`), compose with air hot reload, `DEV_DB=sqlite|postgres|mariadb` selecting the development
  database, throwaway test databases for both servers, Traefik with the wildcard certificate for
  `*.idp.acmealias.org`. `docs/development.md` describes it.
- Production: `deployment/Dockerfile` (one static image), `deployment/build.sh`, and `.gitlab-ci.yml`
  running the same `backend/scripts/check.sh` and `test.sh` with PostgreSQL and MariaDB services, then
  building and pushing `harbor.rand0m.me/public/idp`.
- No tables yet. This change ships a no-op `00001_init.sql` per dialect (so the whole migration path runs
  from the first start), the runner and the conventions; the first table arrives with `directory`.

## Capabilities

### New Capabilities

- `platform`: how the binary is configured, which databases it accepts and how its schema is migrated,
  how it reports health, and how it shuts down.

### Modified Capabilities

None (no specs exist yet).

## Impact

- New code: `backend/` (cmd/idp, internal/config, internal/db, internal/db/dbtest, internal/server,
  migrations/, scripts/), `development/`, `deployment/`, `.gitlab-ci.yml`, `docs/development.md`.
- New dependencies: `gorm.io/gorm`, `gorm.io/driver/postgres`, `gorm.io/driver/mysql`,
  `github.com/glebarez/sqlite` (pure-Go SQLite for GORM, on `modernc.org/sqlite`),
  `github.com/pressly/goose/v3`, `github.com/google/uuid`, `golang.org/x/text` (NFC and case folding
  for `db.Key`).
- External: DNS for `*.idp.acmealias.org` and `_acme-challenge` delegation (checked 2026-12-02, in
  place); Harbor project `public` for the image; a GitLab project with the `shared` runner tag and the
  `CONFIG_JSON` push credential, as for katalog.
- Ports on 127.0.0.1 chosen clear of katalog's: idp 8380, postgres 5462 / 5463 (test), mariadb 3316 /
  3317 (test), traefik dashboard 8395. Traefik's :443 is shared with the owner's other stacks, which never
  run at the same time.
