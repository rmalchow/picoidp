## Why

Owner tweak (2026-12-05), UI only: renewing a membership opened its form above the whole list, away
from the row being edited. It should open inline, at the row.

## What Changes

- `frontend/projects/admin/src/app/relations.ts`: a row's Renew opens the expiry and note (the existing
  `#meta` template: Expires, Note, Cancel/Renew) in a list item inserted directly below that row; the
  block above the toolbar is gone. One edit row at a time: `renewing()` is the id of the row whose form
  is open, so opening another row's Renew switches the edit. The other rows' actions stay usable.
- Focus: opening focuses the Expires field; Cancel, Escape (on the edit row) and a successful Renew
  return it to the row's Renew button (found by `data-renew="<id>"`). When the renewed row leaves the
  page on reload (e.g. under "Expiring only"), the focus goes to the filter field instead of `<body>`.
  Same `afterNextRender` pattern as `object-actions.ts`.
- A remove error on the row being renewed shows inside its edit row. Removing that row closes the edit.
- When the renewed row leaves the shown page (filter, "Expiring only", another page), its edit row closes
  instead of staying open unseen. Renew on the row already being renewed closes its edit row (the button
  carries `aria-expanded`). The edited row keeps its actions visible.
- Row separators (`styles.scss`): `.row ~ .row` instead of `.row + .row`, so the row after an edit row
  (or an error line) keeps its separator.
- The add row, paging, filter and "Expiring only" are unchanged.
- Spec: `admin-ui` "Members and memberships".

## Decisions

- **Inserted row, not expand in place.** The row is a flex line (chip, meta, actions); putting the form
  inside it would mean wrapping or restyling it. A sibling `<li class="renew-edit">` spans the list's
  width with the existing `.inline-form` box, and the row itself keeps its layout and columns.
  The renewed chip stays in its row; the edit row has no chip of its own (it is labelled
  "Renew <name>" for assistive technology, and the Renew button carries `aria-expanded`).
- **Focus fallback is the filter field**, the first stable control of the section: the toolbar is
  always rendered, the list may be empty.
- **Escape only on the edit row.** The host's Escape still closes only the add form, as before.
