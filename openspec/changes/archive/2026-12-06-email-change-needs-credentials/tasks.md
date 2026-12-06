## 1. Backend

- [x] 1.1 `access/check.go`: `CanUpdateUser` asks `credentials` too when the patch sets another user's email; `access/store_test.go` cases
- [x] 1.2 `mail`: template `email-changed` (Name, Username, Issuer); `mail_test.go` case
- [x] 1.3 `auth/signup.go`: `SendEmailChanged(u)` to the old address
- [x] 1.4 `web/admin_objects.go`: `patchObject` sends it after a successful email change; `web/admin_test.go`: write-only refused, credentials allowed, notice to the old address only

## 2. Admin app

- [x] 2.1 `user-attrs.ts`: email read-only with a hint when the user's permissions lack `credentials` and it is not the caller; `user-attrs.spec.ts`

## 3. Docs

- [x] 3.1 `docs/users/permissions.md`, `docs/users/admin-app.md`
