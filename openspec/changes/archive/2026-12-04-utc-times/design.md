## Context

Two words carry this whole change, so first what they mean here:

- An **instant** is a point on the global timeline, independent of where anyone is. Written as
  RFC 3339 (the `2006-01-02T15:04:05Z07:00` format of JSON APIs), `2027-01-31T22:59:59Z`,
  `2027-01-31T23:59:59+01:00` and `2027-01-31T17:59:59-05:00` are three spellings of **one** instant.
  `Z` is the offset `+00:00`, i.e. UTC.
- A **calendar date** (`2027-01-31`) or **local time** (`23:59:59`) is not an instant until a time
  zone is chosen: "the end of 2027-01-31" is `2027-01-31T22:59:59Z` in Berlin and
  `2027-02-01T04:59:59Z` in New York.

The owner's rule (2026-12-04): the backend deals only in instants, kept and shown as UTC; anything that
needs a calendar or a clock face happens in the browser.

### What the audit found

Every `time.Now()`, time parse, time format, JSON time field, timestamp column and driver setting in
`backend/` was read. Most of it already follows the rule:

| Place | What it does today | Verdict |
|---|---|---|
| Columns (`migrations/*/`) | `TIMESTAMPTZ` (PostgreSQL), `DATETIME(6)` (MariaDB), `DATETIME` (SQLite, text) | fine; `migrations/README.md` § Conventions |
| Writes and query parameters | `utc(now)` / `utcPtr` in `directory`, `auth`, `oidc`, `access` (`t.UTC().Truncate(µs)`); GORM `NowFunc` UTC | fine, by discipline |
| MariaDB driver | `parseTime=true`, `loc=UTC`, forced in `db.mysqlConfig` | fine: reads come back in UTC |
| SQLite driver (`glebarez/go-sqlite`) | writes `2006-01-02 15:04:05.999999999-07:00`; parses with `time.ParseInLocation(…, time.UTC)` | fine as long as every written and bound value is UTC (see below) |
| PostgreSQL driver (pgx v5) | scans `TIMESTAMPTZ` into `time.Local` | **leaks the host zone** into API answers |
| JWT `iat`/`exp`/`auth_time`, KEK envelopes, TOTP steps, signing-key windows | Unix seconds | fine: Unix time is UTC by definition |
| Audit filter `since`/`until` (`admin_objects.go`) | `time.Parse(time.RFC3339, …)`, bound as `.UTC()` | fine; malformed → 400 naming the parameter |
| Body times (`expires_at` on users and memberships) | `encoding/json` into `time.Time` | accepts any RFC 3339 offset (fine); refuses a date alone with **400 without a field name** |
| Mail templates (`internal/mail/templates/*.txt`) | durations only ("within 30 minutes", "24 hours") | fine |
| Mail `Date:` header | `time.Now().Format(time.RFC1123Z)` | host zone; harmless but not UTC |
| Server-rendered pages (`internal/web/templates/*.html`) | no dates or times; the sign-up notice says "it works for 24 hours" | fine |
| Logs (`slog` in `cmd/idp`) | timestamps in `time.Local`; the image ships `tzdata` and the compose example sets `TZ` for that | host zone |
| Seed (`scripts/seed/plan.go`) | `time.Parse(time.DateOnly, …)`: midnight UTC of the plan's date | an instant; dev data only, left alone |
| Admin app (`rules.ts`) | expiry picked as a date → `"<date>T23:59:59Z"`; shown as the UTC date (`iso.slice(0, 10)`) | **calendar decided in UTC**, against the rule |
| Admin app audit range (`audit-list.ts`) | local days → instants via `new Date(y, m, d)` | already the target behaviour |
| Profile app | `DatePipe` (local) | already the target behaviour |

So the real defects are the PostgreSQL scan location and the admin app's UTC calendar; the rest is
making the discipline structural, naming the field on a refused time, and writing the rule down.

### Why "by discipline" is not enough on SQLite

