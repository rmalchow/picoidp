## 1. Grants end with their session

- [x] 1.1 `grantExists` requires a valid session for an online grant
- [x] 1.2 `CredentialChanged` deletes every grant not of the session that stays
- [x] 1.3 Test in `userinfo_test.go` (session gone; password change), failing on the old code
- [x] 1.4 Spec delta `oidc`
