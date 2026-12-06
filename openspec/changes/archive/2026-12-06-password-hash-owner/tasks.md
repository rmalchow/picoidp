## 1. Backend

- [x] 1.1 `auth.SetPasswordHash` and `auth.PasswordHash` on auth's credential model; `writePassword` uses the first
- [x] 1.2 Remove `directory.SetPasswordHash` and `directory.PasswordHash`; the seed (`password.go`) and its tests on auth's pair
- [x] 1.3 Package docs of `auth` (`model.go`) and `directory` (`model.go`) name the owner and the bulk exception

## 2. Checks

- [x] 2.1 `development/dev test` (three databases), `development/dev check`
- [x] 2.2 `npx openspec validate password-hash-owner --strict`
