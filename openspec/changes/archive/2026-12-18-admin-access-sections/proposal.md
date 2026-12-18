# Access panel: inherited first, granted here, grant in a dialog

## What the panel is

The **Access** section of an object (a user, group, folder or client) answers "who can do what to this object".
Its Incoming view has rows: each row is a **principal** (who), the **permissions** they hold (may), and the **target**
(on), the object the permission applies to. A row with the object as target and an inherited permission comes from a
folder above it (inherited); a row granted on the object itself is set here (granted here).

## What was wrong

The grant form was the last row of the same five-column grid as the entries. Placed after the inherited rows, it
took the columns of the rows above it and broke the layout (see the screenshot of alice's Access section: the form's
search sat in the "may" column, its permissions menu under it, and the grant's own columns no longer lined up).
The sections also ran in the opposite order: "Set directly here" came first, the inherited entries second.

Worked example: alice has one inherited entry (`admins` may admin the root folder, below) and no entry on her own. Before:
"Set directly here: nothing is granted here directly", then "Inherited from folders above", then the broken form under
the inherited row. After: "Inherited from folders above" with the `admins` row, then "Granted here: nothing is granted
here directly.", and an **Add** button in the card head. Add opens a dialog titled "Grant access"; the form stacks
its three sides top to bottom: who, may, on.

## Rejected

- **Keeping the form as a row and fixing its columns.** The form has a picker, a permissions menu and a
  recursion toggle, which need more width than one grid column; a row in the grid cannot give them that without
  affecting the rows above. A dialog keeps the list a list.
- **An inline form panel below the list.** It would still sit under the inherited rows and push the list down while
  it is open. The dialog leaves the list where it is.
- **Renaming "Set directly here" to a different idea.** The label is the same fact; "Granted here" says it in the
  words the grant form uses ("Grant access", "Grant"). German: "Hier erteilt".

## Impact

- `frontend/projects/admin/src/app/access.ts`: the section order (`sectionOrder`), the Add control, the dialog.
- `frontend/projects/admin/src/app/grant-row.ts`: the form stands alone in the dialog, emits `finished`.
- `frontend/projects/admin/src/styles.css`: the grant row's grid rules removed.
- Texts: `admin.access.direct` ("Granted here", seven languages); new `admin.grant.title` ("Grant access").
- Spec: the Access section requirement (see `specs/admin-ui/spec.md`). No API, data or permission change.
