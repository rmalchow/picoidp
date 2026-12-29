## 1. Server

- [ ] 1.1 `oidc`: list a person's sign-ins for an administrator; end one by reference; end all device sign-ins under the person's row lock, returning the counts by client
- [ ] 1.2 `approveDevice` takes the person's row lock first
- [ ] 1.3 Routes `GET /api/users/{id}/sign-ins`, `DELETE /api/users/{id}/sign-ins/{ref}`, `POST /api/users/{id}/sign-ins/revoke-devices` in `web/admin_creds.go`, permission `credentials`
- [ ] 1.4 Audit entries `user.sign_in.revoke` and `user.device_sign_ins.revoke`; the mail after the commit
- [ ] 1.5 Tests of the design's list, the race included

## 2. Admin app

- [ ] 2.1 "Sign-ins" on the person's page: the list, End for a row, "End all device sign-ins" with the question naming the counts; shown only with `credentials`; empty state
- [ ] 2.2 Texts in every language; audit log labels for the two new events

## 3. Specs

- [ ] 3.1 Spec delta `admin-api`
- [ ] 3.2 Spec delta `admin-ui` (not written yet: the person's page)
