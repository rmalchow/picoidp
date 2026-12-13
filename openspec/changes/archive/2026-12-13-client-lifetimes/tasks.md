## 1. Backend

- [x] 1.1 Remove the four fields, bounds, `validateTTL`, `setTTL`, the API fields and the row mapping
- [x] 1.2 Fixed lifetimes in `oidc.go`; `grants.go` and `token.go` use them
- [x] 1.3 Migration 00016 drops the four columns (sqlite, postgres, mysql)

## 2. Admin app and docs

- [x] 2.1 Remove the Lifetimes group, the `seconds` field type and `numberOrNull`; texts in seven languages
- [x] 2.2 Docs: the lifetimes table in `docs/users/applications.md` lists the fixed values; CHANGELOG
- [x] 2.3 Suites (run at the end of the series)
