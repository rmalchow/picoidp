## 1. Change

- [x] 1.1 `openspec/changes/overlays-and-helpers-shared/` with proposal, design, this delta and tasks
- [x] 1.2 design.md: which parts move, which stay and why, the theme key token, focus return (UI-7)

## 2. Move

- [x] 2.1 `shared-ui/angular/`: `icon.ts` (`kit-icon`), `icons.ts`, `dismiss.ts` (`kitDismiss`), `debounce.ts`, `toggle.ts` (`kit-toggle`), `search-key.ts` (`isSearchKey`, `kitSearchKey`), by plain `mv`
- [x] 2.2 `shared-ui/angular/digits.ts` (`kit-digits`, `label` and `boxLabel` inputs), `theme.ts` (`THEME_KEY`), `confirm.ts` (`kit-confirm`, `confirmLabel` and `cancelLabel` inputs), `notice.ts` (`kit-notice`, `dismissLabel` input), by plain `mv` and the input changes
- [x] 2.3 `shared-ui/angular/dialog.ts`: `showDialog`, the focus returns to the opener on close (UI-7)
- [x] 2.4 `shared-ui/angular/index.ts` exports all of them; `menu-keys.ts` was already moved
- [x] 2.5 `frontend/projects/kit/src/app-filter.ts`: the filter field split out of `search-key.ts`, stays in the kit (it reads a kit key)
- [x] 2.6 `shared-ui/styles/menu.css`: `.kit-dialog` and `.kit-dialog-actions`

## 3. Apps and kit

- [x] 3.1 `frontend/projects/kit/src/index.ts` re-exports the moved parts through `@shared-ui`; `lang-menu.ts` imports the icon from `@shared-ui`
- [x] 3.2 Renamed uses in templates, specs and styles of both apps: `kit-icon`, `kit-toggle`, `kit-digits`, `kit-notice`, `kit-confirm`, `kitDismiss`, `kitSearchKey`, `kit-ask`
- [x] 3.3 Admin confirms and the page head pass `cancelLabel`, `confirmLabel` and `dismissLabel`; the admin imports `Confirm` and `Notice` from `@idp/kit`
- [x] 3.4 `frontend/projects/profile/src/app/mfa.ts`: `digitName` for the two code groups; the passkey hand-over panel calls `showDialog`
- [x] 3.5 `frontend/projects/admin/src/app/app.config.ts` and `frontend/projects/profile/src/app/app.config.ts` provide `THEME_KEY` as `'idp.theme'`
- [x] 3.6 `frontend/tsconfig.json`: `"lucide"` path, so the shared folder resolves the icon set

## 4. Reference page and boundary

- [x] 4.1 `shared-ui/reference/index.html`: a dismissible notice and a dialog, plain markup, fixed data (the menu is already on the page)
- [x] 4.2 `frontend/scripts/shared-ui-boundary.baseline.json`: `styles/lists.css` lowered from 12 to 6; `base.css`, `forms.css` and `menu.css` entries removed (their counts are now 0)
- [x] 4.3 No relative import leaves `shared-ui/`, and no relative import is left dangling in `frontend/projects/`

## 5. Verify and archive

- [x] 5.1 `npx tsc --noEmit -p frontend/projects/admin/tsconfig.app.json` run once: no error
- [x] 5.2 `node frontend/scripts/check-shared-ui.mjs` run once
- [x] 5.3 `npx openspec validate --all --strict` passes
- [x] 5.4 Delta synced into `openspec/specs/shared-ui/spec.md`; change archived to `openspec/changes/archive/2026-12-16-overlays-and-helpers-shared`
- [ ] 5.5 Owner: `node frontend/scripts/sync-shared-css.mjs` (server copy of the styles), then the suites once (`development/dev test`, `development/dev ui-check`), with the reference page's golden screenshots updated for the new section
