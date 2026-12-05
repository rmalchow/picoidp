Paths are under `frontend/projects/admin/src/app/` unless written out. UI only.

## 1. Approve button

- [x] 1.1 `attr-form.ts`: projected header content (`<ng-content />`) left of Edit, not while editing
- [x] 1.2 `user-attrs.ts`: primary "Approve…" projected into the User form while `approved_at` is null; `approve` output
- [x] 1.3 `object-pane.ts`: header `link-btn` "Approve…" removed; `(approve)` opens `actions()?.open('approve')`
- [x] 1.4 `object-actions.ts`: `open()` comment names the new caller

## 2. Specs, docs, tests

- [x] 2.1 `object-actions.spec.ts` "Approve": renders `UserAttrs` so the button is found; assertions unchanged
- [x] 2.2 `docs/users/admin-app.md`, `docs/users/self-sign-up.md`: where Approve… is
- [x] 2.3 Spec delta `admin-ui` "Object editing"; `npx openspec validate approve-button --strict`

## 3. Checks

- [ ] 3.1 `development/dev ui-check` — deferred to the round's final combined checks (2026-12-05)
- [ ] 3.2 By the owner, in the browser: a user awaiting approval (Approve… left of Edit, primary; confirm dialog placement; hidden in edit mode), a disabled one awaiting approval (Enable… in the head, Approve… in the section), a user without `write` (none) — deferred: archived before this check (2026-12-05)
