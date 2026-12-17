## 1. Backend

- [x] 1.1 `directory.AuditActions` and `ValidAuditAction`; `AuditQuery` gains `Actor` and `Action`, filtered in `Audit`
- [x] 1.2 web: `actor` and `action` parsed in `auditQuery` (400 naming the parameter); `GET /api/audit/actions`

## 2. Tests

- [x] 2.1 directory: `TestAuditFilters` (actor, action, both together); `TestAuditActionsListed` (every recorded literal is listed)
- [x] 2.2 web: 400 for an unknown action and a malformed actor; the filters select their events; the action list

## 3. Frontend

- [x] 3.1 admin API: `audit()` takes `actor` and `action`; `auditActions()`
- [x] 3.2 audit list: actor combobox (`kit-combobox`, search over users, groups and clients), action combobox over the API's list, time range as before, clear slot, pager at the end; URL inputs and navigation
- [x] 3.3 audit page: URL inputs passed to the list
- [x] 3.4 i18n: `admin.audit.actor_placeholder`, `no_actor`, `action_placeholder`, `no_action`, `clear` in every language
- [x] 3.5 shared combobox: a first click on an empty field searches (see design Decision 2)
- [x] 3.6 admin specs for the URL-driven period, the clear slot, the action list

## 4. Verify

- [x] 4.1 `go test ./...` in backend/ passes (sqlite only here; postgres and mysql run in CI)
- [x] 4.2 `npx openspec validate --all --strict` passes (14 of 14)
- [x] 4.3 `npx ng test admin --watch=false`: passes (262 of 262) in the full working tree, after the other in-progress work was finished
- [x] 4.4 `npx ng build admin`: passes in the working tree (`development/dev ui-check`)

## 5. Sync and archive

- [x] 5.1 sync the deltas into openspec/specs/ and archive
