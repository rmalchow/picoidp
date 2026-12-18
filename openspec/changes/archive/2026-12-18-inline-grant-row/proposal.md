# Inline grant row again

## What changes

The grant form is the last row of the Access grid again, as before the dialog. It shows the object as the target in
the Incoming view, and the other side (who) is an empty search field. The buttons Cancel and Add appear at the bottom
right once either side or a permission is chosen. Add is disabled until both are set, and a note says what is missing.
There is no Add control in the section head.

Worked example: an administrator opens the Access section of `staff/sales`. The last row reads "who" (empty),
"may" (Permissions), and the fixed object `sales`. They tick `read`: Cancel and a disabled Add appear, with the note
"Pick whom to grant to.". They pick `sales-team`: the note goes and Add is enabled.

## Rejected

- **Keeping the dialog.** The owner asked for the inline row back.
- **Keeping the header Add button.** It only opened the dialog; with the row back it has nothing to do.

## Impact

- `frontend/projects/admin/src/app/access.ts`: the dialog and the header button removed; the grant row placed last.
- `frontend/projects/admin/src/app/grant-row.ts`: back to the inline row; the button reads "Add".
- `frontend/projects/admin/src/styles.css`: the grant row's grid rules restored; the row layout kept.
- Texts: `admin.grant.title` removed (all languages).
- Spec: the Access requirement (see `specs/admin-ui/spec.md`). The sections order stays. No API or permission change.
