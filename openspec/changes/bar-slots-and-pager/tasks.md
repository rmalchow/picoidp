## 1. Shared UI

- [ ] 1.1 `styles/lists.css` and `styles/base.css`: `kit-bar-start` and `kit-bar-end` on the title bar and the toolbar row; the end slot sized by content, the start slot taking the rest with a 16rem basis; the old `kit-card-actions` and `kit-pager-host` rules kept until step 3
- [ ] 1.2 `angular/pager.ts`: the texts from the `KIT_PAGER_TEXTS` provider; the labels as inputs removed
- [ ] 1.3 `shared-ui/USAGE.md`: the classes, the pager, the cases and their arrangement, the wrap behaviour
- [ ] 1.4 `check-shared-ui` and `sync-shared-css`: the boundary check and the embedded copy pass

## 2. Picoidp

- [ ] 2.1 `projects/idp-shared/src/pager.ts` removed; the pager texts provided in the admin and profile app configs from `kt()`
- [ ] 2.2 `idp-pager` replaced by `kit-pager` at its 11 call sites (approvals, folder children, groups, audit, client editor, object list, members, reference page)
- [ ] 2.3 the card markup of those call sites moved to `kit-bar-start` / `kit-bar-end`; `kit-card-actions` and `kit-pager-host` removed

## 3. Verify

- [ ] 3.1 admin and profile tests pass; the admin and profile builds pass
- [ ] 3.2 `development/dev ui-check` passes, including the reference screenshots (re-recorded where a bar moved)
- [ ] 3.3 `development/dev check` passes
- [ ] 3.4 in the browser: the members panel and the approvals screen, at a wide and a narrow width, each case of the table

## 4. Spec

- [ ] 4.1 `npx openspec validate --all --strict`
- [ ] 4.2 sync the deltas and archive (`openspec archive bar-slots-and-pager -y`)
