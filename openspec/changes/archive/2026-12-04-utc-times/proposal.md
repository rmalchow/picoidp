## Why

The owner asked on 2026-12-04: "all dates in the backend should use UTC, only formatted to other things
in the browser". In other words: the Go binary deals only in **instants** — a point on the global
timeline, such as `2027-01-31T22:59:59Z`, which is the same moment in Berlin (23:59:59 local) and in New
York (17:59:59 local) — and never in **calendar dates** or **local times**, which only mean something
once a time zone is chosen. Choosing the time zone is the browser's job, because only the browser knows
whose screen it is.

Most of the backend already works this way (`backend/migrations/README.md` § Conventions: every
timestamp is written and bound as `t.UTC().Truncate(time.Microsecond)`), but an audit found four places
where the rule is either broken or holds only by accident:

1. **Expiry is a UTC calendar date, decided in the browser.** The admin app turns the date an
   administrator picks for a user's or a membership's expiry into `"<date>T23:59:59Z"`
   (`frontend/projects/admin/src/app/rules.ts`, `fromDateInput`) and shows any expiry as the first ten
   characters of the API string (`day`), i.e. its UTC date. The field's hint says "At the end of that
   day (UTC)." An administrator in Berlin who sets alice's expiry to 2027-01-31 therefore gives alice
   until 2027-02-01 00:59:59 Berlin time, and one in New York until 2027-01-31 18:59:59 New York time.
   Meanwhile the audit log's custom range in the same app uses *local* days
   (`audit-list.ts`, `range`). `docs/users/caveats-and-faq.md` lists that mismatch as a caveat.
2. **PostgreSQL hands back times in the process's local zone.** The pgx driver scans a `TIMESTAMPTZ`
   column into a `time.Time` in `time.Local`. The image ships `tzdata` and the compose example passes
   `TZ` through (`deployment/docker-compose.example.yml`), "so that TZ works for the log timestamps".
   With `TZ=Europe/Berlin` on PostgreSQL, `GET /api/objects/{alice}` answers
   `"expires_at": "2027-02-01T00:59:59+01:00"` instead of `"2027-01-31T23:59:59Z"`: the same instant,
   but not the UTC the rest of the API speaks, and different from what the same idp answers on SQLite or
   MariaDB.
3. **SQLite compares times as text.** The SQLite driver stores a time as text such as
   `2027-01-31 23:59:59+00:00` and every `expires_at > ?` comparison is a string comparison. It is
   correct only because every bound value is UTC; a single `time.Now()` bound without `.UTC()` under
   `TZ=Europe/Berlin` would compare `…+01:00` against `…+00:00` text and get expiry wrong by an hour.
   Today that holds by discipline, not by construction.
4. **A malformed time is refused without naming the field.** `PATCH /api/objects/{id}` with
   `{"expires_at": "2027-01-31"}` (a date without a time) answers 400 "malformed JSON body" with no
   field, while the admin API conventions require a refused value to carry its field name.

## What Changes

- **One rule, written down.** A new platform requirement: the backend stores, compares, computes and
  serialises times only as UTC instants, whatever the host's time zone; dates and local times exist
  only in the browser apps.
- **The process runs in UTC.** `main` sets `time.Local = time.UTC` before anything else, so every
  `time.Now()` is UTC, log timestamps included, and `TZ` no longer has any effect. The compose example
  drops `TZ`, and the image no longer needs `tzdata`.
- **Every dialect reads UTC back.** PostgreSQL's `TIMESTAMPTZ` is scanned in UTC (pgx's
  `ScanLocation`), as MariaDB already is (`loc=UTC`) and SQLite already is (the driver parses in UTC).
  A store test per dialect writes an instant given at `+02:00` and reads it back as the same instant,
  in UTC.
- **The API speaks RFC 3339 instants.** Times are answered in UTC with `Z`
  (`"expires_at": "2027-01-31T22:59:59Z"`). Times are accepted only as RFC 3339 with an explicit
  offset (`Z` or `±hh:mm`); a date alone, or a time without offset, is refused with **400 naming the
  field** (`{"error": "bad_request", "field": "expires_at"}`).
- **The admin app picks and shows local days.** A picked expiry date becomes the end of that day in
  the browser's time zone (23:59:59 local, sent as its UTC instant); an expiry is shown as its local
  date. The hint reads "At the end of that day, in this browser's time zone." The audit log already
  works this way and is unchanged.
- **Server-rendered pages and emails show no dates or times**, only durations ("open this link within
  30 minutes"), as today, and the spec now says so.
- **No data migration.** Stored expiries are already instants and keep ending at the same moment; only
  the date the admin app shows for an old expiry can read one day later for an administrator east of
  UTC (design Decision 5).
- **A PostgreSQL URL may no longer set the session time zone** (`TimeZone=`, `timezone=`,
  `time_zone=`): it is refused at start, as SQLite URL parameters already are (design Decision 2).
- **The audit log's detail shows times as local date-times**, not as the raw stored strings.
- Docs: every "(UTC)" expiry statement in `docs/users/` and the `tzdata`/`TZ` lines in
  `docs/admin/installation.md` are replaced.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform`: a new requirement "Times in UTC" (storage, comparison, API serialisation and input, logs,
  server-rendered text); "Database selection" also refuses a time zone in a PostgreSQL URL.
- `admin-ui`: a new requirement "Dates in the browser's time zone" (times shown, and an expiry picked
  and shown, as local days and times).

## Impact

- `backend/cmd/idp/main.go` (process zone), `backend/internal/db/db.go` (PostgreSQL scan location),
  `backend/internal/web/admin.go` and `me.go` (time input refused naming the field),
  `backend/internal/web/admin_members.go` (membership expiry through the same input type).
- Tests: `backend/internal/db` or `internal/directory` (per-dialect round trip, expiry boundary),
  `backend/internal/web/admin_test.go` (serialisation with `Z`, offset input, date-only refused).
- `frontend/projects/admin/src/app/rules.ts`, `fields.ts` and their specs; `chip.spec.ts` made
  independent of the test machine's zone.
- `deployment/docker-compose.example.yml` (`TZ` removed), `deployment/Dockerfile` (`tzdata` removed).
- `docs/users/caveats-and-faq.md`, `docs/users/example-setups.md`.
- No migration, no new dependency (pgx is already in the module graph through the PostgreSQL driver;
  it becomes a direct import, `go mod tidy` moves it to the direct `require` block), no new setting, no
  new endpoint.
