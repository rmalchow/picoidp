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
`deployment/Dockerfile` drops `tzdata` (and the comment explaining it was there for log timestamps):
nothing in the binary loads a named zone.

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

A PostgreSQL URL carrying `TimeZone=…` (allowed: query parameters on `postgres://` URLs are passed
through) changes the session zone, which affects only `TIMESTAMP` (without zone) values that idp does
not use; `TIMESTAMPTZ` comparisons are instant comparisons in PostgreSQL regardless of the session zone.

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
both still mean "no expiry"), so both expiry fields refuse the same way. As a side effect every
wrongly typed body field (`{"enabled": "yes"}`) is now named too, which the conventions asked for all
along.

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

A daylight-saving day is handled by the browser: `new Date(2027, 2, 28, 23, 59, 59)` is 23:59:59 local
on the day Europe moves to summer time, whatever the day's length.

The audit range (`audit-list.ts`) already turns local days into instants (the start of From, the start
of the day after To) and is unchanged; the admin-ui spec now states both under one requirement.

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
Re-saving the date (pick 2027-01-31 again) makes it end at Berlin's 23:59:59. For a personal project
without production data this was judged acceptable; the alternative (an SQL migration in three dialects
subtracting a guessed offset) would move real deadlines by a guess.

### 6. Server-rendered pages and emails show no dates or times

The sign-in pages and the five mail templates state validity as durations ("open this link within
30 minutes", "it works for 24 hours") and never a date or time. That stays the rule: a duration needs no
time zone and reads the same for everyone. If a server-rendered text ever has to show a time, it is
written in UTC and labelled "UTC" (`2027-01-31 21:59 UTC`), because the server does not know the
reader's zone. The rule goes into the spec so that it is not lost.

Rejected: **formatting server-rendered times in a configured zone** (an `IDP_TIME_ZONE` setting) — a new
setting for text that does not exist today.

### 7. Where the rule lives in the specs

- `platform` gains **Times in UTC**: storage, comparison, API serialisation and input, logs and
  server-rendered text. It is cross-cutting (profile API, admin API, OIDC, mails), so it sits with the
  other cross-cutting runtime rules (logging, no secrets in logs) rather than in `admin-api`.
- `admin-ui` gains **Dates in the browser's time zone**: how a picked date becomes an instant and how
  instants are shown.
- No existing requirement text changes: the admin API conventions' "malformed → 400 naming the field"
  already covers Decision 3; the audit range's "whole local days" is restated, not changed; the
  scenarios naming expiry dates (`yusuf` expired on 2027-03-31) read correctly with local dates.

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
