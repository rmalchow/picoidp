# Keep the rows until the new page arrives

## Why

Every admin list that is paged (the audit log, the object lists, a folder's children, a client's
principals, the approvals queues, a group's relations) fetches its rows from the admin API one page at a
time. When a filter changes (a search text typed, an actor or action picked, a time range set, a page
size chosen), the list asks the server again. Until the answer comes back, the list has to show something.

Today it shows nothing. `Paging.load()` in `frontend/shared-ui/angular/paging.ts` clears the rows, the
total and the next-page cursor before it sends the request. The table therefore goes through three
states on every filter change, and the eye sees the middle one as a flicker:

| time | what the table shows | why |
|------|----------------------|-----|
| 0 ms | 25 rows of "alice", "bob", … | the list before the change |
| 1 ms | no rows, the empty-state text when nothing is loading | `load()` cleared `items` |
| 180 ms | 12 rows of the new filter | the answer arrived and filled `items` |

A worked example: an administrator on Users types `ali` into the search field. The 25 rows of the page
they were reading disappear at once, the table is blank for the duration of the round trip, and then
twelve rows appear. Nothing in the first frame told them the list was about to change; the blank frame
reads as "no users". The row height and the card's height both collapse and grow, so the whole page
jumps. A list that stays where it is and changes its content in place does not do this.

The fix: the old rows stay until the answer replaces them. The owner decided against a scrim over the list
while it loads: the replacement alone is enough.

## What changes

1. `Paging.load()` no longer clears the rows, the total or the cursor before the request. The page still
   goes back to 1 and the cursor starts over, as before, so the pager shows the first page's number at
   once. When the answer arrives, `go()` replaces the rows, the total and the cursor, which it already did.
2. On a failed load (a new filter that the server refuses or cannot answer), the rows are cleared and the
   error is shown, as it was before. Only a successful answer keeps the rows until it arrives. Without
   this, a failed search would show rows that do not match the filter next to the error.
## What changes

1. `Paging.load()` no longer clears the rows, the total or the cursor before the request. The page still
   goes back to 1 and the cursor starts over, as before, so the pager shows the first page's number at
   once. When the answer arrives, `go()` replaces the rows, the total and the cursor, which it already did.
2. On a failed load (a new filter that the server refuses or cannot answer), the rows are cleared and the
   error is shown, as it was before. Only a successful answer keeps the rows until it arrives. Without
   this, a failed search would show rows that do not match the filter next to the error.
3. The card of each paged list is `aria-busy="true"` while `paging.loading()` is true, so that assistive
   technology knows its content is being replaced. Nothing is drawn over the rows.

## What was rejected

- **A scrim over the card while it loads** (the first version of this change: a translucent layer fading in
  over 300 ms, the card busy, clicks on the old rows blocked). Dropped by the owner: the replacement of the
  rows is feedback enough, and the layer sat over the rows for a moment after the answer.
- **A spinner over the page, skeleton rows, or a spinner beside the pager.** Each hides the change being made,
  or stands in for rows that the owner asked to keep.

## Impact

- Frontend only: `Paging` in shared-ui, the shared list stylesheet, and the admin list templates above.
- No API, data or translation change.
- The spec's Paged lists requirement gains the rule that the rows stay until the answer arrives. See `specs/admin-ui/spec.md`.
