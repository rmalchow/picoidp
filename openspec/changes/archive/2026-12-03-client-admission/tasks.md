## 1. Migration (design Decisions 1, 3)

- [x] 1.1 `backend/migrations/sqlite/00009_client_principals.sql`: `client_principals (client_id → clients ON DELETE CASCADE, principal_id, principal_kind, created_at, PRIMARY KEY (client_id, principal_id))`, index `client_principals_principal (principal_id)`; copy every `client_groups` row as `group`; give every client with `restricted = 0` except `00000000-0000-0000-0000-000000000002` the root folder `00000000-0000-0000-0000-000000000001` as `folder` with the client's `created_at`; `DROP TABLE client_groups`; `ALTER TABLE clients DROP COLUMN restricted`
- [x] 1.2 `backend/migrations/postgres/00009_client_principals.sql`: the same with `UUID`/`TIMESTAMPTZ`, `restricted = FALSE`, `CAST('…0001' AS UUID)`
- [x] 1.3 `backend/migrations/mysql/00009_client_principals.sql`: the same with `CHAR(36)`, `VARCHAR(16)` kind, `DATETIME(6)`, table-level foreign key, `ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_nopad_bin`, `restricted = FALSE`
- [x] 1.4 `internal/db/dbtest`: a helper that runs a function per dialect on a fresh database migrated only up to a given version (goose `Provider.UpTo` on the real `migrations.FS(dialect)`) and then lets the test migrate the rest with `db.Migrate`; pre-00009 rows are inserted by raw SQL, since the Go `Client` struct loses `Restricted`
- [x] 1.5 Migration test through that helper on all three dialects: the five clients of design Decision 3 (`wiki` restricted with `wiki-editors`, `crm` restricted without groups, `dev-rp` open, `grafana` open with `ops`, the reserved `idp-admin` row) → after 00009 exactly the rows of the "After" table; `clients` has no column `restricted`; `client_groups` is gone

## 2. Directory (Decisions 1, 8)

- [x] 2.1 `internal/directory/clients.go`: `ClientGroup` → `ClientPrincipal` (composite primary key); `Restricted` removed from `Client`, `ClientInput`, `ClientPatch`, the create/update audit detail and the update column list
- [x] 2.2 `AddClientPrincipal(ctx, actor, clientID, principalID)`: `LockTree(tx)` first (no foreign key on `principal_id`; design Decisions 8, 9), then `Locate` the id, refuse a missing id with `ErrNotFound` and a client (or the reserved row) with an invalid-value error on `principal_id`; already listed → no change, no event; else insert and record one `client.principals` event with `added: [{id, kind, name}]`. Each event names the principal as its related object. `RemoveClientPrincipal(ctx, actor, clientID, principalID)`: `LockTree(tx)` first; `ErrNotFound` when not listed; else delete and record one event with `removed` (the name read before deleting)
- [x] 2.3 `ClientPrincipals(ctx, clientID)`: the list with id, kind, name and each principal's folder path (`folders.path` of its folder, or its own parent's for a folder), for the handler to filter; ordered folders, groups, users, each by name
- [x] 2.4 `FolderLine(tx, folderID)`: the folder ids from the root down, parsed from `folders.path`
- [x] 2.5 `unadmitGroup` → `unadmit(tx, actor, id, kind, name)`, called from `DeleteUser`, `DeleteGroup` and `DeleteFolder` inside their transactions, one `client.principals` event per client with `"reason": "<kind> deleted"`
- [x] 2.6 Store tests through `dbtest.Each`: add and remove a user, a group and a folder (rows, one event each with `added` or `removed`); adding an existing principal records nothing; two concurrent adds of the same principal both succeed and leave one row; an add racing a `DeleteGroup` of that group leaves no row naming it; removing an unlisted one is `ErrNotFound`; a client as principal refused; a new client has an empty list; deleting a user, a group and an empty folder removes them from two clients' lists with one event each; `FolderLine` of `staff/engineering`; update the existing tests that use `Restricted` or `SetClientGroups`

## 3. Admission check (Decisions 4, 5, 6, 7)

- [x] 3.1 `internal/oidc/gate.go` `Admitted`: active user; `idp-admin` admits without a list; otherwise one `client_principals` lookup for (client, the user + their groups + `FolderLine` of their folder) with `LIMIT 1`
- [x] 3.2 `Applications`: one `SELECT DISTINCT client_id … WHERE principal_id IN (…)` instead of loading every link
- [x] 3.3 `claims.go` `groupsClaim`: mode `client` keeps the user's groups listed as `group` principals
- [x] 3.4 `internal/oidc/oidc.go`: drop `Restricted` from the built-in client literal; comments ("open") updated
- [x] 3.5 Existing fixtures that expect an admitting client add the root folder with `AddClientPrincipal(…, directory.RootID)`: `internal/oidc/store_test.go` (the `wiki` fixture), `internal/web/oidc_test.go` (the `wiki` fixture and the `api` client), `TestApplications` in `internal/web/oidc_test.go` (clients expected under My apps), and any other test that authorizes, exchanges, refreshes or calls userinfo against a client created in the test
- [x] 3.6 Gate tests through `dbtest.Each`: listed user; group direct, nested, expired membership not counting; folder own, ancestor, sibling not; group sitting in a listed folder does not admit its members; a disabled user in a listed folder is refused; empty list admits nobody; `idp-admin` admits an active user without any row; the move of design Decision 7 (authorize for `wiki` refused, alice moved to `staff/engineering`, authorize issues a code; `crm` listing `staff/sales`: userinfo with her access token → 401, refresh → `invalid_grant` and the grant deleted; moving her back does not revive it); My apps follows the move; `groups` claim with a folder-only list is `[]`, with `wiki-editors` listed is `["wiki-editors"]`; update the existing tests using `Restricted`