SQLite has no time type. The driver writes `2027-01-31 22:59:59+00:00` as text and `expires_at > ?`
compares text. Two UTC values compare correctly as text (same format, same offset). A Berlin-local value
does not: `2027-01-31 23:30:00+01:00` (= 22:30Z) sorts *after* `2027-01-31 22:59:59+00:00`, so a
membership that ended half an hour earlier would still count. Every store binds `utc(now)` today, but
`directory.Service.now`, `auth.Service.now` and friends are `time.Now`, and one forgotten `utc()` in a
future query would be wrong only on SQLite, only on a host with a non-UTC `TZ`, and only within the
offset's hours of an expiry. Pinning the process to UTC (Decision 1) removes that whole class.

## Goals / Non-Goals

**Goals**

- One normative rule for the backend, and the code made to hold it on every dialect and any host zone.
- The admin app decides expiry dates in the browser's zone, consistently with the audit range.
- The API names the field when it refuses a time, as its conventions demand.
- Tests: per-dialect round trip of a non-UTC instant, `Z` in API answers, the expiry boundary.

**Non-goals**

- A user-chosen time zone stored on the server (a profile setting). The browser's zone is the user's
  zone for this idp.
- Showing time of day for expiries in the admin app. Expiry stays a day picker.
- Rewriting stored data (Decision 5).

## Decisions

### 1. The process runs in UTC: `time.Local = time.UTC` in `main`

`backend/cmd/idp/main.go` sets `time.Local = time.UTC` as its first statement, before configuration
is read and before the logger exists. From then on `time.Now()` returns UTC everywhere, so:

- a value bound to a query is UTC even where a `utc()` call is forgotten (the SQLite text comparison
  above);
- log timestamps are UTC (`"time":"2026-12-04T10:15:00.123Z"`), whatever `TZ` says;
- the mail `Date:` header reads `+0000`.

`TZ` then has no effect. `deployment/docker-compose.example.yml` drops its `TZ: ${TZ:-UTC}` line and
`deployment/Dockerfile` drops `tzdata` (and the comment explaining it was there for log timestamps).
Two driver paths could still load a named zone, and both are closed in Decision 2: the PostgreSQL
driver for a `TimeZone=` URL parameter, and the MariaDB driver for `loc=`.

It lives in `main()`, not in `run()`, because `cmd/idp/main_test.go` calls `run()` and a test must not
mutate a process-wide variable other tests read concurrently under `-race`.

**Revisit if wrong:** log timestamps in UTC is an owner-level choice. Operators who read raw logs in
their local time lose that; log shippers (Loki, Elasticsearch) convert anyway. If the owner wants local
log timestamps back, the alternative is to leave `time.Local` alone and rely on Decisions 2–3 plus
discipline for binding.

Rejected:

- **A `utc()` call audit and nothing structural.** It is what we have, and it is correct today; the
  point of the owner's rule is that it should not depend on remembering.
- **Setting `time.Local` in an `init()` of `internal/db`.** A library package with a process-wide side
  effect at import is surprising, and every test binary importing `db` would run in UTC, hiding exactly
  the bugs Decision 2's test is there to catch.

### 2. Every dialect reads instants back in UTC

The store layer must hand back UTC regardless of the process zone, so that the guarantee does not
depend on Decision 1 alone (tests, `scripts/seed`, and any future binary use the stores without
`main`):

| Dialect | Setting | Where |
|---|---|---|
| PostgreSQL | pgx's `TimestamptzCodec{ScanLocation: time.UTC}` registered on every connection (`stdlib.OptionAfterConnect`, passed through `postgres.Config.OptionOpenDB`) | `internal/db/db.go`, **new** |
| MariaDB | `parseTime=true`, `loc=UTC` | `db.mysqlConfig`, unchanged |
| SQLite | the driver parses `DATETIME` text with `time.ParseInLocation(…, time.UTC)`; writes carry the offset, always `+00:00` because every written value is UTC | driver default, unchanged; `_time_format` not set (its only value, `sqlite`, is the default format) |

