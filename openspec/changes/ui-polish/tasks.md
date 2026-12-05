Paths are under `frontend/projects/` unless written out. UI only.

## 1. Object actions and "/"

- [x] 1.1 `admin/src/app/object-actions.ts`: focus into the opened dialog or inline delete confirmation; Escape/Cancel/a done action close and return the focus to the opener (the ⋯ button when opened from the menu or when the opener is gone)
- [x] 1.2 `kit/src/search-key.ts`: `[role="menu"]` added to the selectors that stop "/"

## 2. Centred search

- [x] 2.1 `kit/src/top-bar.ts`: `.start` / `.middle` / `.end`; grid `minmax(max-content,1fr) minmax(0,26rem) minmax(max-content,1fr)` from 60rem, flex below
- [x] 2.2 `admin/src/app/live-search.ts`: no side margins from 60rem

## 3. Shared My applications

- [x] 3.1 `kit/src/app-tiles.ts` (new, exported): the Overview's card of application tiles with filter, empty and no-match lines
- [x] 3.2 `admin/src/app/overview.ts` and `profile/src/app/apps.ts` use it; `apps.spec.ts` selector updated for the `<p class="no-match">`

## 4. Client headline

- [x] 4.1 `admin/src/app/object-pane.ts`: `<idp-app-logo>` in a client's headline

## 5. Docs and spec

- [x] 5.1 `docs/users/admin-app.md`, `applications.md`, `signing-in.md`
- [x] 5.2 Spec deltas `admin-ui`, `profile`; `npx openspec validate ui-polish --strict`

## 6. Checks

- [ ] 6.1 `development/dev ui-check` — deferred to the round's final combined checks (2026-12-05)
- [ ] 6.2 By the owner, in the browser: ⋯ dialogs by keyboard (Enable…, Approve…, Move, Delete; Escape returns the focus); "/" with a menu open; search centred at wide widths and no overlap below 60rem; profile top bar unchanged; My apps tiles in the profile vs. the Overview (mixed logo/no-logo, filter, no match, empty); a client's headline logo — deferred: archived before this check (2026-12-05)
