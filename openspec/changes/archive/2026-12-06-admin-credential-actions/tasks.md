## 1. Backend

- [x] 1.1 `auth`: `endOthers` split out of `writePassword`; `DeletePassword` (not own, 409 none, code window, `user.password.remove`, mail); `RemoveSecondFactors` ends sessions and offline sign-ins and mails
- [x] 1.2 `web`: `DELETE /api/users/{id}/password`; user objects carry `has_password` and `code_window_until`

## 2. Admin app

- [x] 2.1 One Sign-in section: email state and window, password with "Delete password…", second factors with "Remove…", Send sign-in

## 3. Docs and tests

- [x] 3.1 Docs: admin app, audit log
- [x] 3.2 Tests: auth `TestDeletePassword`, `TestRemoveSecondFactors`; web `TestAdminDeletePassword`; `user-attrs.spec.ts` (written, not run)
- [x] 3.3 `gofmt`, `go vet`, `go build`, `ng build admin`, `openspec validate --strict`
