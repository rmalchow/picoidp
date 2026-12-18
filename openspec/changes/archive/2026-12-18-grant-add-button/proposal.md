# Add button in the grant dialog

## What the dialog does

The dialog opened by the Access section's **Add** button holds the grant form. Its fields, top to bottom: **who**
(an empty search field: the user, group or folder receiving the permission), **may** (the permissions to give), and
**on** (the object the permission applies to, fixed to the object being viewed).

## What changes

- The buttons at the bottom right of the form are **Cancel** and **Add**. They appear once either *who* or a
  permission is chosen. Add is disabled until both are chosen, and a note above the buttons says what is missing.
- The button was labelled "Grant"; it now reads "Add", the same word as the section's Add button that opens the dialog.

Worked example: an administrator opens the dialog on `staff/sales`. Nothing is chosen, so no buttons show. They tick
`read`: Cancel and a disabled Add appear, with the note "Pick whom to grant to.". They pick the group `sales-team`:
the note goes, and Add is enabled.

## Rejected

- **Renaming the section's Add button to "Grant".** The owner's word for the action is "add"; the dialog title
  "Grant access" stays, since it names what the dialog is for.

## Impact

- `frontend/projects/admin/src/app/grant-row.ts`: the button's label.
- Texts: the unused "Grant" string removed in all seven languages (`admin.grant.grant`).
- Spec: the Access requirement's grant sentence (see `specs/admin-ui/spec.md`). No API, data or permission change.
