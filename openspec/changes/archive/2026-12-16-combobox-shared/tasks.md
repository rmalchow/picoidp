## 1. Change

- [x] 1.1 `openspec/changes/combobox-shared/` with proposal, design, this delta and tasks
- [x] 1.2 design.md: the keyboard comparison (reference, admin live search, picogit pg-combobox) and the choice

## 2. Move

- [x] 2.1 `shared-ui/angular/combobox.ts`: `kit-combobox` (the field and its list, the reference keyboard) and the option template directive `ComboboxOption` (`ng-template[kitComboboxOption]`)
- [x] 2.2 `shared-ui/angular/index.ts` exports both
- [x] 2.3 `shared-ui/styles/forms.css`: the list, its rows, the active row, the empty, error and footer rows, the "/" hint; `shared-ui/styles/base.css`: the top bar's list placement on a narrow window
- [x] 2.4 `frontend/projects/kit/src/search-key.ts` exports `isSearchKey`; `frontend/projects/kit/src/index.ts` re-exports `Combobox`, `ComboboxOption` and `isSearchKey`

## 3. Apps

- [x] 3.1 `frontend/projects/admin/src/app/live-search.ts` renders `kit-combobox` with its chip, its footer row, its two-character minimum, and the "/" key via `isSearchKey`; its own keyboard handling is removed
- [x] 3.2 `frontend/projects/admin/src/app/live-search.spec.ts`: the test that picks the second match presses ArrowDown once (the first match is active after typing)

## 4. Reference page

- [x] 4.1 `shared-ui/reference/index.html`: a combobox with an open list and an active row, and one with no match, plain markup, fixed data, no script

## 5. Verify and archive

- [x] 5.1 `node frontend/scripts/check-shared-ui.mjs` run once (no baseline change expected: the component uses no `idp-` name)
- [x] 5.2 `npx openspec validate --all --strict` passes
- [x] 5.3 Delta synced into `openspec/specs/shared-ui/spec.md`; change archived to `openspec/changes/archive/2026-12-16-combobox-shared`
- [ ] 5.4 Owner: `node frontend/scripts/sync-shared-css.mjs` (server copy of the styles), then the suites once (`development/dev test`, `development/dev ui-check`), the admin live-search spec included
