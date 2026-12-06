## Why

Owner tweak (2026-12-06), UI only. In erin's Outgoing view the row for her direct `admin` entry on
`staff/sales` had an empty first column next to a "via sales" row, which made it look as if the
principal were missing. The add row began as one wide "Add…" search that didn't say which side of the
entry the object was on. The other side and the permissions only showed up after a pick, and Grant
was enabled as soon as one permission was ticked.

## What Changes

- **The object is shown as itself** (`admin/src/app/access.ts`, `grant-row.ts`). Wherever the object
  appears in the Access section (the principal column of a direct entry in Outgoing, the target column
  in Incoming and in "Check a user", the grant row's fixed side) it is its usual chip with a quiet
  "this user / group / folder" pill, instead of the italic text "this user" alone. In erin's Outgoing
  view the `admin` row now shows erin's chip marked "this user" rather than an empty cell.
- **No "via" label** (`access.ts`). An Outgoing row held through a group or folder shows just that
  group's or folder's chip in the principal column (the column header already says "Through"); the
  word "via" in front of it is dropped. The unused `.acl-via` and `.acl-self` styles are removed.
- **Grant row with fixed sides** (`admin/src/app/grant-row.ts`). From the start the row is laid out in
  the grid's columns, with the object as a chip on its side: on the right (target) in Incoming, on the
  left (principal) in Outgoing. The other side is a picker in its own column. After a pick that column
  holds the chip with an × to pick again. In Incoming the permissions can be chosen before the
  principal, because the target is known. The former single "Add…" field spanning the row is gone.
- **Grant only a valid entry**. Grant is disabled, and a short hint says why, until there is a
  principal and a target, the principal is a user, group or folder, at least one permission is ticked,
  every ticked permission is grantable on the target (`acl` and the permission held, `rules.grantable`),
  and recursion is asked only for a folder. Whether the caller holds a permission *recursively* is not
  known to the client, so the admin API still refuses a recursive grant without it, and the refusal is
  reported per permission as before.

Rejected: a new API field exposing "held recursively" so the client could validate that too. It would
be a new data surface for a case the API already refuses with a clear message.
