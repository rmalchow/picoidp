## 1. Change

- [x] 1.1 `openspec/changes/shell-shared/` with proposal, design, this delta and tasks

## 2. Move and rename

- [x] 2.1 `mv` `top-bar.ts`, `brand-mark.ts`, `app-logo.ts`, `footer.ts`, `app-tiles.ts` from `frontend/projects/kit/src/` to `shared-ui/angular/` (no `git mv`; the working-tree edits stay)
- [x] 2.2 Selectors `kit-top-bar`, `kit-brand`, `kit-brand-mark`, `kit-brand-lockup`, `kit-app-logo`, `kit-footer`, `kit-app-tiles`; inputs for brand, subtitle, links, labels; slots `[leading]`, `[end]`, `[filter]`
- [x] 2.3 Remove picoidp names and `idp-` from the moved files, including their comments
- [x] 2.4 `shared-ui/angular/index.ts` exports the moved names
- [x] 2.5 Kit `index.ts` re-exports the moved names from `@shared-ui`, exports `PRODUCT`, `kt`, `LANGUAGES`; `search-key.ts` no longer defines `APP_FILTER_ABOVE` and `filterApps`

## 3. Apps and styles

- [x] 3.1 Profile app: `app.ts`, `apps.ts`, `security.ts` use the `kit-` tags and the projected menus
- [x] 3.2 Admin app: `app.ts`, `sidebar.ts`, `overview.ts`, `object-pane.ts`, `chip.ts`, `client-logo.ts`, `theme-preview.ts` use the `kit-` tags
- [x] 3.3 Component specs that query the old tags use the new ones
- [x] 3.4 `shared-ui/styles/base.css` and `lists.css`: the renamed selectors
- [x] 3.5 `frontend/scripts/shared-ui-boundary.baseline.json`: `base.css` idp-prefix 7 to 1, `lists.css` idp-prefix 22 to 21

## 4. Reference page

- [x] 4.1 `shared-ui/reference/index.html`: a section per moved component, plain markup with the emitted class names, fixed data, no script

## 5. Verify and archive

- [x] 5.1 `node frontend/scripts/check-shared-ui.mjs --baseline frontend/scripts/shared-ui-boundary.baseline.json` passes (no suites run)
- [x] 5.2 `npx openspec validate --all --strict`
- [x] 5.3 Delta synced into `openspec/specs/shared-ui/spec.md`; change archived to `openspec/changes/archive/2026-12-16-shell-shared`
- [ ] 5.4 Owner: regenerate `backend/internal/web/static/shared/` with `node frontend/scripts/sync-shared-css.mjs`, regenerate screenshot baselines, and run the suites once
