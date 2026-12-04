Paths are under `backend/` or `frontend/projects/admin/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Backend (design Decisions 1, 2, 3)

- [x] 1.1 `cmd/idp/main.go`: `time.Local = time.UTC` as the first statement of `main()` (not `run()`), with a comment pointing at the platform requirement
- [x] 1.2 `internal/db/db.go`: PostgreSQL opened through `postgres.New(postgres.Config{DSN, OptionOpenDB: stdlib.OptionAfterConnect(…)})` registering `&pgtype.Type{Name: "timestamptz", OID: pgtype.TimestamptzOID, Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC}}`; a comment on the SQLite and MariaDB settings that already give UTC; `go mod tidy` (pgx direct)
- [x] 1.2a `db.Parse`: a `postgres://` URL with a `TimeZone`, `timezone` or `time_zone` query parameter refused (any case of the key); `db_test.go` cases
- [x] 1.3 `internal/web/admin.go`: `optional[T].UnmarshalJSON` turns an inner error into `*json.UnmarshalTypeError`; `internal/web/me.go` `decode`: an `UnmarshalTypeError` with a field answers `badParam(field)` (400 `bad_request` naming it)
- [x] 1.4 `internal/web/admin_members.go`: the membership body's `expires_at` as `optional[time.Time]` (absent and `null`: no expiry)
- [x] 1.5 Tests (`internal/directory`, all three databases; the guard for the platform scenario "Host time zone ignored", since `Location() == time.UTC` fails on PostgreSQL without 1.2 even in a UTC container): an expiry given at `+02:00` read back `Equal`, with `Location() == time.UTC`, marshalled with `Z`; the boundary: a membership expiring at T counts in `GroupsOf` at T−1µs and not at T, a user expiring at T is found by the active-user search at T−1µs and not at T, and `Active` agrees; a boundary T with a fractional second (SQLite's text comparison)
- [x] 1.6 Tests (`internal/web/admin_test.go`): `PATCH` with `+02:00` answers and reads back `…Z`; `{"expires_at": "2027-01-31"}` on a user and on a membership answers 400 naming `expires_at` and changes nothing; `{"enabled": "yes"}` names `enabled`

## 2. Admin app (Decision 4)

- [x] 2.1 `rules.ts`: `fromDateInput` → 23:59:59 of that local day as an ISO instant; `day` → the local date of an instant
- [x] 2.2 `fields.ts`: the expiry hint "At the end of that day, in this browser's time zone. Empty: never expires."; the "(UTC)" comments in `rules.ts` and `relations.ts` updated
- [x] 2.3 `audit-list.ts`: a detail string value that is an RFC 3339 instant shown as a local `yyyy-MM-dd HH:mm:ss`
- [x] 2.4 `frontend/vitest-base.config.mts`: the unit tests run with `TZ=Europe/Berlin`
- [x] 2.5 Tests: `rules.spec.ts` (`fromDateInput('2027-01-31') === '2027-01-31T22:59:59.000Z'`, `day('2027-01-31T23:30:00Z') === '2027-02-01'`, empty stays null/empty); `audit-list.spec.ts` (the detail's instant shown as `2027-02-01 00:30:00`); `chip.spec.ts` expectations hold under Europe/Berlin

## 3. Deployment and docs (Decisions 1, 5, 6)

- [x] 3.1 `deployment/docker-compose.example.yml`: `TZ` removed; `deployment/Dockerfile`: `tzdata` and its comment removed
- [x] 3.2 `docs/users/caveats-and-faq.md`, `docs/users/example-setups.md` (table header and downside), `docs/users/concepts.md` (Expires row, membership expiry), `docs/users/admin-app.md` (expiry date): the "(UTC)" statements replaced by the browser's-day rule; `docs/admin/configuration.md` Logging: timestamps are UTC, and the refused PostgreSQL time zone parameter where the database URL is described; `docs/admin/installation.md`: `tzdata` and the `TZ:` line removed
- [x] 3.3 `backend/migrations/README.md` § Conventions: the read side per dialect (PostgreSQL scan location, MariaDB `loc=UTC`, SQLite parse in UTC)

## 4. Checks

- [x] 4.1 `development/dev check` passes
- [x] 4.2 `development/dev test` passes (store tests on all three databases)
- [x] 4.3 `development/dev ui-check` passes
- [x] 4.4 `npx openspec validate utc-times --strict` passes
- [ ] 4.5 Owner hand check in the browser (set an expiry, see the local date in the chip and the field; open an audit detail with an expiry change) — deferred to the owner