## 4. Admin API (Decision 9)

- [x] 4.1 `internal/web/admin_creds.go`: `POST /api/clients/{id}/principals` (`{"principal_id": "…"}`): `write` on the client and `read` on the principal, else 403 (also for a missing id); a readable client → 422 naming `principal_id`; already listed → 200 unchanged. `DELETE /api/clients/{id}/principals/{principal}`: `write` on the client only; not listed → 404. Both answer 200 with the client. Routes in `admin.go`; `PUT /api/clients/{id}/groups` removed
- [x] 4.2 `internal/web/admin.go` client JSON: `principals` as references (`id`, `kind`, `name`, and for a readable principal `path`: the readable folders above it as `{id, name}`, root first, by the rule of the object's own `path`; the answer's `access.Effective` call covers them; the reference shape of admin-ux design Decision 12, reduced) instead of `admitted_groups`, rendered only for single-object answers (`GET /api/objects/{id}`, writes to one client), not in children listings or search; no `restricted`
- [x] 4.3 `internal/web/admin_objects.go`: `restricted` removed from `clientJSON` (create and patch now answer 400 for it)
- [x] 4.4 Handler tests through `dbtest.Each`: add a folder → 200 with `principals` and its `path` as readable `{id, name}` folders; a principal the caller cannot read carries no `path`; add it again → 200 and still one `client.principals` event; add an unreadable principal → 403 and unchanged; add a client → 422; remove a principal the caller cannot read, holding `write` on the client → 200; remove an unlisted one → 404; add or remove without `write` → 403; the two-administrator case (add and remove from the same earlier read both take effect); a patch with `restricted` → 400; `PUT …/groups` → not routed; update `oidc_test.go` and `admin_test.go` callers of `SetClientGroups`

## 5. Development relying party

- [x] 5.1 `backend/cmd/rp/main.go` `register`: after creating `dev-rp`, set its principals to the root folder (an existing `dev-rp` keeps its list, which 00009 already set to the root folder)

## 6. Admin app, minimal adaptation (Decision 10)

- [x] 6.1 `frontend/projects/admin/src/app/admin-api.ts`: `ClientObj` without `restricted` and `admitted_groups`, with `principals`; `setClientGroups` → `addClientPrincipal(id, principalId)` (`POST …/principals`) and `removeClientPrincipal(id, principalId)` (`DELETE …/principals/{principal}`), each returning the client
- [x] 6.2 `fields.ts`: remove `CLIENT_ACCESS` (its only field was `restricted`); groups-claim option label "Only the client's admitted groups" → "Only groups listed under Who may sign in"
- [x] 6.3 `client-editor.ts`: remove the empty "Access" `idp-attr-form`; the section becomes "Who may sign in": rows with the kind's icon, the name and the `path` when present, Remove with `write`, the empty text "Nobody may sign in. Add a user, group or folder.", picker kinds `['user', 'group', 'folder']`; each add or remove sends one operation and shows the returned client (the fresh `GET` before each change goes). This is the existing pre-`admin-ux` editor: this change lands first
- [x] 6.4 Vitest (basic): the editor lists a folder with the folders above it and shows the empty text for a client without principals

## 7. Docs

- [x] 7.1 `docs/development.md`: `dev-rp` "admitting the root folder" instead of "open to every active user"
- [x] 7.2 `deployment/README.md`: "admitted groups" → "who may sign in (users, groups, folders)"; an upgrade note: open clients become clients admitting the root folder `/`, new clients admit nobody until principals are added; groups listed on a formerly open client also admit their members, so check them before removing `/`; `groups_claim = all` passes every group without listing any
- [x] 7.3 Code comments that still say "open", "restricted" or "admitted groups": `gate.go`, `oidc.go`, `clients.go` (`DeleteClient` "its admitted groups", the `ClientGroup` doc comment), `client-editor.ts` header comment; migration 00008's comment stays (shipped migrations are not edited), `docs/proposals/` stays (no authority)

## 8. Verification

- [x] 8.1 `development/dev check`
- [x] 8.2 `development/dev test` (store, migration and handler tests on sqlite, postgres and mysql)
- [x] 8.3 `development/dev ui-check`
- [x] 8.4 `npx openspec validate client-admission --strict`
- [x] 8.5 By hand in the dev stack: after the upgrade `dev-rp` lists `/` and still signs in; a client listing only `staff/engineering` refuses a user in another folder and admits them after a move (partly: checked on the migrated dev database and a copy of it, see design.md "Implementation notes"; the browser sign-in through `dev rp` is open)
  - 2026-12-03, Playwright through `rp.idp.acmealias.org` and the admin app: with `dev-rp` admitting `/`, bob signs in and the rp shows his claims. With `/` replaced by folder `staff/sales`, bob (in `staff/engineering`) is refused with a 403 page that reads "You have no access to Dev relying party…". Adding user bob directly lets him sign in again. Restored to `/` only, checked after a reload, and bob signs in again. The audit log has six `client.principals` events, one per add or remove, each with its `added`/`removed` principal. alice (disabled) has no password and gets no reset mail, so she was only checked at the password step ("Wrong username or password."). Screenshots are in the session scratchpad `e2e/ca/`.
