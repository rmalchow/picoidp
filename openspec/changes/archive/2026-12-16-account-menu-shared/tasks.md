## 1. Change

- [x] 1.1 `openspec/changes/account-menu-shared/` with proposal, design, this delta and tasks

## 2. Move and rename

- [x] 2.1 `mv` `avatar.ts`, `user-menu.ts`, `menu-keys.ts` from `frontend/projects/kit/src/` to `shared-ui/angular/` (no `git mv`)
- [x] 2.2 Selectors `kit-avatar`, `kit-user-menu`; inputs for links, labels and sign-out; output `themeSwitch`; inline icons; no `Theme`, no kit import
- [x] 2.3 `shared-ui/angular/index.ts` exports `Avatar`, `UserMenu`, `TopBarUser`, `menuKey`
- [x] 2.4 Kit `index.ts` re-exports `Avatar`, `UserMenu`, `TopBarUser` from `@shared-ui`; `lang-menu.ts` imports `menuKey` from `@shared-ui`

## 3. Apps and styles

- [x] 3.1 Profile app: `app.ts` uses `kit-user-menu` with labels, `theme.link`, `signOutHref`, the mode output; `profile.ts` uses `kit-avatar`
- [x] 3.2 Admin app: `app.ts` uses `kit-user-menu` with labels, `theme.link`, `signOutAction`, the mode output, and a `theme` field; `chip.ts`, `user-attrs.ts`, `object-pane.ts` use `kit-avatar`; `styles.css` names `kit-avatar`
- [x] 3.3 `user-menu.spec.ts` tests inputs and output
- [x] 3.4 `shared-ui/styles/lists.css`: `idp-avatar` to `kit-avatar` (three rules)
- [x] 3.5 `frontend/scripts/shared-ui-boundary.baseline.json`: `lists.css` idp-prefix 21 to 18

## 4. Reference page

- [x] 4.1 `shared-ui/reference/index.html`: the account menu open, plain markup, fixed data, no script

## 5. Verify and archive

- [x] 5.1 `node frontend/scripts/check-shared-ui.mjs --baseline frontend/scripts/shared-ui-boundary.baseline.json` passes
- [x] 5.2 One `npx tsc --noEmit -p frontend/projects/profile/tsconfig.app.json` passes (no suites run)
- [x] 5.3 `npx openspec validate --all --strict`
- [x] 5.4 Delta synced into `openspec/specs/shared-ui/spec.md`; change archived to `openspec/changes/archive/2026-12-16-account-menu-shared`
- [ ] 5.5 Owner: regenerate `backend/internal/web/static/shared/` with `node frontend/scripts/sync-shared-css.mjs`, regenerate screenshot baselines, and run the suites once
