Written after the fact: every task was implemented, tested and committed on `main` before this change
was written. Paths are under `frontend/projects/admin/src/app/` unless given.

## 1. Create pages (design Decisions 1, 2)

- [x] 1.1 `create-page.ts`: folder picker first (`create`, `?folder=` preselects), fields disabled until picked, `CREATE_FIELDS` per kind, Create opens the object's page, a confidential client's secret first with Continue, unreadable object: notice and the list, refusal at the named field (`615b86d`)
- [x] 1.2 `guessFromEmail`: username, display name, given and family name from the email's local part until typed (`615b86d`)
- [x] 1.3 `app.routes.ts`: titles "New user", "New group", "New client", "New folder" (`615b86d`)
- [x] 1.4 Vitest: `create-page.spec.ts` (`9319e06`, `615b86d`)

## 2. Folder, actions, picker (Decisions 3, 4, 5)

- [x] 2.1 `folder-attrs.ts`: Children end in a "New ▾" menu listing the kinds (`9319e06`)
- [x] 2.2 `object-actions.ts`: Delete confirmed inline in the menu, with the consequence line (`9319e06`)
- [x] 2.3 `picker.ts`: the Browse tree floats over the page unless opened with the tree shown (`b33b519`)

## 3. Settings (Decision 6)

- [x] 3.1 `settings-page.ts`, `app.routes.ts`: tabs Sign-in and Theming under `/admin/settings/{tab}`, `/admin/settings` redirecting to Sign-in (`a02dc91`)

## 4. Backend (Decision 7)

- [x] 4.1 `backend/internal/directory/clients.go`: `authorization_code` without redirect URIs accepted; `store_test.go` covers it (`615b86d`)

## 5. Specs

- [x] 5.1 Deltas for `admin-ui` and `oidc`; validated with `npx openspec validate admin-create-and-settings-tabs --strict`
