## 1. Change

- [x] 1.1 `openspec/changes/page-head-pager-shared/` with proposal, design, this delta and tasks

## 2. Move

- [x] 2.1 `mv` `frontend/projects/kit/src/paging.ts` to `shared-ui/angular/paging.ts` (no `git mv`): `Paging.error` holds the raw error; no import outside the folder
- [x] 2.2 Copy of the pager as `shared-ui/angular/pager.ts`: selector `kit-pager`, inputs `paging`, `label`, `sizeLabel`, `prevLabel`, `nextLabel`, inline chevrons
- [x] 2.3 Copy of the page head as `shared-ui/angular/page-head.ts`: selector `kit-page-head`, four rows, the notice row as a projected `.kit-ph-notice`
- [x] 2.4 `shared-ui/angular/index.ts` exports `Paging`, `PAGE_SIZE`, `PAGE_SIZES`, `Fetch`, `Page`, `Pager`, `PageHead`
- [x] 2.5 `shared-ui/styles/page.css`: the head and title rules of `admin/src/styles.css` under the `kit-` names of design.md decision 5
- [x] 2.6 `shared-ui/styles/lists.css`: `idp-big-ico` to `kit-big-ico` (six selectors)

## 3. Apps and kit

- [x] 3.1 `frontend/projects/kit/src/pager.ts` becomes the `idp-pager` wrapper that passes the kit's translations
- [x] 3.2 `frontend/projects/kit/src/index.ts` re-exports the paging types and `Pager` from `@shared-ui`
- [x] 3.3 Admin `page-head.ts` renders `kit-page-head` and fills `.kit-ph-notice` from `Notices`; `page-head.spec.ts` checks the rows under the new names
- [x] 3.4 Admin `styles.css` loses the page-head rules; the rest stays
- [x] 3.5 Admin templates and specs: `adm-crumbs` to `kit-crumbs`, `page-title` to `kit-page-heading`, `page-sub` to `kit-page-sub`, `idp-big-ico` to `kit-big-ico`
- [x] 3.6 The five lists that show `paging.error()` call `apiError(e).message`
- [x] 3.7 `frontend/angular.json`: `shared-ui/styles/page.css` in the `styles` of both apps, after `lists.css`
- [x] 3.8 `frontend/scripts/shared-ui-boundary.baseline.json`: `lists.css` idp-prefix 18 to 12

## 4. Reference page

- [x] 4.1 `shared-ui/reference/index.html`: the page head and the pager, plain markup, fixed data, no script, with `page.css` linked

## 5. Verify and archive

- [x] 5.1 `node frontend/scripts/check-shared-ui.mjs --baseline frontend/scripts/shared-ui-boundary.baseline.json` passes
- [x] 5.2 `npx openspec validate --all --strict` passes
- [x] 5.3 Delta synced into `openspec/specs/shared-ui/spec.md`; change archived to `openspec/changes/archive/2026-12-16-page-head-pager-shared`
- [ ] 5.4 Owner: `node frontend/scripts/sync-shared-css.mjs` to regenerate `backend/internal/web/static/shared/`, regenerate the reference baselines, and run the suites once
