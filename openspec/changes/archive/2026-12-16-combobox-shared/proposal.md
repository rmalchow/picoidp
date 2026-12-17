## Why

The top search of the admin app (`frontend/projects/admin/src/app/live-search.ts`) is a combobox: a text field that shows a
list of matches while the reader types, and lets the reader move through that list with the arrow keys. A combobox is
the one input whose keyboard behaviour is easy to get subtly wrong, so the project keeps a written reference for it
(`ui.md` section 3.1 and the live specimen `ci-ux/combobox.html`, both in the sibling repository `picorules`, at
`/home/rm/Git/git.rand0m.me/share/picorules/`; `ui.md` is not part of this repository). picogit has the same pattern as
`pg-combobox` (`picogit/frontend/projects/kit/src/combobox.ts`).

Today the two versions disagree. Terms used below:

- **Combobox**: a text field with a list attached. The field is an `input` with the ARIA role `combobox`; the list is a
  `listbox` of `option` rows. "Active option" means the row the arrow keys have reached; it is named to assistive
  technology through `aria-activedescendant`, and focus never leaves the field.
- **Keyboard behaviour**: what each key does while the field has focus. The reference table (design.md, section 1)
  lists the keys; this change fixes one behaviour for all of them.
- **Shared folder**: `shared-ui/`, the folder of generic parts with no picoidp name in it (openspec `shared-ui`,
  requirement "Shared UI boundary"). A file in it may not import outside its folder.

Worked example of the drift. In the admin's top search, the reader types `adm`, and the list shows `alice` and
`admins`. Pressing ArrowUp with the list closed does nothing, but in picogit it opens the list on its last row. Pressing
Escape clears nothing in the admin; in picogit a second Escape clears the text. The same two keys mean different things in
two apps that share one design system, and a reader moving between the apps learns two behaviours.

## What Changes

- The combobox moves to the shared folder as `kit-combobox` (`shared-ui/angular/combobox.ts`), with one keyboard
  behaviour: the rows of the reference table, which design.md, section 1, compares with the two implementations.
- The admin's top search (`idp-live-search`) keeps its look and its app-specific parts (the chip for each match, the
  "All results" row, the two-character minimum, the search page on Enter) and renders them through the shared component.
  Its keyboard handling moves out of the admin app.
- The field's style (the rows of the list, the active row, the empty and error lines, the "/" hint) moves from the
  component styles of `live-search.ts` to `shared-ui/styles/forms.css` and `base.css`, under `kit-` names, with the same
  look.
- The classes `Combobox` (selector `kit-combobox`) and `ComboboxOption` (the template directive `ng-template[kitComboboxOption]`)
  are exported by `shared-ui/angular/index.ts` and re-exported by
  `frontend/projects/kit/src/index.ts`, so the admin imports them from `@idp/kit`.
- The reference page (`shared-ui/reference/index.html`) shows the combobox with fixed data: an open list with an active
  row, and a list with no match.

Not changed here: the people picker (`frontend/projects/admin/src/app/picker.ts`, `idp-picker`). It is a different
pattern (no combobox role, results open on focus, several kinds in one list, chips drawn by its parent). It is the
Input group's later work, not S10. The multi-select with chips is not built here either: the reference describes it, and
no S10 screen needs it yet.

## Impact

- `shared-ui/angular/combobox.ts` (new), `shared-ui/angular/index.ts`, `shared-ui/styles/forms.css`, `shared-ui/styles/base.css`,
  `shared-ui/reference/index.html`.
- `frontend/projects/kit/src/index.ts` (re-exports), `frontend/projects/kit/src/search-key.ts` (exports `isSearchKey`, so the
  top search can keep the "/" key).
- `frontend/projects/admin/src/app/live-search.ts` and its spec `live-search.spec.ts` (one ArrowDown less in the test that
  picks the second row, because typing now makes the first row active; design.md, section 1).
- `backend/internal/web/static/shared/` is the server's copy of `shared-ui/styles/`. This change does not touch
  `backend/`; the owner runs `node frontend/scripts/sync-shared-css.mjs` (openspec `shared-ui-go-sync`), as with S9.
- No new text: the labels the component shows are the existing keys `admin.common.search`, `admin.search.placeholder`,
  `admin.search.placeholder_short`, `admin.search.results`, `admin.search.nothing_found` and `admin.search.all`.
  No key is added or removed, so no translation changes.