**A time zone in the database URL is refused.** Found by the review: `gorm.io/driver/postgres`
v1.6.3 looks for `TimeZone=`/`timezone=`/`time_zone=` in the DSN and, when present, appends its own
`stdlib.OptionAfterConnect` callback, which calls `time.LoadLocation` on the zone. pgx keeps only the
*last* `AfterConnect` (`stdlib.OptionAfterConnect` assigns, it does not chain), so ours would be
silently dropped; and without `tzdata` in the image `LoadLocation("Europe/Berlin")` fails and every
connection with it. A session zone has no use in idp anyway (it affects only `TIMESTAMP` without zone,
which idp does not use). So `db.Parse` refuses those three parameters on a `postgres://` URL at start,
naming `IDP_DATABASE_URL` ("postgres: the time zone is not configurable; idp works in UTC"), exactly as
it refuses query parameters on a `sqlite:` URL. On MariaDB `db.mysqlConfig` already forces `loc=UTC`
after parsing; a `loc=Europe/Berlin` in the URL makes the driver's own `ParseDSN` load the zone first
and fail, which idp already reports as "mysql: invalid query parameters" at start. That is refused
too, if less specifically; it is left as is.

Worked example, the new store test (all three dialects, `internal/directory`): alice's expiry is set
to `time.Date(2027, 1, 31, 23, 59, 59, 0, time.FixedZone("", 2*3600))` (23:59:59 at `+02:00`, i.e.
`21:59:59Z`). Read back through `UserByID`, it is `Equal` to the input, its `Location()` is
`time.UTC`, and `json.Marshal` gives `"2027-01-31T21:59:59Z"`. Without the pgx codec the PostgreSQL run
fails the `Location()` check even in a UTC container, because pgx returns `time.Local`, a different
`*Location` from `time.UTC` (Go keeps them distinct even when `Local` is UTC), so the test is a real
guard and not one that passes by the container's luck.

### 3. The API: instants out with `Z`, instants in with an explicit offset, else 400 naming the field

**Out.** Every time in a JSON answer is a `time.Time` read from the stores (Decision 2) or computed
from `time.Now()` (Decision 1), so `encoding/json` writes RFC 3339 with `Z`, with as many fractional
digits as are non-zero (stored precision is microseconds): `"2027-01-31T21:59:59Z"`,
`"2026-12-04T10:15:00.123456Z"`.

**In.** A body time is accepted only as RFC 3339 with an offset; any offset is fine and means the
instant it spells (`2027-01-31T23:59:59+02:00` is stored and answered as `2027-01-31T21:59:59Z`).
`encoding/json` already parses exactly that. What changes is the refusal: today `{"expires_at":
"2027-01-31"}` answers

```json
{"error": "bad_request", "message": "malformed JSON body"}
```

and after the change

```json
{"error": "bad_request", "message": "malformed or out of range", "field": "expires_at"}
```

