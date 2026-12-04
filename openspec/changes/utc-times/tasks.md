Paths are under `backend/` or `frontend/projects/admin/src/app/` unless written out. Store tests run on
SQLite, PostgreSQL and MariaDB (`internal/db/dbtest`, `development/dev test`).

## 1. Backend (design Decisions 1, 2, 3)

- [ ] 1.1 `cmd/idp/main.go`: `time.Local = time.UTC` as the first statement of `main()` (not `run()`), with a comment pointing at the platform requirement
- [ ] 1.2 `internal/db/db.go`: PostgreSQL opened through `postgres.New(postgres.Config{DSN, OptionOpenDB: stdlib.OptionAfterConnect(…)})` registering `pgtype.TimestamptzCodec{ScanLocation: time.UTC}`; a comment on the SQLite and MariaDB settings that already give UTC
- [ ] 1.3 `internal/web/admin.go`: `optional[T].UnmarshalJSON` turns an inner error into `*json.UnmarshalTypeError`; `internal/web/me.go` `decode`: an `UnmarshalTypeError` with a field answers `badParam(field)` (400 `bad_request` naming it)
- [ ] 1.4 `internal/web/admin_members.go`: the membership body's `expires_at` as `optional[time.Time]` (absent and `null`: no expiry)
- [ ] 1.5 Tests (`internal/directory`, all three databases): an expiry given at `+02:00` read back `Equal`, with `Location() == time.UTC`, marshalled with `Z`; the boundary: a membership expiring at T counts in `GroupsOf` at T−1µs and not at T, a user expiring at T is found by the active-user search at T−1µs and not at T, and `Active` agrees
- [ ] 1.6 Tests (`internal/web/admin_test.go`): `PATCH` with `+02:00` answers and reads back `…Z`; `{"expires_at": "2027-01-31"}` on a user and on a membership answers 400 naming `expires_at` and changes nothing; `{"enabled": "yes"}` names `enabled`

## 2. Admin app (Decision 4)

- [ ] 2.1 `rules.ts`: `fromDateInput` → 23:59:59 of that local day as an ISO instant; `day` → the local date of an instant
- [ ] 2.2 `fields.ts`: the expiry hint "At the end of that day, in this browser's time zone. Empty: never expires."
- [ ] 2.3 Tests: `rules.spec.ts` (`fromDateInput` equals `new Date(y, m, d, 23, 59, 59).toISOString()`, `day` of it gives the picked date back, empty stays null/empty); `chip.spec.ts` expiry instants at midday so the expected dates hold in any test zone

## 3. Deployment and docs (Decisions 1, 5, 6)

- [ ] 3.1 `deployment/docker-compose.example.yml`: `TZ` removed; `deployment/Dockerfile`: `tzdata` and its comment removed
- [ ] 3.2 `docs/users/caveats-and-faq.md`, `docs/users/example-setups.md`: the "23:59:59 UTC" statements replaced by the browser's-day rule; `docs/admin/configuration.md` Logging: timestamps are UTC
- [ ] 3.3 `backend/migrations/README.md` § Conventions: the read side per dialect (PostgreSQL scan location, MariaDB `loc=UTC`, SQLite parse in UTC)

## 4. Checks

- [ ] 4.1 `development/dev check` passes
- [ ] 4.2 `development/dev test` passes (store tests on all three databases)
- [ ] 4.3 `development/dev ui-check` passes
- [ ] 4.4 `npx openspec validate utc-times --strict` passes
- [ ] 4.5 Owner hand check in the browser (set an expiry, see the local date in the chip and the field) — deferred to the owner
