## 1. Conventions (C-12)

- [x] 1.1 `db.UTC`; the private `utc` of `directory`, `auth`, `oidc`, `access.ts` and GORM's `NowFunc` on it
- [x] 1.2 `kek.Token`; `newSecret`, `newToken`, `random32`, `randomToken` on it (the last two removed)
- [x] 1.3 `web.cookie` for every cookie; `static` for the embedded files

## 2. Hooks (C-09, X3)

- [x] 2.1 `UserInactive` and `PasswordlessOff` subscriber lists replace `EndSessions`, `EndGrants`, `EndPasswordlessSessions`, `EndPasswordlessGrants`; `auth.New`, `oidc.New` append; `policy_test.go` ported

## 3. Checks

- [x] 3.1 `development/dev test` (three databases), `development/dev check`
- [x] 3.2 `npx openspec validate backend-conventions --strict`
