## 1. The comparison: keyboard behaviour

Three sources describe a combobox's keys. They are compared row by row below. The first column is the reference:
`picorules/ui.md` section 3.1 (the table "Keyboard") and the live specimen `picorules/ci-ux/combobox.html`, which says
"the rows are the pattern". `ui.md` is not in this repository; its path is `/home/rm/Git/git.rand0m.me/share/picorules/ui.md`,
and it was read from there. The second column is the admin's top search as it is today (`live-search.ts`). The third is
picogit's `pg-combobox` (`picogit/frontend/projects/kit/src/combobox.ts`), read for its behaviour only.

Terms used in the table: "list" is the `listbox` under the field; "active" is the row the arrow keys have reached;
"commit" means the text is taken as the chosen value.

| Key or event | Reference (ui.md 3.1) | Admin top search, today (`live-search.ts`) | picogit `pg-combobox` | Chosen for `kit-combobox` |
| --- | --- | --- | --- | --- |
| ArrowDown | Opens the list and moves to the first row; while open, next row, wraps | Closed: reopens if the text has 2+ characters. Open: next row, wraps (the "All results" row counts) | Closed: opens. Open: next row, wraps | Reference: opens on the first row; open: next, wraps |
| ArrowUp | Opens the list and moves to the last row; while open, previous row, wraps. Focus stays in the field | Closed: nothing. Open: previous row, wraps | Closed: opens on the last row. Open: previous, wraps | Reference (picogit agrees) |
| Home / End | While open: first / last row. While closed: the caret moves in the text | No handler (the caret moves) | No handler | Reference: while open, first / last; closed, the caret |
| Enter | Picks the active row. Without one: nothing happens, no form is submitted | Picks the active row. Without one, and with 2+ characters: opens the search page for the text ("All results") | Picks the active row when the list is open. Otherwise the browser's default | Reference: picks the active row; without one, nothing is picked and no form is submitted. The search page is a deviation, see section 3 |
| Escape | First press closes the list and keeps the text. Second press (list closed) clears the text | Closes the list when open. Never clears | Closes; a second press clears the text and the value | Reference (the picogit behaviour) |
| Tab | Closes the list. The typed text stays and is not committed | No handler. The list closes when focus leaves the top search (kit `Dismiss`) | Blur closes the list; the text stays | Reference: closes; nothing is committed |
| Backspace | Multi mode only, on an empty field: removes the last chip | Native (single mode, no chips) | Native (no chips) | Not applicable: no multi mode is built here |
| Typing | Filters; search after 250 ms without typing; "Searching…" until the answer; the first row becomes active | 2+ characters, 250 ms (kit `debounced`); no row active until an arrow key; older answers dropped | 250 ms; the first row becomes active; older answers dropped; "Searching…" line | Reference: 250 ms, first row active, older answers dropped |
| Focus (Tab into the field) | Does not open the list (open question 3, decided) | Reopens the last matches when the text has 2+ characters | Does not open (a click or ArrowDown does) | Reference: no open on focus; a click or ArrowDown opens |
| Click on a row | Picks it | Opens the object | Picks it | Picks it; the caller decides what a pick does |
| "/" anywhere on the page | not in the reference | Focuses the field (kit `SearchKey`) | not in picogit | Kept for the admin's top search only, through `isSearchKey` |

Counting the ten keyed rows: picogit agrees with the reference on seven (ArrowDown, ArrowUp, Enter, Escape, typing, focus,
click), partly on Tab (its blur closes the list, as the reference's Tab does), and it lacks Home and End. Backspace is not
counted: it needs chips. The admin's top search agrees on the click row and partly on ArrowDown and typing; it differs on
ArrowUp, Home, End, Enter without a row, Escape, focus, and the first row of the typing rule.

## 2. The choice

**Replace the admin's keyboard with one shared component that follows the reference rows.** The shared component is a new
file, `shared-ui/angular/combobox.ts`, written from the reference table with picogit's structure (a field with a list, the
active row named by `aria-activedescendant`, a debounced search whose older answers are dropped). It is not a move of
either existing file, and the reason is what each file depends on:

- `live-search.ts` imports the admin's `Chip` (`chip.ts`), the admin's `T` translation pipe, and the kit's `Dismiss`,
  `SearchKey`, `debounced` and `apiError`. Its keyboard is correct for a search box and wrong for a combobox (table, rows
  ArrowUp, Home, End, Escape, Tab and focus).
- `pg-combobox` imports picogit's form field (`FieldContext`), its message catalogue (`kt`) and its icon (`pg-icon`), and
  it draws its list in the top layer as a popover. None of those exists in picoidp's shared folder, and porting them would
  bring picogit's field into the shared folder. Its keyboard, however, is the closest to the reference.

So the shared file takes picogit's keyboard (which already matches the reference on seven rows) and adds the two rows it
lacks, Home and End and the Tab behaviour as written. The admin's top search renders it with its app parts supplied as
inputs and a content template.

