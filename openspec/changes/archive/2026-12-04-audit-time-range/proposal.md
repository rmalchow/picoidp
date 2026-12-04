## Why

This change is written **after the fact**. The work was done and tested in the working tree on `main`
(after `9f2a9eb`), uncommitted, together with `admin-ui-lists-and-forms`.

The audit log in the admin app needed a time filter: "what happened last week?", or "between 1 and 3
December?". The admin API's audit listing, `GET /api/audit`, could only page backwards from the newest
event. To see what happened on 2026-12-01, one paged back event by event until the dates matched. With
the dev seed writing about 60 events per run, that is already several pages; on a real directory it is
hopeless.

While adding the range, a second defect showed up in the same handler. The **cursor** is the value the
client sends back to get the next page; for the audit log it is `before=<id of the last event shown>`.
The handler set a cursor whenever a page was full. So a trail of exactly 50 events, asked for with the
default page size 50, answered a cursor. The app then offered "next page", and that page was empty. The
new numbered pager (`admin-ui-lists-and-forms`) shows this as an enabled › leading nowhere.

## What Changes

- **`since` and `until`** on `GET /api/audit`: two optional RFC 3339 times. RFC 3339 is the timestamp
  format the API already uses everywhere, for example `2026-12-04T09:30:00Z` or
  `2026-12-04T10:30:00+01:00`.
  - `since` is **inclusive**: an event at exactly `since` is listed.
  - `until` is **exclusive**: an event at exactly `until` is not.
  - The pair is a half-open interval, so ranges for consecutive days fit together without overlap or gap:
    `since=2026-12-01T00:00:00Z&until=2026-12-02T00:00:00Z` and
    `since=2026-12-02T00:00:00Z&until=2026-12-03T00:00:00Z` together list every event of both days,
    each once.
  - A malformed value (`until=yesterday`, a date without a time) is answered with 400 naming the
    parameter. This is the shape every other bad query parameter already gets:
    `{"error": "bad_request", "field": "until"}`.
  - `since` later than `until` is not an error: the range is empty and the answer has no events.
  - Both combine with `object=` and `before=` as expected: the range narrows whatever the query lists.
- **The cursor only when older events follow.** The handler now fetches one event more than the page
  size. It returns the cursor only when that extra event exists, and never returns the extra event itself.
- No new endpoint, table, index or setting. `audit_events.occurred_at` is already indexed, alone
  (`audit_events_time`) and after `target_id` and `related_id` for an object's events (migration
  `00002`). A range adds `occurred_at >= ? AND occurred_at < ?` to the existing query.

## Out of scope

- A `total` for the audit listing. Counting events under per-event visibility (an object's events are
  filtered by the caller's permissions on each event's target) would mean a second pass over the
  filtered rows. The pager works without it.
- Filters by actor or action. Nobody asked for them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `admin-api`: MODIFIED "Audit listing" (the time range; the cursor only when older events follow).

## Impact

- **Backend:**
  - `backend/internal/directory/browse.go`: `Audit` takes an `AuditQuery{Object, Before, Since, Until,
    Limit}` instead of positional arguments.
  - `backend/internal/web/admin_objects.go` `audit`: parses `since`/`until`, fetches `limit + 1`, sets
    `next` only when more events follow.
- **Tests:**
  - `backend/internal/directory/browse_test.go` (the range on all three dialects);
  - `backend/internal/web/admin_test.go` (empty range, malformed `until`, exactly full last page).
- **Frontend:** `admin-api.ts` `audit(…, since, until)`. The UI that sends them is part of
  `admin-ui-lists-and-forms`.
- **Order:** independent of `passkey-levels` and `client-groups-claim-toggle`. "Audit listing" is
  touched by no other open change.
