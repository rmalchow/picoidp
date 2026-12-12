## 1. Backend

- [x] 1.1 `GET /api/audit?object=`: gate `admin` on the object; `visibleEvents` keeps an event only with `admin` on its target (`web/admin_objects.go`)
- [x] 1.2 Tests on all three databases: `TestAuditAdminOnly` (admin below a folder, ACL event, related event on an unadministered group, write and member refused, whole trail refused); existing audit checks moved to `admin`

## 2. Admin app

- [x] 2.1 `tabsOf` offers Audit only with `admin` on the object; `rules.spec.ts`

## 3. Specs, docs

- [x] 3.1 Spec deltas: admin-api (Operation permissions, Audit listing), admin-ui (Directory browser, Audit log in the app)
- [x] 3.2 `docs/users/audit-log.md`, `permissions.md`, `admin-app.md`, `caveats-and-faq.md`; CHANGELOG

## 4. Verify

- [x] 4.1 `development/dev check`, `development/dev test`, `development/dev ui-check`