**Re-style or replace?** Replace the behaviour, keep the look. The CSS moves to `shared-ui/styles/forms.css` and `base.css`
under `kit-` names, with the same rules, so the top bar and the list look as they did. The one visible difference is the
list's placement: it stays absolute under the field, as today (section 3, the top layer).

### What is rejected, and why

- **Keep the admin's `live-search.ts` as it is, and add the shared component later.** Two keyboards for one pattern is the
  drift the split was written to prevent (`docs/proposals/shared-ui/changes.html`, S10: "Two versions of the keyboard
  behaviour is the drift to avoid"). The admin would keep seven rows that differ from the reference.
- **Move `pg-combobox` as it is.** It needs picogit's field, catalogue and icon, which picoidp does not have in the shared
  folder; copying them would copy picogit's branding and its field model into `shared-ui/`. Rejected for the same reason
  the notice stayed with the admin app in S9.
- **Re-style the admin's search and leave its keyboard.** Styling does not change a key. Rejected: the spec requirement is
  "the keyboard behaviour of the reference", which is a behaviour.
- **A dialog for each search.** Rejected by the reference itself (`ui.md`, decision table, "Dialog for every search"): too
  heavy for a list one keystroke away.

## 3. Deviations from the reference, recorded for the owner

Each is a choice the owner should confirm. None is a silent change.

1. **Enter without an active row, in the top search.** The reference says nothing happens. The top search keeps its
   behaviour of opening the search page for the text, because that is what the bar is for. The shared component emits
   `submitted` with the trimmed text and does nothing else; an app that does not bind the output keeps the reference's
   "nothing happens". Owner decision: keep the search page on Enter, or follow the reference strictly.
2. **"All results" row.** The top search shows a last row, "All results for the text", which is an option (it can be
   reached with the arrows and picked with Enter). The reference has no such row. The shared component draws a footer row
   when the caller gives a `footer` text (`footerPick` on pick); the top search is the only caller.
3. **Minimum length.** The reference says 1 character for a server search. The top search keeps 2 (the admin's current
   value, a `minLength` input of 2 in its template). Owner decision: keep 2, or follow the reference's 1.
4. **No "Searching…" line.** The reference draws it while the answer is on its way. The line is a new text, and every
   new text needs a key in every language (`i18n/README.md`). It is not added here; the list is empty until the answer
   comes, as it is today. Owner decision: add the key in seven languages in a later change, or keep the empty list.
5. **No open on focus.** The top search today reopens its last matches when the field gets focus. The reference does not
   open on focus (open question 3, decided, so that tabbing through a form opens no list). The top search follows the
   reference: a click or ArrowDown opens it.
6. **Typing makes the first row active.** The reference says so. The top search today has no row active until an arrow
   key. So after typing `adm` and pressing Enter, the first match opens; before, the search page opened. The spec test that
   picked the second match now presses ArrowDown once instead of twice (`live-search.spec.ts`).
7. **Placement.** The reference's open question 7 says production uses the top layer (a popover), so a card with overflow
   does not clip the list. The top bar's list stays absolute under the field, as today, because the top bar is not clipped.
   Moving to the top layer is a later change with its own look check.

## 4. Other decisions a reviewer would ask about

- **The component takes its text as inputs.** `label` (the field's name, also the list's name unless `listLabel` is
  given), `placeholder`, `footer`, `noMatch`, and `errorText` (a function from the error to the line shown). The top
  search passes its translations: `admin.common.search`, `admin.search.placeholder` (or `_short` below 30rem),
  `admin.search.all` with the text, `admin.search.nothing_found`, and `admin.search.results` as the list's name. No
  key is added or removed.
- **The `/` hint and the "/" key stay with the admin's bar.** The kit's `SearchKey` directive focuses its own host,
  which is not the input here, so the top search handles "/" itself with `isSearchKey` (exported from
  `kit/src/search-key.ts`, the same rule, not a copy). The hint `kbd` is projected into the component after the input,
  so the CSS sibling rule `.kit-search > input:focus ~ .kit-key` still applies.
- **Projection, not a wrapper element.** The component's own template is the input, the projected content and the list,
  with no `div` around them, so `.kit-search > input` and `.top .kit-search > idp-icon` (in `forms.css` and `base.css`)
  keep matching: the caller gives the component the class `kit-search`.
- **Chip and option template.** A row is drawn by the template `ng-template kitComboboxOption` (the directive
  `ComboboxOption`); without one, the row is its text (`textOf`). The admin's chip is the template; the shared file imports no chip.
- **Errors.** A failed search shows its text in a row with role `alert` in the list, as today. The reference puts the
  notice above the field; that is a placement choice, recorded in section 3 with the top layer.
- **Dismissing on a click outside stays with the admin's `Dismiss` directive** on the top search (its existing spec test
  depends on it). The shared component closes on blur, which covers Tab and clicks elsewhere in a browser.
- **Public methods.** `focus()`, `close()` and `clear()`. The top search calls `clear()` after a pick (the reference says the
  text becomes the picked name; the top search leaves the page, so it clears the text instead), and `close()` from its
  `Dismiss`.
