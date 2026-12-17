# Focus opens the combobox

## What a combobox is

A **combobox** is a text field that offers matches as you type, here `kit-combobox` (shared-ui/angular/combobox.ts).
Example: the admin audit log's "actor" field lists users, groups and clients that match the text.

## What changes

Taking the focus of the field now opens the list and runs the search at once, for the field's current text, when that text
meets the field's minimum length. A field with a minimum of 0 (the audit log's actor and action) therefore lists its matches
on focus; a field with a minimum of 2 (the top search) stays closed until two characters are typed. Before, focus did nothing: a reader had to click or press ArrowDown. A click
still opens it, and typing still searches after a 250 ms pause.

Worked example: an administrator tabs into the audit log's actor field. Before, the field stayed closed until a click; now
the list shows the first users, groups and clients at once, and Tab out closes it again.

## Rejected

- **Opening on focus only for empty fields.** The reader's text already drives the search; the same rule for every field
  is simpler to learn and to test.

## Impact

- Shared component: `frontend/shared-ui/angular/combobox.ts` (a `focus` handler calls `show()`; the doc comment).
- Spec: the combobox requirement's focus scenario is replaced (see `specs/shared-ui/spec.md`). No API, data or text change.
