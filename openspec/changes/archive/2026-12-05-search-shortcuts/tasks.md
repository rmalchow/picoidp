Paths are under `frontend/projects/` unless written out. UI only.

## 1. Kit

- [x] 1.1 `kit/src/search-key.ts`: `isSearchKey`, `SearchKey` directive, `filterApps`, `APP_FILTER_ABOVE`, `AppFilter`; exported from `kit/src/index.ts`
- [x] 1.2 `kit/src/styles/_base.scss`: `.kit-key` badge, hidden without hover

## 2. Lists

- [x] 2.1 `profile/src/app/apps.ts`: header as `kit-section-head`, `idp-app-filter` with `shortcut` above 6 entries, filtered list, "No applications match" row
- [x] 2.2 `admin/src/app/overview.ts`: `idp-app-filter` (no shortcut) in the "My applications" header above 6 entries, filtered tiles, "No applications match" cell

## 3. Top-bar search

- [x] 3.1 `admin/src/app/live-search.ts`: `idpSearchKey` on the field, "/" key badge

## 4. Specs, docs

- [x] 4.1 Existing unit tests: no assertion broken; review added `apps.spec.ts` "Apps filter" pinning the no-match line's own class (a `.none` rule had hit logo-less `idp-app-logo`)
- [x] 4.2 `docs/users/signing-in.md`, `applications.md`, `admin-app.md`: filter and "/"
- [x] 4.3 Spec deltas `profile` "My applications", `admin-ui` "Search and object picking", "Overview"; `npx openspec validate search-shortcuts --strict`

## 5. Checks

- [ ] 5.1 `development/dev ui-check` — deferred to the round's final combined checks (2026-12-05)
- [ ] 5.2 By the owner, in the browser: My apps and the admin Overview with more than 6 applications (filter by name and by URL, no match, Escape), "/" on several admin routes and on My apps, "/" inside a field and with the object actions' dialog open — deferred: archived before this check (2026-12-05)
