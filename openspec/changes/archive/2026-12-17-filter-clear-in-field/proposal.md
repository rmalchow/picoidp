# Clear control in the filter field

## What this is

A **filter field** is a text field in a list's toolbar that narrows the list, such as the audit log's actor and
action fields. Its right-hand edge holds a small control: a **chevron** (the arrow that says "this opens a list") while
the field is empty, and a **clear** control (an "x") while it holds a text.

## What changes

- The combobox (`kit-combobox`) draws the chevron while empty. The clear control takes the chevron's place and size while
  the field holds a text, and its accessible name is the caller's clear label, never English written into the kit.
- Clicking the clear control empties the field, forgets its matches and returns the focus to the field.
- Every child of the filter row (`.kit-filters`) centres on its line, a label wrapper around a native select included.
  Before, a label wrapper sat 2 px above its neighbours.

Worked example: the audit log's actor field holds `al`. Its right edge shows an "x". A click on it empties the field,
the chevron returns, and the cursor is in the field, ready for the next name.

## Rejected

- **A clear button beside the filter, as picogit drew it.** It takes its own room in the toolbar and sits apart from the
  field it clears.
- **A clear control on native selects.** A select cannot hold a button inside it. A select that needs clearing becomes a
  combobox instead; the native select keeps its chevron.

## Impact

- `frontend/shared-ui/angular/combobox.ts`: the chevron, the clear control's place, the focus on clear.
- `frontend/shared-ui/styles/lists.css`: `.kit-filters > *` centred.
- Spec: the combobox requirement gains the chevron and clear rule (see `specs/shared-ui/spec.md`). No API, data or text change.
- Requested by picogit's UI review (`findings/shared-ui-request-filter-clear.md`, picogit repository); picogit copies the shared
  styles and components from picoidp.
