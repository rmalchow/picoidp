## 1. Shared pieces

- [x] 1.1 `Action` in `admin/src/app/notices.ts`; `object-actions.ts`, `user-attrs.ts`, `client-editor.ts` (change, rotate), `client-logo.ts`, `access.ts` (revoke), `relations.ts` (remove) use it
- [x] 1.2 `KINDS`, `PLURAL`, `TITLE`, `STEPS` in `rules.ts`, used by `admin-api.ts`, `object-list.ts`, `create-page.ts` (its `NOUN` goes), `folder-attrs.ts`, `sidebar.ts`, `stats-page.ts`, `audit-list.ts`
- [x] 1.3 `params()` in `admin-api.ts` for search, relations, client principals, statistics and audit; `admin-api.spec.ts`
- [x] 1.4 `debounced()` (`debounce.ts`) in `picker.ts`, `client-editor.ts`, `object-list.ts`, `live-search.ts`, `relations.ts`
- [x] 1.5 `Dismiss` moved to the kit; `folder-field.ts` uses it
- [x] 1.6 The kit `Avatar` for the large pictures in `user-attrs.ts` and `profile.ts`
- [x] 1.7 One `Application` type, the kit's (was `LaunchApp`)
- [x] 1.8 `a.button`, `button.ghost` and `.kit-search` in the kit's `_forms.scss`; `live-search.ts` and `AppFilter` use `.kit-search`; `AppFilter` keeps one `<input>` (`[idpSearchKey]` takes a boolean)

## 2. Dead code and small fixes

- [x] 2.1 Audit wording: the step labels `signup_confirm` and `password_change` and the `amr` value `recovery` go; `methodWords` uses `FACTOR_WORDS`
- [x] 2.2 `TreeStore.collapse`/`toggle` and `Tree.folders()` go; `Tree` shows a failed expand and closes the folder (`tree.spec.ts`)
- [x] 2.3 `audit-list.ts` `localDay` → `rules.ts` `day`; `rootFolder` in `rules.ts`; unused kit exports go
- [x] 2.4 `loadSession()` drops the cached `holdsAclAnywhere`/`createsAnywhere` answers
- [x] 2.5 `maxlength="100"` on the five search fields the API answers

## 3. Checks

- [x] 3.1 `backend/scripts/check.sh`: the design-token guard (design.md)
- [x] 3.2 `development/dev ui-check` passes; `npx openspec validate frontend-tidy --strict` passes
