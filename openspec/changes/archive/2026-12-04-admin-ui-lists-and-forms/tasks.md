Written after the fact: every task but the last was implemented and tested in the working tree on `main`
(after `9f2a9eb`), uncommitted. Paths below are under `frontend/projects/admin/src/app/` unless given.

## 1. Paging (design Decision 1)

- [x] 1.1 `paging.ts`: numbered cursor paging (`page`, `size`, `hasPrev`, `hasNext`, `load`, `reload`, `prev`, `forward`, `resize`), the cursors of visited pages kept, sizes 10/25/50/100, 25 by default, a stale cursor reloading from page 1
- [x] 1.2 `pager.ts` `<idp-pager>`: size select (numbers only, fixed width), ‹, previous number, current, next number, ›; disabled states, two-digit slots hidden with `visibility: hidden`, aria labels
- [x] 1.3 The pager in Users, Groups, Clients, Folders (`object-list.ts`), members and memberships (`relations.ts`), the audit log (`audit-list.ts`) and a folder's Children (`folder-attrs.ts`, `pageOf` over the whole listing)
- [x] 1.4 Vitest: `paging.spec.ts`, `pager.spec.ts`, `folder-attrs.spec.ts`

## 2. Lists and folders (Decisions 2, 3)

- [x] 2.1 `/folders` route and sidebar entry; the "in folder" filter and `under` removed from `object-list.ts`
- [x] 2.2 Folder Attributes: name, the paged Children block, the add row of create links with `?folder=`
- [x] 2.3 `folder-tree.ts` and its spec deleted; `tree-store.ts` without reveal/selection; the picker's "Browse" tree kept
- [x] 2.4 Headline icons on list, audit, search and overview pages; sidebar heading "Administration"

## 3. Creating, adding, picking (Decisions 4, 5, 6)

- [x] 3.1 `create-page.ts` on `/{users,groups,clients,folders}/new`: folder picker (`create`), rows (`ROW_FIELDS`, `bodyOf`, `filled`), one Create, created chips, refused rows with field errors, set-password toggle, secrets shown once; "New …" in the list headline; `create.ts` deleted
- [x] 3.2 Add rows as last rows: members and memberships (`relations.ts`), "Who may sign in" (`client-editor.ts`), the Access grant row (`grant-row.ts`); Cancel resets; buttons bottom right
- [x] 3.3 `picker.ts`: results on focus (one bounded search per kind), overlay, picks as chips above the field; `dismiss.ts` closing on outside click, Escape and focus loss, used by the picker and `live-search.ts`
- [x] 3.4 Vitest: `create-page.spec.ts`, `relations.spec.ts`, `picker.spec.ts`, `live-search.spec.ts`

## 4. Attribute display (Decisions 7, 8)

- [x] 4.1 `attr-form.ts`: one layout in both modes (`.adm-ctl`, `.adm-box`, `.adm-box.out`), groups, `wide`, value lists row by row with remove and add row, a pending value flushed on save
- [x] 4.2 Editable booleans as toggles (read-only in view, plain disabled look in `kit/src/toggle.ts`); non-editable states as pills (`type: 'state'`): user Active with its reason as tooltip, client type Confidential/Public
- [x] 4.2a One disabled look in the kit (`_tokens.scss` `--color-disabled-*`, `_forms.scss` for input, select, textarea, button); `attr-form.ts` select no longer overriding it; `button.primary:disabled` on the same tokens
- [x] 4.3 `fields.ts`: user Identity/Account; client Identity, URLs, Protocol, Lifetimes
- [x] 4.4 User page: 2FA pill in the head (`object-pane.ts`), Second factor section (`user-attrs.ts`)
- [x] 4.5 Vitest: `attr-form.spec.ts` (layout kept on edit, toggles and pills in both modes, URL rows), `toggle.spec.ts`

## 5. Access and audit (Decisions 9, 10)

- [x] 5.1 Access: Direct/All removed, `principalAcl` always `scope=all`; revoke buttons keep their space on hover
- [x] 5.2 Audit: chevron first, detail below without moving the columns; From–To always shown with the range select (presets fill and disable, Custom enables, Any time clears; `range`, `localDay`); `since`/`until` sent
- [x] 5.3 Vitest: `audit-list.spec.ts` (range per preset and custom days, chevron first)

## 6. Page head (Decision 11)

- [x] 6.1 `page-head.ts` with four fixed rows (crumbs, title, sub, tabs, the tabs' line drawn without tabs); used by the object pane (head shown while loading), lists, create pages, audit, search and overview; `styles.scss` rows and one-line title
- [x] 6.2 Vitest: `page-head.spec.ts`; profile app checked: tabs on every page already, nothing to change

## 7. Verification

- [x] 7.1 `development/dev ui-check` passes
- [x] 7.2 `npx openspec validate admin-ui-lists-and-forms --strict` passes
- [ ] 7.3 Owner hand check in the browser — deferred: the owner had the change archived before this check (2026-12-04); it is done after the fact.
