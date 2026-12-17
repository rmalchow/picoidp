# Audit log filters: actor and action

## Why

The whole directory's audit log (`/admin/audit`) lists every event, newest first, in pages of 25. An
administrator who asks "what did carol change?" or "when was the theme last changed?" has only two
ways to narrow it today: a time range, or paging through the trail. Neither answers the question.

Two filters close the gap:

- **Actor**: the principal who performed the event. In this codebase an audit event records an
  `actor_id` (the id of the user, group or client that acted) next to its `actor_name`, so the
  filter compares ids, not names. A name can be shared or renamed; an id cannot.
- **Action**: the event's action code, a dotted string such as `theme.update` (a theme was changed),
  `signin.success` (a sign-in succeeded) or `remember.create` (a "remember me" sign-in was stored).
  The admin app shows it in words ("Theme changed", "Sign-in succeeded", "remember created").

Worked example with the values the project's own tests use. Carol (actor id `3f2a…`, shown in the
URL in full) changes the accent of crm's theme, which records one `theme.update` event; later alice
signs in, which records `signin.success`.

| Request | Events returned |
|---|---|
| `GET /api/audit` | both, newest first |
| `GET /api/audit?action=theme.update` | carol's accent change only |
| `GET /api/audit?actor=3f2a…` | carol's events only (the accent change, and any other she made) |
| `GET /api/audit?actor=3f2a…&action=theme.update` | the accent change only: the filters combine |
| `GET /api/audit?action=nope` | 400, naming `action` |

The admin app gets the same three controls: an actor combobox (type a name, pick a person, group or
client), an action select (a combobox over the actions the API knows, typed to filter), and a clear
slot that resets every filter. The filter values are part of the URL, so a filtered view can be
bookmarked and reloaded.

## What changes

- `GET /api/audit` accepts `actor` (an id) and `action` (one value of the action enum). An unknown
  action or a malformed actor id is refused with 400 naming the parameter. They combine with `object`,
  `since`, `until` and the cursor.
- The action enum becomes a list in the backend (`directory.AuditActions`). Until now the action
  names existed only as string literals at each `record` call; the list is what the 400 checks
  against, and a test fails when a recording call uses a name the list lacks.
- `GET /api/audit/actions` returns that list, so the admin app's action select offers exactly the
  values the API accepts. Nothing else is added to the API.
- The admin app's whole-log toolbar gains the actor combobox and the action select, the clear slot,
  and URL state for actor, action and the time range. Object sections and the overview are unchanged.

No migration: the `audit_events` table already has `actor_id` and `action`, and both are read by the
new query.

## Rejected

- **A free-text search over the event detail.** The detail is JSON whose keys differ per action
  (`{"changes": {"accent": ["#0b5cad", "#c2410c"]}}` for a theme, `{"username": "alice"}` for a
  user). A text search would match any field of any action, return noise for common words, and
  would need an index the three dialects do not share. Filtering on the two columns that are already
  indexed and typed answers the questions asked, and nothing else is asked.
- **A separate endpoint for the filtered trail** (for example `GET /api/audit/by-actor/{id}`). It
  duplicates the listing's cursor, its time range and its access rules (an administrator sees only
  what they may read, and the client address only to root administrators). Two query parameters on
  the existing listing reuse all of that.
- **A constant list of actions in the admin app.** The list would have to be kept in step with the
  backend by hand, and the 400 check would then rely on a list the frontend owns. The backend owns
  the enum; the frontend asks for it.
- **Filtering by actor name.** Names are not unique across kinds (a user and a group may share one)
  and change with renames; the id is what the event stores.

## Decisions a reviewer will ask about

The decisions that outlive the review are recorded in `design.md`: how the enum is kept complete, why
the action select is a combobox over a list fetched once, and why the filters are inputs of the page
and not state inside the list.

## Scope and verification

Backend: the store query and the handler, with a store test on each dialect that CI runs (the test
helper runs sqlite here; postgres and mysql run in CI only) and HTTP tests for the 400s and the
filters. Frontend: the admin app's audit list and page, their unit tests, and the admin build.
Specs: the admin API's audit listing and the admin UI's audit log requirement, each changed by a
delta; the action list is a new requirement.