with status 400, the same answer as a malformed audit `since`. Mechanism: the shared `decode`
(`internal/web/me.go`) recognises `*json.UnmarshalTypeError` with a field path and answers
`badParam(field)`; `optional[T].UnmarshalJSON` (`admin.go`) turns any error of its inner value into
such an `UnmarshalTypeError`, and `encoding/json` fills in the field path. The membership body's
`expires_at`, today a plain `*time.Time`, becomes an `optional[time.Time]` (its absence and `null`
both still mean "no expiry"), so both expiry fields refuse the same way. `encoding/json` fills in
the field path only for a `*json.UnmarshalTypeError`, which is why `optional` converts. Fields already
decoded into plain Go types that report an `UnmarshalTypeError` (`{"enabled": "yes"}` on a plain
`bool`) are named through the same `decode` change; a field whose type parses through
`UnmarshalText` without `optional` (a plain `uuid.UUID` such as the membership body's `member_id`) is
still refused without a name, because `encoding/json` reports that error without context. Fixing that
would need a wrapper per such field; it is out of scope here and recorded as a known gap.

Date-only input refused rather than interpreted: a date has no instant until a zone is chosen, and the
server has no zone to choose (that is the rule). Guessing UTC end of day is exactly the behaviour this
change removes from the admin app; accepting it in the API would keep two meanings of "2027-01-31"
alive.

**400, not 422 — revisit if wrong.** The owner's brief preferred "422 naming the field" for date-only
input. This change answers 400 naming the field instead, because the admin API conventions already
settle it: "A query parameter or body field whose value is malformed or out of range SHALL be refused
with 400", and 422 is used in this API for values that are well-formed but refused by a rule
(`invalid` from `directory.InvalidError`: a member that is not a user, a password the policy refuses,
a folder too deep). A date where an instant is expected is malformed, exactly like a malformed `since`
on the audit listing, which answers 400 naming `since` today. Answering 422 here would need a carve-out
in the conventions for one type of malformed value. Either way the client sees the field.

Rejected:

- **Accept only `Z`, refuse other offsets.** An offset spells an instant unambiguously; refusing it
  helps no one and breaks callers whose libraries write the local offset (`…+01:00`). Normalising on
  the way in is enough.
- **A dedicated `instant` type for request bodies.** `optional[time.Time]` already exists, already
  parses RFC 3339, and the field naming belongs in `decode` for every field anyway.

### 4. The admin app: a picked date is the end of that local day; an expiry shows as its local date

`rules.ts`:

```ts
// before
fromDateInput('2027-01-31') === '2027-01-31T23:59:59Z'
day('2027-01-31T23:59:59Z') === '2027-01-31'           // the UTC date: iso.slice(0, 10)

// after (browser in Europe/Berlin, UTC+1 in winter)
fromDateInput('2027-01-31') === '2027-01-31T22:59:59.000Z' // new Date(2027, 0, 31, 23, 59, 59).toISOString()
day('2027-01-31T22:59:59Z') === '2027-01-31'              // the local date of the instant
```

`day` is used for the user expiry field, the "Expired …"/"Expires …" chip marks, the user state line and
the membership "until …" pill, so all of them show local dates. The field hint becomes "At the end of
that day, in this browser's time zone. Empty: never expires." The membership row's "Expires (optional)"
date and its renew form (`relations.ts`) use the same two functions.

Why 23:59:59 and not the next local midnight: an expiry at `X` means "active while now < X"
(`User.Active`: `ExpiresAt.After(now)`; SQL `expires_at > ?`). The next midnight would give one more
second, but its local date is the *next* day, so showing it would need `day(x - 1s)` special-casing
everywhere. 23:59:59 keeps "the instant's local date is the picked date" true, at the cost of the last
second of the day, as today.

**Tests run in Europe/Berlin.** A test asserting `fromDateInput('2027-01-31') ===
new Date(2027, 0, 31, 23, 59, 59).toISOString()` proves nothing on a UTC test runner, where local and
UTC coincide. The frontend unit tests therefore run with `TZ=Europe/Berlin` (set for the test run in
`frontend/vitest-base.config.mts`), and assert literals: `'2027-01-31T22:59:59.000Z'`, and
`day('2027-01-31T23:30:00Z') === '2027-02-01'`.

A daylight-saving day is handled by the browser: `new Date(2027, 2, 28, 23, 59, 59)` is 23:59:59 local
on the day Europe moves to summer time, whatever the day's length.

The audit range (`audit-list.ts`) already turns local days into instants (the start of From, the start
of the day after To) and is unchanged; its requirement ("Audit log in the app": "whole local days")
stays the one place that says so.

**The audit detail.** An event's detail is JSON the backend wrote at the time, e.g. a `user.update`
detail `{"changes": {"expires_at": ["2027-01-31T23:59:59Z", null]}}` or a membership detail with
`expires_at`. The detail view printed such strings raw (`2027-01-31T23:59:59Z → none`). It now
recognises a string value that is an RFC 3339 instant and shows it as a local date-time
(`2027-02-01 00:59:59` in Berlin), like the Time column. Stored details are never rewritten: an event
recorded on PostgreSQL under a non-UTC `TZ` before this change may hold `…+01:00`; it denotes the same
instant and is shown the same way.

Rejected:

- **A date-time picker for expiry.** Expiry is a day-granular business fact ("contract ends on the
  31st"); a clock face invites errors and is more UI.
- **Send the date plus the browser's zone name, let the server compute.** The server would then do
  calendar arithmetic with a zone database, the opposite of the rule.

### 5. Existing stored expiries: no migration — revisit if wrong

Stored expiries are instants already: `2027-01-31T23:59:59Z` from the old admin app, midnight UTC from
the seed, whatever an API caller sent. Nothing about the instant they end at changes, so there is
nothing to migrate, and a migration could not know which zone an old expiry was meant in.

What changes is only the date the admin app *shows* for an old value, and only for an administrator
east of UTC: alice's old `2027-01-31T23:59:59Z` shows as 2027-02-01 in Berlin, which is, in fact, the
local day on which her account stops working (at 00:59:59). West of UTC it still shows 2027-01-31.
Re-saving the date (pick 2027-01-31 again) makes it end at Berlin's 23:59:59. The dev seed
(`scripts/seed/plan.go`) writes midnight UTC of its dates; those show the intended date in any zone
from UTC eastwards (the owner's), and the previous day west of UTC. The seed is left alone. For a personal project
without production data this was judged acceptable; the alternative (an SQL migration in three dialects
subtracting a guessed offset) would move real deadlines by a guess.

### 6. Server-rendered pages and emails show no dates or times

The sign-in pages and the five mail templates state validity as durations ("open this link within
30 minutes", "it works for 24 hours") and never a date or time. That becomes the rule: a duration needs
no time zone and reads the same for everyone, while the server does not know the reader's zone. A
future text that seems to need a time should say it as a duration, or the rule is revisited in its own
change.

Rejected:

- **A time written in UTC and labelled "UTC"** where one is needed. Considered first; dropped because
  no text needs one today, and a rule permitting what nothing uses is a rule nobody tests.
- **Formatting server-rendered times in a configured zone** (an `IDP_TIME_ZONE` setting): a new setting
  for text that does not exist.

### 7. Where the rule lives in the specs

- `platform` gains **Times in UTC**: storage, comparison, serialisation and input in the admin and
  profile APIs, logs and server-rendered text. It is cross-cutting, so it sits with the other
  cross-cutting runtime rules (logging, no secrets in logs) rather than in `admin-api`. The OIDC
  endpoints keep Unix seconds (`exp`, `iat`, `auth_time` in tokens and introspection), which the
  protocols fix and which are UTC by definition; the requirement names only the two JSON APIs idp
  defines itself, and only their time fields (not the free-form audit `detail`, whose old entries keep
  what was written).
- `platform` **Database selection** (MODIFIED) refuses a time zone in a PostgreSQL URL.
- `admin-ui` gains **Dates in the browser's time zone**: times shown in the browser's zone, and how a
  picked expiry date becomes an instant. The audit range stays in "Audit log in the app" only.
- The admin API conventions' "malformed → 400 naming the field" already covers Decision 3 and is
  unchanged; the scenarios naming expiry dates (`yusuf` expired on 2027-03-31) read correctly with
  local dates.

## Risks / Trade-offs

- **Old expiries read one day later east of UTC** (Decision 5). Visible, harmless, fixed by re-saving.
- **Two administrators in different zones** see the same expiry as different dates near midnight. That
  is the honest consequence of "the browser formats"; the instant is the same for both.
- **`time.Local = time.UTC` is global**. Nothing in idp wants local time, so nothing loses; the
  development relying party (`cmd/rp`) and the seed are separate binaries and unaffected.

## Migration Plan

None for data. Deployments that set `TZ` keep working; the variable is simply ignored. Log timestamps
switch to UTC on upgrade.

## Open Questions

None.
