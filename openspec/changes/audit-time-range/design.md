## Context

`GET /api/audit` (requirement "Audit listing") lists audit events newest first. Two query shapes exist:

- `GET /api/audit` is the whole trail, only for a caller holding `admin` on the root folder.
- `GET /api/audit?object=<id>` lists the events whose target or related object is `<id>`. Each event is
  kept only if the caller holds `read` (`acl` for `acl.*` events) on its target.

Paging is by `before=<event id>`: the store resolves that id to its `(occurred_at, id)` position and
continues below it. `limit` is 1–200, 50 by default. Before this change, `directory.Audit(ctx, object,
before, limit)` took positional arguments.

**Relation to other open changes.** `passkey-levels` modifies `oidc` and `authentication` requirements
only. `client-groups-claim-toggle` modifies the admin-api requirement "Client administration".
`admin-ui-lists-and-forms` is the consumer of this change. No other open change touches "Audit
listing".

## Goals / Non-Goals

**Goals:** a time range on the audit listing; a cursor that promises a next page only when there is one.

**Non-Goals:** an event count; filters by actor or action; changes to the visibility rules.

## Decisions

### 1. `since` inclusive, `until` exclusive, RFC 3339

A half-open interval `[since, until)` is the one shape where consecutive ranges neither overlap nor
leave a gap. The app's custom range "2026-12-01 to 2026-12-03" in Berlin (UTC+1) sends:

```
since = 2026-11-30T23:00:00Z    start of 1 December, local
until = 2026-12-03T23:00:00Z    start of 4 December, local, so 3 December is whole
```

An event at 2026-12-03T22:59:59.999Z is in; one at 2026-12-03T23:00:00Z belongs to the 4th and is out.

**Rejected: an inclusive `until`.** The app would have to send "end of day", `23:59:59.999…`. That is a
precision guess: events are stored with microseconds on PostgreSQL and MariaDB, and nanoseconds may
appear in Go values. An event in the last fraction of a second could fall between two ranges.

**Rejected: date-only parameters (`from=2026-12-01`).** A date has no time zone. The server would have to
pick UTC or the server's zone, while the administrator thinks in the browser's local days. The client
knows the zone, so it sends exact instants.

The times are parsed with Go's `time.RFC3339`, the format the API's own timestamps use, and compared in
UTC (`aq.Since.UTC()`), because all three dialects store UTC. A value that does not parse is answered
with `badParam(w, "since")`, the 400 `{"error":"bad_request","message":"malformed or out of range",
"field":"since"}` every other query parameter uses.

**`since` after `until`** gives an empty interval and an empty page, not an error. That is what the
interval means, and the app's custom range can produce it while the administrator is still typing the
second date.

### 2. `AuditQuery` instead of positional arguments

```go
type AuditQuery struct {
    Object, Before *uuid.UUID
    Since, Until   *time.Time
    Limit          int
}
```

Five positional parameters, four of them pointers, would make every call site an easy place to swap
`Since` and `Until`. A struct names them. This is the same shape the store already uses for
`FindQuery` and `MemberQuery`.

### 3. The cursor only when older events follow: fetch `limit + 1`

Before:

```go
evs, _ := h.dir.Audit(ctx, object, before, limit)
if len(evs) == limit { next = evs[limit-1].ID }      // full page: assume more
```

A trail of exactly 50 events with `limit=50` answered `next`, and the following request answered
`{"items": [], "next": null}`. The new numbered pager showed › enabled, leading to an empty page 2.

After:

```go
evs, _ := h.dir.Audit(ctx, AuditQuery{…, Limit: limit + 1})
more := len(evs) > limit
evs = evs[:min(len(evs), limit)]
… next is the last kept event's id only when more
```

One extra row per request is the whole cost.

**Rejected: a separate "is there anything older?" query.** It costs a second round trip for the same
answer.

**With `object=`**, visibility is applied *after* the fetch: a page can be shorter than `limit`, which
the requirement already allows. `more` is decided on the unfiltered rows. So a cursor can still lead to
a page whose events are all invisible to the caller. That page is answered empty, as before, but it
still says correctly whether more follow. Filtering in SQL would need the caller's permissions per
target in the query, which is the larger change the requirement deliberately avoided ("a page MAY hold
fewer events than its size").

## Risks / Trade-offs

- **Clock skew between replicas** can put events a little out of order around a range boundary.
  → `occurred_at` is written as before; the range adds no new source of skew, and the newest-first order
  already had the same exposure.
- **An empty page with a cursor is still possible under `object=`** (Decision 3). → Documented by the
  "MAY hold fewer events" sentence. The app's pager handles an empty page.

## Migration Plan

None. The parameters are new and optional, and the cursor change only removes a cursor that led to an
empty page.
