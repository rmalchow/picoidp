## 1. Code

- [x] 1.1 Remove `formerField`, `fileList`, `fileBool` and their call sites; former fields are unknown settings
- [x] 1.2 Remove the `IDP_PUBLIC_URL` hint from `config.Load`
- [x] 1.3 Remove `migrations.Go`; `db.Migrate` passes no Go migrations; README section updated
- [x] 1.4 `AdminSignOut` ends the grant's session without the application filter
- [x] 1.5 `development/.env.example`: `IDP_SETTING_SECOND_FACTOR_METHODS` instead of the former variable

## 2. Tests and docs

- [x] 2.1 Drop the tests of the spelled-out replacements and the rename hint; keep the live admin-session check
- [x] 2.2 Docs: the replacement tables stay, the messages are described as "unknown setting"
- [x] 2.3 CHANGELOG
